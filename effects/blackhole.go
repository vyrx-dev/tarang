package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// BlackholeOption configures a [Blackhole] effect.
type BlackholeOption func(*blackholeConfig)

type blackholeConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	starColor tarang.Color
}

// WithBlackholeDuration sets how long the four cosmic phases take.
//
// Non-positive durations are ignored, keeping the 1900ms default.
func WithBlackholeDuration(d time.Duration) BlackholeOption {
	return func(c *blackholeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBlackholeGradient sets the color ramp the exploded glyphs settle into.
//
// An empty gradient renders the settled glyphs unstyled.
func WithBlackholeGradient(g tarang.Gradient) BlackholeOption {
	return func(c *blackholeConfig) {
		c.gradient = g
	}
}

// WithBlackholeStarColor sets the color of the starfield and event horizon.
func WithBlackholeStarColor(c tarang.Color) BlackholeOption {
	return func(cfg *blackholeConfig) {
		cfg.starColor = c
	}
}

var (
	blackholeStars = [3]rune{'*', '·', '+'}
	blackholeRing  = [3]rune{'·', '*', '+'}
)

const (
	blackholeFrameStep = 50 * time.Millisecond
	blackholeSpinTurns = 3
	blackholeRingBand  = 0.55
)

// Blackhole scatters the text into stars, forms a spinning event horizon,
// consumes the stars, then explodes the glyphs back into place.
func Blackhole(opts ...BlackholeOption) tarang.Effect {
	cfg := blackholeConfig{
		duration:  1900 * time.Millisecond,
		gradient:  defaultGradient(),
		starColor: tarang.MustHex("#fef08a"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &blackhole{
		duration:  cfg.duration,
		gradient:  cfg.gradient,
		starColor: cfg.starColor,
	}
}

type blackhole struct {
	duration  time.Duration
	gradient  tarang.Gradient
	starColor tarang.Color
	target    tarang.Target
	theta0    []float64
	radius0   []float64
	cx        float64
	cy        float64
	rmax      float64
	elapsed   time.Duration
	done      bool
}

// Init prepares each glyph's polar coordinates around the canvas center.
func (b *blackhole) Init(target tarang.Target, _ uint64) {
	b.target = target
	n := len(target.Glyphs)
	b.theta0 = resizeFloats(b.theta0, n)
	b.radius0 = resizeFloats(b.radius0, n)

	w, h := target.Width, target.Height
	b.cx = float64(w-1) / 2
	b.cy = float64(h-1) / 2
	b.rmax = 0.4 * float64(min(w, h))
	for i, g := range target.Glyphs {
		dx := float64(g.X) - b.cx
		dy := float64(g.Y) - b.cy
		b.theta0[i] = math.Atan2(dy, dx)
		b.radius0[i] = math.Hypot(dx, dy)
	}
	b.Reset()
}

// Reset rewinds the phases, keeping the target and options.
func (b *blackhole) Reset() {
	b.elapsed = 0
	b.done = false
}

// Step advances the phases by dt and draws the current frame.
func (b *blackhole) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.done = true
		return true, true
	}
	if b.done {
		return false, true
	}

	if dt > 0 {
		b.elapsed += dt
	}
	progress := 1.0
	if b.duration > 0 {
		progress = clamp01(float64(b.elapsed) / float64(b.duration))
	}

	dst.Clear(tarang.Style{})
	frame := int(b.elapsed / blackholeFrameStep)
	switch {
	case progress < 0.25:
		for _, g := range b.target.Glyphs {
			b.drawStar(dst, g.X, g.Y, frame, 1)
		}
	case progress < 0.50:
		for _, g := range b.target.Glyphs {
			b.drawStar(dst, g.X, g.Y, frame, 0.6)
		}
		form := ease.OutCubic((progress - 0.25) / 0.25)
		b.drawRing(dst, b.rmax*form, frame)
	case progress < 0.75:
		s := (progress - 0.50) / 0.25
		b.drawRing(dst, b.rmax*(1-0.15*s), frame)
		spin := s * blackholeSpinTurns * 2 * math.Pi
		for i := range b.target.Glyphs {
			r := b.radius0[i] * (1 - s)
			if r < 0.7 {
				continue
			}
			theta := b.theta0[i] + spin
			x := int(math.Round(b.cx + r*math.Cos(theta)))
			y := int(math.Round(b.cy + r*math.Sin(theta)))
			b.drawStar(dst, x, y, frame, 1)
		}
	default:
		b.drawExplosion(dst, (progress-0.75)/0.25)
	}

	done := progress >= 1
	b.done = done
	return true, done
}

// drawStar paints one twinkling star at x, y.
func (b *blackhole) drawStar(dst *tarang.Frame, x, y, frame int, scale float64) {
	sym := blackholeStars[int(mixHash(x, y, frame)%uint64(len(blackholeStars)))]
	fade := scale * (0.45 + 0.55*float64(mixHash(x, y, frame+1)%1000)/1000)
	dst.SetRune(x, y, sym, tarang.Style{FG: fadeColor(b.starColor, fade)})
}

// drawRing paints the event horizon at radius.
func (b *blackhole) drawRing(dst *tarang.Frame, radius float64, frame int) {
	if radius <= 0 {
		return
	}
	w, h := b.target.Width, b.target.Height
	for y := range h {
		for x := range w {
			d := math.Hypot(float64(x)-b.cx, float64(y)-b.cy)
			if math.Abs(d-radius) > blackholeRingBand {
				continue
			}
			sym := blackholeRing[int(mixHash(x, y, frame)%uint64(len(blackholeRing)))]
			dst.SetRune(x, y, sym, tarang.Style{FG: b.starColor})
		}
	}
}

// drawExplosion launches every glyph from the center back to its target.
func (b *blackhole) drawExplosion(dst *tarang.Frame, local float64) {
	e := ease.OutCubic(local)
	unstyled := len(b.gradient.Stops) == 0
	w, h := b.target.Width, b.target.Height
	for _, g := range b.target.Glyphs {
		x := int(math.Round(b.cx + (float64(g.X)-b.cx)*e))
		y := int(math.Round(b.cy + (float64(g.Y)-b.cy)*e))
		style := tarang.Style{}
		if !unstyled {
			fc := finalColor(b.gradient, g.X, g.Y, w, h, LeftToRight)
			if b.starColor.Set {
				style.FG = b.starColor.Lerp(fc, e)
			} else {
				style.FG = fc
			}
		}
		dst.SetGlyph(x, y, g, style)
	}
}
