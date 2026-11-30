package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// CrumbleOption configures a [Crumble] effect.
type CrumbleOption func(*crumbleConfig)

type crumbleConfig struct {
	duration time.Duration
	gradient tarang.Gradient
}

// WithCrumbleDuration sets how long the three phases take.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithCrumbleDuration(d time.Duration) CrumbleOption {
	return func(c *crumbleConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithCrumbleGradient sets the color ramp the text reforms into.
//
// An empty gradient renders the text, dust, and final frame unstyled.
func WithCrumbleGradient(g tarang.Gradient) CrumbleOption {
	return func(c *crumbleConfig) {
		c.gradient = g
	}
}

// Crumble dissolves text into dust, vacuums the dust upward, and streams it
// back into the original glyph positions.
func Crumble(opts ...CrumbleOption) tarang.Effect {
	cfg := crumbleConfig{
		duration: 1800 * time.Millisecond,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &crumble{
		duration: cfg.duration,
		gradient: cfg.gradient,
	}
}

const (
	crumblePhase1 = 0.35
	crumblePhase2 = 0.65
	crumbleFall   = 0.05
)

var (
	crumbleDust   = [3]rune{'·', '.', '˙'}
	crumbleAsh    = tarang.RGB(120, 110, 100)
	crumbleBright = tarang.RGB(230, 225, 210)
)

type crumble struct {
	duration time.Duration
	gradient tarang.Gradient
	target   tarang.Target

	crumbleAt []float64
	vacuumAt  []float64
	reformAt  []float64
	drift     []float64
	colors    []tarang.Color

	elapsed time.Duration
	done    bool
}

// Init precomputes the staggered crumble, vacuum, and reform timings.
func (c *crumble) Init(target tarang.Target, seed uint64) {
	c.target = target

	n := len(target.Glyphs)
	if cap(c.crumbleAt) < n {
		c.crumbleAt = make([]float64, n)
		c.vacuumAt = make([]float64, n)
		c.reformAt = make([]float64, n)
		c.drift = make([]float64, n)
		c.colors = make([]tarang.Color, n)
	} else {
		c.crumbleAt = c.crumbleAt[:n]
		c.vacuumAt = c.vacuumAt[:n]
		c.reformAt = c.reformAt[:n]
		c.drift = c.drift[:n]
		c.colors = c.colors[:n]
	}

	rng := newRNG(seed)
	for i, g := range target.Glyphs {
		c.crumbleAt[i] = 0.04 + rng.Float64()*0.24
		c.vacuumAt[i] = rng.Float64() * 0.35
		c.reformAt[i] = rng.Float64() * 0.5
		c.drift[i] = rng.Float64()*2 - 1
		c.colors[i] = finalColor(c.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	c.Reset()
}

// Reset rewinds the phases, keeping the target and timings.
func (c *crumble) Reset() {
	c.elapsed = 0
	c.done = false
}

// Step advances the phases by dt and draws the current frame.
func (c *crumble) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(c.target.Glyphs) == 0 {
		if c.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		c.done = true
		return true, true
	}

	if dt > 0 {
		c.elapsed += dt
	}
	p := clamp01(float64(c.elapsed) / float64(c.duration))
	done := c.elapsed >= c.duration

	dst.Clear(tarang.Style{})
	unstyled := len(c.gradient.Stops) == 0
	bottom := max(0, c.target.Height-1)
	centerX := float64(max(0, c.target.Width-1)) / 2

	for i, g := range c.target.Glyphs {
		fc := c.colors[i]
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}

		switch {
		case p < crumblePhase1:
			if p < c.crumbleAt[i] {
				// Still solid: dim toward ash as the crumble approaches.
				style := tarang.Style{}
				if !unstyled {
					dim := clamp01(p/crumblePhase1) * 0.85
					style.FG = fc.Lerp(crumbleAsh, dim)
				}
				dst.SetGlyph(g.X, g.Y, g, style)
				continue
			}
			fall := clamp01((p - c.crumbleAt[i]) / crumbleFall)
			style := tarang.Style{}
			if !unstyled {
				style.FG = fc.Lerp(crumbleAsh, fall)
			}
			if fall < 1 {
				y := lerpRound(g.Y, bottom, ease.InQuad(fall))
				x := g.X + int(math.Round(c.drift[i]*fall))
				dst.SetRune(x, y, crumbleDust[i%len(crumbleDust)], style)
				continue
			}
			dst.SetRune(g.X+int(math.Round(c.drift[i])), bottom, crumbleDust[i%len(crumbleDust)], style)

		case p < crumblePhase2:
			q := (p - crumblePhase1) / (crumblePhase2 - crumblePhase1)
			local := 0.0
			if q > c.vacuumAt[i] {
				local = clamp01((q - c.vacuumAt[i]) / (1 - c.vacuumAt[i]))
			}
			pull := ease.InCubic(local)
			x := float64(g.X) + math.Round(c.drift[i])
			x += (centerX - x) * pull
			y := float64(bottom) * (1 - pull)
			style := tarang.Style{}
			if !unstyled {
				style.FG = crumbleAsh
			}
			dst.SetRune(int(math.Round(x)), int(math.Round(y)), crumbleDust[i%len(crumbleDust)], style)

		default:
			r := (p - crumblePhase2) / (1 - crumblePhase2)
			local := 0.0
			if r > c.reformAt[i] {
				local = clamp01((r - c.reformAt[i]) / (1 - c.reformAt[i]))
			}
			t := ease.OutCubic(local)
			x := lerpRound(int(math.Round(centerX)), g.X, t)
			y := lerpRound(0, g.Y, t)
			style := tarang.Style{}
			if !unstyled {
				style.FG = crumbleBright.Lerp(fc, t)
			}
			dst.SetGlyph(x, y, g, style)
		}
	}

	c.done = done
	return true, done
}
