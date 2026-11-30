package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// ThunderstormOption configures a [Thunderstorm] effect.
type ThunderstormOption func(*thunderstormConfig)

type thunderstormConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	boltColor tarang.Color
	rainColor tarang.Color
}

// WithThunderstormDuration sets how long the storm runs.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithThunderstormDuration(d time.Duration) ThunderstormOption {
	return func(c *thunderstormConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithThunderstormGradient sets the color ramp glyphs illuminate into.
//
// An empty gradient renders illuminated glyphs unstyled.
func WithThunderstormGradient(g tarang.Gradient) ThunderstormOption {
	return func(c *thunderstormConfig) {
		c.gradient = g
	}
}

// WithThunderstormBoltColor sets the color of lightning bolts and sparks.
func WithThunderstormBoltColor(c tarang.Color) ThunderstormOption {
	return func(cfg *thunderstormConfig) {
		cfg.boltColor = c
	}
}

// WithThunderstormRainColor sets the color of falling rain and dim glyphs.
func WithThunderstormRainColor(c tarang.Color) ThunderstormOption {
	return func(cfg *thunderstormConfig) {
		cfg.rainColor = c
	}
}

// thunderstormStrikes is how many lightning bolts cross the canvas per run.
const thunderstormStrikes = 4

// thunderstormSparks is the spark ramp glyphs flash through when a bolt hits.
var thunderstormSparks = [2]rune{'*', '·'}

// Thunderstorm dims the text under falling rain, then strikes it with jagged
// lightning bolts that illuminate nearby glyphs and lock them into place.
func Thunderstorm(opts ...ThunderstormOption) tarang.Effect {
	cfg := thunderstormConfig{
		duration:  1800 * time.Millisecond,
		gradient:  defaultGradient(),
		boltColor: tarang.MustHex("#fef08a"),
		rainColor: tarang.MustHex("#60a5fa"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &thunderstorm{
		duration:  cfg.duration,
		gradient:  cfg.gradient,
		boltColor: cfg.boltColor,
		rainColor: cfg.rainColor,
	}
}

type thunderstorm struct {
	duration  time.Duration
	gradient  tarang.Gradient
	boltColor tarang.Color
	rainColor tarang.Color
	target    tarang.Target
	lockAt    []time.Duration
	colors    []tarang.Color
	boltCols  []int
	strikeAt  []time.Duration
	height    int
	strikes   int
	elapsed   time.Duration
	cleared   bool
}

// Init lays out seeded bolt paths and derives each glyph's illumination time
// from the nearest strike.
func (t *thunderstorm) Init(target tarang.Target, seed uint64) {
	t.target = target
	t.height = max(0, target.Height)
	t.strikes = thunderstormStrikes
	n := len(target.Glyphs)
	t.lockAt = resizeDurations(t.lockAt, n)
	t.colors = resizeColors(t.colors, n)
	t.strikeAt = resizeDurations(t.strikeAt, t.strikes)
	t.boltCols = resizeInts(t.boltCols, t.strikes*t.height)

	rng := newRNG(seed)
	width := max(1, target.Width)
	for k := range t.strikes {
		x := rng.IntN(width)
		base := k * t.height
		for y := range t.height {
			t.boltCols[base+y] = x
			switch rng.IntN(3) {
			case 0:
				x--
			case 1:
				x++
			}
			x = min(width-1, max(0, x))
		}
	}

	base := time.Duration(float64(t.duration) * 0.10)
	span := time.Duration(float64(t.duration) * 0.45)
	for k := range t.strikes {
		if t.strikes == 1 {
			t.strikeAt[k] = base
			continue
		}
		t.strikeAt[k] = base + time.Duration(float64(span)*float64(k)/float64(t.strikes-1))
	}

	maxLock := t.duration * 75 / 100
	for i, g := range target.Glyphs {
		bestDist := math.MaxInt
		bestStrike := 0
		for k := range t.strikes {
			col := 0
			if t.height > 0 {
				col = t.boltCols[k*t.height+g.Y]
			}
			if d := absInt(col - g.X); d < bestDist {
				bestDist, bestStrike = d, k
			}
		}
		delay := time.Duration(float64(t.duration) * 0.20 * float64(bestDist) / float64(width))
		lock := t.strikeAt[bestStrike] + delay
		t.lockAt[i] = min(lock, maxLock)
		t.colors[i] = finalColor(t.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	t.Reset()
}

// Reset rewinds the storm, keeping the target and options.
func (t *thunderstorm) Reset() {
	t.elapsed = 0
	t.cleared = false
}

// Step advances the storm by dt and draws the current frame.
func (t *thunderstorm) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(t.target.Glyphs) == 0 {
		if t.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		t.cleared = true
		return true, true
	}

	if dt > 0 {
		t.elapsed += dt
	}
	progress := float64(t.elapsed) / float64(t.duration)
	done := progress >= 1
	stormy := !done && progress < 0.8

	dst.Clear(tarang.Style{})
	if stormy {
		t.drawRain(dst)
	}

	dim := shadeColor(t.rainColor, 0.35)
	spark := t.duration / 20
	sparkRate := max(time.Millisecond, t.duration/60)
	for i, g := range t.target.Glyphs {
		if done || !stormy || t.elapsed >= t.lockAt[i]+spark {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: t.colors[i]})
			continue
		}
		if t.elapsed >= t.lockAt[i] {
			sym := thunderstormSparks[(i+int(t.elapsed/sparkRate))%len(thunderstormSparks)]
			dst.SetRune(g.X, g.Y, sym, tarang.Style{FG: t.boltColor})
			continue
		}
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: dim})
	}

	if stormy {
		t.drawBolts(dst)
	}
	return true, done
}

// drawRain paints slanted rain streaks beneath the glyphs.
func (t *thunderstorm) drawRain(dst *tarang.Frame) {
	w, h := dst.Width(), dst.Height()
	if w == 0 || h == 0 {
		return
	}
	step := max(time.Millisecond, t.duration/60)
	phase := int(t.elapsed / step)
	style := tarang.Style{FG: t.rainColor}
	for y := range h {
		for x := range w {
			if (x*2+y*3+phase)%11 != 0 {
				continue
			}
			sym := '/'
			if (x+y)%2 == 0 {
				sym = '│'
			}
			dst.SetRune(x, y, sym, style)
		}
	}
}

// drawBolts paints any lightning bolts inside their flash window.
func (t *thunderstorm) drawBolts(dst *tarang.Frame) {
	if t.height == 0 {
		return
	}
	lead := t.duration / 45
	hold := t.duration / 10
	style := tarang.Style{FG: t.boltColor}
	for k := range t.strikes {
		at := t.strikeAt[k]
		if t.elapsed+lead < at || t.elapsed > at+hold {
			continue
		}
		base := k * t.height
		for y := range t.height {
			x := t.boltCols[base+y]
			sym := '│'
			if y+1 < t.height {
				switch next := t.boltCols[base+y+1]; {
				case next > x:
					sym = '╲'
				case next < x:
					sym = '╱'
				}
			}
			dst.SetRune(x, y, sym, style)
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
