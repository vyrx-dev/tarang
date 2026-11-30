package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// RainOption configures a [Rain] effect.
type RainOption func(*rainConfig)

type rainConfig struct {
	duration  time.Duration
	easeFn    ease.Func
	dropColor tarang.Color
	gradient  tarang.Gradient
}

// WithRainDuration sets how long glyphs take to fall and settle.
//
// Non-positive durations are ignored, keeping the 1200ms default.
func WithRainDuration(d time.Duration) RainOption {
	return func(c *rainConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithRainEase sets the easing curve applied to each glyph's fall.
//
// A nil function is ignored, keeping the default ease.OutQuad.
func WithRainEase(fn ease.Func) RainOption {
	return func(c *rainConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithRainDropColor sets the color of glyphs while they are falling.
func WithRainDropColor(c tarang.Color) RainOption {
	return func(cfg *rainConfig) {
		cfg.dropColor = c
	}
}

// WithRainGradient sets the color ramp glyphs settle into.
//
// An empty gradient keeps falling glyphs in the drop color and settles them
// unstyled.
func WithRainGradient(g tarang.Gradient) RainOption {
	return func(c *rainConfig) {
		c.gradient = g
	}
}

// Rain drops glyphs from the top edge with staggered delays and settles them
// into their target cells.
func Rain(opts ...RainOption) tarang.Effect {
	cfg := rainConfig{
		duration:  1200 * time.Millisecond,
		easeFn:    ease.OutQuad,
		dropColor: tarang.MustHex("#38bdf8"),
		gradient:  defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &rain{
		duration:  cfg.duration,
		easeFn:    cfg.easeFn,
		dropColor: cfg.dropColor,
		gradient:  cfg.gradient,
	}
}

type rain struct {
	duration  time.Duration
	easeFn    ease.Func
	dropColor tarang.Color
	gradient  tarang.Gradient
	target    tarang.Target
	delay     []time.Duration
	fallDur   []time.Duration
	elapsed   time.Duration
	done      bool
}

// Init prepares the effect for target, staggering each glyph's fall from seed.
func (r *rain) Init(target tarang.Target, seed uint64) {
	r.target = target

	n := len(target.Glyphs)
	r.delay = resizeDurations(r.delay, n)
	r.fallDur = resizeDurations(r.fallDur, n)

	rng := newRNG(seed)
	half := r.duration / 2
	lowFall := r.duration * 35 / 100
	for i := range n {
		r.delay[i] = time.Duration(rng.Int64N(int64(half) + 1))
		fall := lowFall
		if span := half - lowFall; span > 0 {
			fall += time.Duration(rng.Int64N(int64(span) + 1))
		}
		if fall < time.Nanosecond {
			fall = time.Nanosecond
		}
		r.fallDur[i] = fall
	}
	r.Reset()
}

// Reset rewinds the falls, keeping the target and timing.
func (r *rain) Reset() {
	r.elapsed = 0
	r.done = false
}

// Step advances the falls by dt and draws the current frame.
func (r *rain) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(r.target.Glyphs) == 0 {
		if r.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		r.done = true
		return true, true
	}

	if dt > 0 {
		r.elapsed += dt
	}

	dst.Clear(tarang.Style{})
	unstyled := len(r.gradient.Stops) == 0
	for i, g := range r.target.Glyphs {
		if r.elapsed < r.delay[i] {
			// Not spawned yet.
			continue
		}
		fc := finalColor(r.gradient, g.X, g.Y, r.target.Width, r.target.Height, LeftToRight)
		if r.elapsed < r.delay[i]+r.fallDur[i] {
			t := r.easeFn(float64(r.elapsed-r.delay[i]) / float64(r.fallDur[i]))
			y := int(math.Round(-1 + t*float64(g.Y+1)))
			color := r.dropColor
			if !unstyled {
				color = r.dropColor.Lerp(fc, t)
			}
			if t > 0.8 {
				dst.SetGlyph(g.X, y, g, tarang.Style{FG: color})
			} else {
				dst.SetRune(g.X, y, '|', tarang.Style{FG: color})
			}
			continue
		}
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
	}

	r.done = r.elapsed >= r.duration
	return true, r.done
}
