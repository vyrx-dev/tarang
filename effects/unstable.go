package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// UnstableOption configures an [Unstable] effect.
type UnstableOption func(*unstableConfig)

type unstableConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
}

// WithUnstableDuration sets how long the three phases take.
//
// Non-positive durations are ignored, keeping the 1700ms default.
func WithUnstableDuration(d time.Duration) UnstableOption {
	return func(c *unstableConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithUnstableGradient sets the color ramp the glyphs cool into.
//
// An empty gradient renders the final text unstyled.
func WithUnstableGradient(g tarang.Gradient) UnstableOption {
	return func(c *unstableConfig) {
		c.gradient = g
	}
}

// WithUnstableColor sets the hot color glyphs heat toward before exploding.
func WithUnstableColor(c tarang.Color) UnstableOption {
	return func(cfg *unstableConfig) {
		cfg.color = c
	}
}

// Unstable jitters glyphs around the center, explodes them toward the canvas
// edges, then pulls them back into their target cells.
func Unstable(opts ...UnstableOption) tarang.Effect {
	cfg := unstableConfig{
		duration: 1700 * time.Millisecond,
		gradient: defaultGradient(),
		color:    tarang.MustHex("#ff6b35"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &unstable{
		duration: cfg.duration,
		gradient: cfg.gradient,
		color:    cfg.color,
	}
}

const (
	unstableHeat     = 0.30
	unstableBurst    = 0.60
	unstableWaveSize = 128
)

type unstable struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	target   tarang.Target

	spawnX   []float64
	spawnY   []float64
	explodeX []float64
	explodeY []float64
	phaseX   []float64
	phaseY   []float64
	freqX    []float64
	freqY    []float64
	colors   []tarang.Color
	wave     []float64

	elapsed time.Duration
	done    bool
}

// Init precomputes each glyph's jitter phase, spawn point, and blast target.
func (u *unstable) Init(target tarang.Target, seed uint64) {
	u.target = target

	n := len(target.Glyphs)
	if cap(u.spawnX) < n {
		u.spawnX = make([]float64, n)
		u.spawnY = make([]float64, n)
		u.explodeX = make([]float64, n)
		u.explodeY = make([]float64, n)
		u.phaseX = make([]float64, n)
		u.phaseY = make([]float64, n)
		u.freqX = make([]float64, n)
		u.freqY = make([]float64, n)
		u.colors = make([]tarang.Color, n)
	} else {
		u.spawnX = u.spawnX[:n]
		u.spawnY = u.spawnY[:n]
		u.explodeX = u.explodeX[:n]
		u.explodeY = u.explodeY[:n]
		u.phaseX = u.phaseX[:n]
		u.phaseY = u.phaseY[:n]
		u.freqX = u.freqX[:n]
		u.freqY = u.freqY[:n]
		u.colors = u.colors[:n]
	}
	if cap(u.wave) < unstableWaveSize {
		u.wave = make([]float64, unstableWaveSize)
	} else {
		u.wave = u.wave[:unstableWaveSize]
	}
	for k := range u.wave {
		u.wave[k] = math.Sin(2 * math.Pi * float64(k) / float64(unstableWaveSize))
	}

	rng := newRNG(seed)
	centerX := float64(max(0, target.Width-1)) / 2
	centerY := float64(max(0, target.Height-1)) / 2
	halfW := math.Max(1, float64(max(0, target.Width-1))/2)
	halfH := math.Max(1, float64(max(0, target.Height-1))/2)
	spreadX := float64(target.Width) / 3
	spreadY := float64(target.Height) / 3

	for i, g := range target.Glyphs {
		u.colors[i] = finalColor(u.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
		u.spawnX[i] = centerX + (rng.Float64()*2-1)*spreadX
		u.spawnY[i] = centerY + (rng.Float64()*2-1)*spreadY
		u.phaseX[i] = rng.Float64() * 2 * math.Pi
		u.phaseY[i] = rng.Float64() * 2 * math.Pi
		u.freqX[i] = 15 + rng.Float64()*15
		u.freqY[i] = 15 + rng.Float64()*15

		dx := float64(g.X) - centerX
		dy := float64(g.Y) - centerY
		if math.Abs(dx) < 1e-9 && math.Abs(dy) < 1e-9 {
			angle := rng.Float64() * 2 * math.Pi
			dx = math.Cos(angle)
			dy = math.Sin(angle)
		}
		scaleX := math.Inf(1)
		if math.Abs(dx) > 1e-9 {
			scaleX = halfW / math.Abs(dx)
		}
		scaleY := math.Inf(1)
		if math.Abs(dy) > 1e-9 {
			scaleY = halfH / math.Abs(dy)
		}
		scale := math.Min(scaleX, scaleY)
		if math.IsInf(scale, 1) {
			scale = 1
		}
		u.explodeX[i] = centerX + dx*scale
		u.explodeY[i] = centerY + dy*scale
	}
	u.Reset()
}

// Reset rewinds the phases, keeping the target and motion.
func (u *unstable) Reset() {
	u.elapsed = 0
	u.done = false
}

// Step advances the phases by dt and draws the current frame.
func (u *unstable) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(u.target.Glyphs) == 0 {
		if u.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		u.done = true
		return true, true
	}

	if dt > 0 {
		u.elapsed += dt
	}
	p := clamp01(float64(u.elapsed) / float64(u.duration))
	done := u.elapsed >= u.duration

	dst.Clear(tarang.Style{})
	unstyled := len(u.gradient.Stops) == 0
	seconds := float64(u.elapsed) / float64(time.Second)

	for i, g := range u.target.Glyphs {
		fc := u.colors[i]
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}

		var x, y float64
		var style tarang.Style
		switch {
		case p < unstableHeat:
			heat := p / unstableHeat
			amp := 0.35 + 2.2*heat
			x = u.spawnX[i] + amp*unstableWave(seconds*u.freqX[i]+u.phaseX[i], u.wave)
			y = u.spawnY[i] + amp*unstableWave(seconds*u.freqY[i]+u.phaseY[i], u.wave)
			style.FG = u.hotColor(fc, heat, unstyled)
		case p < unstableBurst:
			burst := (p - unstableHeat) / (unstableBurst - unstableHeat)
			t := ease.InCubic(burst)
			x = u.spawnX[i] + (u.explodeX[i]-u.spawnX[i])*t
			y = u.spawnY[i] + (u.explodeY[i]-u.spawnY[i])*t
			style.FG = u.hotColor(fc, 1, unstyled)
		default:
			pull := (p - unstableBurst) / (1 - unstableBurst)
			t := ease.OutCubic(pull)
			x = u.explodeX[i] + (float64(g.X)-u.explodeX[i])*t
			y = u.explodeY[i] + (float64(g.Y)-u.explodeY[i])*t
			style.FG = u.hotColor(fc, 1-pull, unstyled)
		}
		dst.SetGlyph(int(math.Round(x)), int(math.Round(y)), g, style)
	}

	u.done = done
	return true, done
}

// hotColor blends a glyph's final color toward the hot color by heat.
func (u *unstable) hotColor(fc tarang.Color, heat float64, unstyled bool) tarang.Color {
	if unstyled {
		return tarang.Color{}
	}
	if !u.color.Set {
		return fc
	}
	return fc.Lerp(u.color, clamp01(heat))
}

// unstableWave samples the shared jitter table at a phase in radians.
func unstableWave(phase float64, table []float64) float64 {
	idx := int(phase * (unstableWaveSize / (2 * math.Pi)))
	return table[idx&(unstableWaveSize-1)]
}
