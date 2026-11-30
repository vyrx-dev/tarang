package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// BubblesOption configures a [Bubbles] effect.
type BubblesOption func(*bubblesConfig)

type bubblesConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	count    int
}

// WithBubblesDuration sets how long the bubbles float before every glyph lands.
//
// Non-positive durations are ignored, keeping the 1700ms default.
func WithBubblesDuration(d time.Duration) BubblesOption {
	return func(c *bubblesConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBubblesGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders settled glyphs unstyled.
func WithBubblesGradient(g tarang.Gradient) BubblesOption {
	return func(c *bubblesConfig) {
		c.gradient = g
	}
}

// WithBubblesCount sets how many bubble rings carry the text.
//
// Values below 1 are clamped to 1.
func WithBubblesCount(n int) BubblesOption {
	return func(c *bubblesConfig) {
		c.count = max(1, n)
	}
}

// Bubbles floats the text in drifting bubble rings, pops each ring in turn, and
// glides the released glyphs into their home cells.
func Bubbles(opts ...BubblesOption) tarang.Effect {
	cfg := bubblesConfig{
		duration: 1700 * time.Millisecond,
		gradient: defaultGradient(),
		count:    4,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &bubbles{
		duration: cfg.duration,
		gradient: cfg.gradient,
		count:    cfg.count,
	}
}

type bubbles struct {
	duration   time.Duration
	gradient   tarang.Gradient
	count      int
	target     tarang.Target
	group      []int
	angle      []float64
	popAt      []time.Duration
	glideStart []time.Duration
	glideDur   []time.Duration
	popX       []int
	popY       []int
	colors     []tarang.Color
	groupCount []int
	groupSeen  []int
	radius     float64
	flash      time.Duration
	elapsed    time.Duration
	cleared    bool
}

// Init partitions the glyphs into bubble rings and precomputes their pop and
// glide timing.
func (b *bubbles) Init(target tarang.Target, _ uint64) {
	b.target = target
	b.count = max(1, b.count)
	n := len(target.Glyphs)
	b.group = resizeInts(b.group, n)
	b.angle = resizeFloats(b.angle, n)
	b.popAt = resizeDurations(b.popAt, n)
	b.glideStart = resizeDurations(b.glideStart, n)
	b.glideDur = resizeDurations(b.glideDur, n)
	b.popX = resizeInts(b.popX, n)
	b.popY = resizeInts(b.popY, n)
	b.colors = resizeColors(b.colors, n)
	b.groupCount = resizeInts(b.groupCount, b.count)
	b.groupSeen = resizeInts(b.groupSeen, b.count)

	for i := range b.groupCount {
		b.groupCount[i] = 0
	}
	for i, g := range target.Glyphs {
		gi := g.X * b.count / max(1, target.Width)
		gi = min(b.count-1, max(0, gi))
		b.group[i] = gi
		b.groupCount[gi]++
	}
	for i := range b.groupSeen {
		b.groupSeen[i] = 0
	}

	b.radius = 0.18 * float64(max(1, min(target.Width, target.Height)))
	b.flash = max(time.Millisecond, b.duration/20)
	for i, g := range target.Glyphs {
		gi := b.group[i]
		size := b.groupCount[gi]
		frac := 0.5
		if size > 1 {
			frac = float64(b.groupSeen[gi]) / float64(size)
		}
		b.groupSeen[gi]++
		b.angle[i] = 2 * math.Pi * frac

		var pop time.Duration
		if b.count == 1 {
			pop = time.Duration(float64(b.duration) * 0.30)
		} else {
			pop = time.Duration(float64(b.duration) * (0.30 + 0.40*float64(gi)/float64(b.count-1)))
		}
		b.popAt[i] = pop
		b.glideStart[i] = pop + b.flash
		b.glideDur[i] = max(0, b.duration-b.glideStart[i])
		px, py := b.ringPos(i, float64(pop)/float64(b.duration))
		b.popX[i] = int(math.Round(px))
		b.popY[i] = int(math.Round(py))
		b.colors[i] = finalColor(b.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	b.Reset()
}

// Reset rewinds the bubbles, keeping the target and options.
func (b *bubbles) Reset() {
	b.elapsed = 0
	b.cleared = false
}

// Step advances the bubbles by dt and draws the current frame.
func (b *bubbles) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.cleared = true
		return true, true
	}

	if dt > 0 {
		b.elapsed += dt
	}
	done := b.elapsed >= b.duration

	dst.Clear(tarang.Style{})
	for i, g := range b.target.Glyphs {
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: b.colors[i]})
			continue
		}
		if b.elapsed < b.popAt[i] {
			x, y := b.ringPos(i, float64(b.elapsed)/float64(b.duration))
			dst.SetGlyph(int(math.Round(x)), int(math.Round(y)), g, tarang.Style{FG: b.colors[i]})
			continue
		}
		if b.elapsed < b.glideStart[i] {
			sym := '*'
			if b.group[i]%2 == 1 {
				sym = '○'
			}
			dst.SetRune(b.popX[i], b.popY[i], sym, tarang.Style{FG: b.colors[i]})
			continue
		}
		if b.glideDur[i] <= 0 {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: b.colors[i]})
			continue
		}

		t := ease.OutCubic(clamp01(float64(b.elapsed-b.glideStart[i]) / float64(b.glideDur[i])))
		dst.SetGlyph(
			lerpRound(b.popX[i], g.X, t),
			lerpRound(b.popY[i], g.Y, t),
			g,
			tarang.Style{FG: b.colors[i]},
		)
	}
	return true, done
}

// ringPos returns the floating position of glyph i at normalized time p.
func (b *bubbles) ringPos(i int, p float64) (float64, float64) {
	p = clamp01(p)
	gi := b.group[i]
	w := float64(max(1, b.target.Width))
	h := float64(max(1, b.target.Height))
	phase := 2 * math.Pi * float64(gi) / float64(b.count)
	cx := (float64(gi)+0.5)/float64(b.count)*w + 0.08*w*math.Sin(2*math.Pi*1.5*p+phase)
	cy := -1 + p*(h+2)*0.9
	angle := b.angle[i] + 2*math.Pi*0.75*p
	return cx + b.radius*math.Cos(angle), cy + b.radius*math.Sin(angle)
}
