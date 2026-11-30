package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// ScatteredOption configures a [Scattered] effect.
type ScatteredOption func(*scatteredConfig)

type scatteredConfig struct {
	duration time.Duration
	easeFn   ease.Func
	gradient tarang.Gradient
}

// WithScatteredDuration sets how long glyphs take to converge.
//
// Non-positive durations are ignored, keeping the 1300ms default.
func WithScatteredDuration(d time.Duration) ScatteredOption {
	return func(c *scatteredConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithScatteredEase sets the easing curve applied to each glyph's trajectory.
//
// A nil function is ignored, keeping [ease.OutBack].
func WithScatteredEase(fn ease.Func) ScatteredOption {
	return func(c *scatteredConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithScatteredGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithScatteredGradient(g tarang.Gradient) ScatteredOption {
	return func(c *scatteredConfig) {
		c.gradient = g
	}
}

// Scattered starts every glyph at a seeded random cell and converges it onto
// its target with a slight per-glyph stagger.
func Scattered(opts ...ScatteredOption) tarang.Effect {
	cfg := scatteredConfig{
		duration: 1300 * time.Millisecond,
		easeFn:   ease.OutBack,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &scattered{
		duration: cfg.duration,
		easeFn:   cfg.easeFn,
		gradient: cfg.gradient,
	}
}

type scattered struct {
	duration time.Duration
	easeFn   ease.Func
	gradient tarang.Gradient
	target   tarang.Target
	startX   []int
	startY   []int
	delay    []time.Duration
	travel   []time.Duration
	colors   []tarang.Color
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's seeded start cell, stagger, and final color.
func (s *scattered) Init(target tarang.Target, seed uint64) {
	s.target = target
	n := len(target.Glyphs)
	if cap(s.startX) < n {
		s.startX = make([]int, n)
		s.startY = make([]int, n)
		s.delay = make([]time.Duration, n)
		s.travel = make([]time.Duration, n)
		s.colors = make([]tarang.Color, n)
	} else {
		s.startX = s.startX[:n]
		s.startY = s.startY[:n]
		s.delay = s.delay[:n]
		s.travel = s.travel[:n]
		s.colors = s.colors[:n]
	}

	rng := newRNG(seed)
	w := max(1, target.Width)
	h := max(1, target.Height)
	stagger := s.duration / 4
	for i, g := range target.Glyphs {
		s.startX[i] = rng.IntN(w)
		s.startY[i] = rng.IntN(h)
		s.delay[i] = time.Duration(rng.Int64N(int64(stagger) + 1))
		s.travel[i] = s.duration - s.delay[i]
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	s.Reset()
}

// Reset rewinds the convergence, keeping the target and precomputed paths.
func (s *scattered) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the convergence by dt and draws the current frame.
func (s *scattered) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
		if s.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.cleared = true
		return true, true
	}

	if dt > 0 {
		s.elapsed += dt
	}
	done := s.elapsed >= s.duration

	dst.Clear(tarang.Style{})
	for i, g := range s.target.Glyphs {
		local := clamp01(float64(s.elapsed-s.delay[i]) / float64(s.travel[i]))
		t := s.easeFn(local)
		x := lerpRound(s.startX[i], g.X, t)
		y := lerpRound(s.startY[i], g.Y, t)
		dst.SetGlyph(x, y, g, tarang.Style{FG: s.colors[i]})
	}
	return true, done
}
