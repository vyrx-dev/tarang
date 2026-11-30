package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BurnOption configures a [Burn] effect.
type BurnOption func(*burnConfig)

type burnConfig struct {
	duration      time.Duration
	gradient      tarang.Gradient
	flameGradient tarang.Gradient
}

// WithBurnDuration sets how long the fire takes to consume the text.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithBurnDuration(d time.Duration) BurnOption {
	return func(c *burnConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBurnGradient sets the color ramp cooled glyphs are revealed in.
//
// An empty gradient renders cooled glyphs unstyled.
func WithBurnGradient(g tarang.Gradient) BurnOption {
	return func(c *burnConfig) {
		c.gradient = g
	}
}

// WithBurnFlameGradient sets the color ramp cycled by burning flame glyphs.
//
// An empty gradient renders flame glyphs unstyled.
func WithBurnFlameGradient(g tarang.Gradient) BurnOption {
	return func(c *burnConfig) {
		c.flameGradient = g
	}
}

// burnFlameSymbols is the flicker ramp a burning cell cycles through.
var burnFlameSymbols = [5]rune{'\'', '.', '╻', '┃', '╿'}

// burnAsh is the dim color glyphs show before the fire reaches them.
var burnAsh = tarang.MustHex("#57534e")

// burnFlickerRate is how long each flame symbol stays on a burning cell.
const burnFlickerRate = 55 * time.Millisecond

// Burn ignites the text from seeded points along the bottom and lets the fire
// spread upward and outward, cooling glyphs back into their final colors.
func Burn(opts ...BurnOption) tarang.Effect {
	cfg := burnConfig{
		duration: 1600 * time.Millisecond,
		gradient: defaultGradient(),
		flameGradient: tarang.NewGradient(
			tarang.MustHex("#fffbeb"),
			tarang.MustHex("#facc15"),
			tarang.MustHex("#f97316"),
			tarang.MustHex("#dc2626"),
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &burn{
		duration:      cfg.duration,
		gradient:      cfg.gradient,
		flameGradient: cfg.flameGradient,
	}
}

type burn struct {
	duration      time.Duration
	gradient      tarang.Gradient
	flameGradient tarang.Gradient
	target        tarang.Target
	igniteAt      []time.Duration
	flickerDur    []time.Duration
	phase         []float64
	symOffset     []int
	colors        []tarang.Color
	elapsed       time.Duration
	cleared       bool
}

// Init precomputes each glyph's ignition time from seeded bottom origins.
func (b *burn) Init(target tarang.Target, seed uint64) {
	b.target = target
	n := len(target.Glyphs)
	b.igniteAt = resizeDurations(b.igniteAt, n)
	b.flickerDur = resizeDurations(b.flickerDur, n)
	b.phase = resizeFloats(b.phase, n)
	b.symOffset = resizeInts(b.symOffset, n)
	b.colors = resizeColors(b.colors, n)

	rng := newRNG(seed)
	const origins = 3
	var ox, oy [origins]float64
	for i := range origins {
		ox[i] = rng.Float64() * float64(max(1, target.Width))
		oy[i] = float64(max(0, target.Height-1)) * (0.75 + 0.25*rng.Float64())
	}

	// Store squared distances first so the spread can be normalized after the
	// farthest glyph is known.
	maxDist := 0.0
	for i, g := range target.Glyphs {
		dist := math.MaxFloat64
		for k := range origins {
			dx := float64(g.X) - ox[k]
			dy := float64(g.Y) - oy[k]
			if d := dx*dx + dy*dy; d < dist {
				dist = d
			}
		}
		dist = math.Sqrt(dist)
		b.phase[i] = dist
		if dist > maxDist {
			maxDist = dist
		}
	}
	if maxDist <= 0 {
		maxDist = 1
	}

	spread := time.Duration(float64(b.duration) * 0.55)
	base := time.Duration(float64(b.duration) * 0.10)
	flicker := time.Duration(float64(b.duration) * 0.30)
	for i, g := range target.Glyphs {
		norm := b.phase[i] / maxDist
		b.igniteAt[i] = base + time.Duration(float64(spread)*norm)
		b.flickerDur[i] = flicker
		b.phase[i] = rng.Float64() * 2 * math.Pi
		b.symOffset[i] = rng.IntN(len(burnFlameSymbols))
		b.colors[i] = finalColor(b.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	b.Reset()
}

// Reset rewinds the burn, keeping the target and options.
func (b *burn) Reset() {
	b.elapsed = 0
	b.cleared = false
}

// Step advances the burn by dt and draws the current frame.
func (b *burn) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
		if done || b.elapsed >= b.igniteAt[i]+b.flickerDur[i] {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: b.colors[i]})
			continue
		}
		if b.elapsed < b.igniteAt[i] {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: burnAsh})
			continue
		}

		local := b.elapsed - b.igniteAt[i]
		step := int(local / burnFlickerRate)
		sym := burnFlameSymbols[(step+b.symOffset[i])%len(burnFlameSymbols)]
		style := tarang.Style{}
		if len(b.flameGradient.Stops) > 0 {
			t := 0.5 + 0.5*math.Sin(float64(local)/float64(burnFlickerRate)+b.phase[i])
			style.FG = b.flameGradient.At(t)
		}
		dst.SetRune(g.X, g.Y, sym, style)
	}
	return true, done
}

// resizeFloats returns s resized to n, reusing its backing array.
func resizeFloats(s []float64, n int) []float64 {
	if cap(s) < n {
		return make([]float64, n)
	}
	return s[:n]
}

// resizeInts returns s resized to n, reusing its backing array.
func resizeInts(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// resizeColors returns s resized to n, reusing its backing array.
func resizeColors(s []tarang.Color, n int) []tarang.Color {
	if cap(s) < n {
		return make([]tarang.Color, n)
	}
	return s[:n]
}
