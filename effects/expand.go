package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// ExpandOption configures an [Expand] effect.
type ExpandOption func(*expandConfig)

type expandConfig struct {
	duration time.Duration
	easeFn   ease.Func
	gradient tarang.Gradient
}

// WithExpandDuration sets how long glyphs take to travel from the center.
//
// Non-positive durations are ignored, keeping the 1100ms default.
func WithExpandDuration(d time.Duration) ExpandOption {
	return func(c *expandConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithExpandEase sets the easing curve applied to each glyph's travel.
//
// A nil function is ignored, keeping [ease.OutCubic].
func WithExpandEase(fn ease.Func) ExpandOption {
	return func(c *expandConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithExpandGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithExpandGradient(g tarang.Gradient) ExpandOption {
	return func(c *expandConfig) {
		c.gradient = g
	}
}

// Expand grows glyphs outward from the canvas center into their target cells.
//
// Each glyph follows a straight eased path and fades from the first gradient
// stop to its final gradient color.
func Expand(opts ...ExpandOption) tarang.Effect {
	cfg := expandConfig{
		duration: 1100 * time.Millisecond,
		easeFn:   ease.OutCubic,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &expand{
		duration: cfg.duration,
		easeFn:   cfg.easeFn,
		gradient: cfg.gradient,
	}
}

type expand struct {
	duration   time.Duration
	easeFn     ease.Func
	gradient   tarang.Gradient
	target     tarang.Target
	colors     []tarang.Color
	startColor tarang.Color
	cx, cy     int
	elapsed    time.Duration
	cleared    bool
}

// Init precomputes each glyph's final color and the canvas center.
func (e *expand) Init(target tarang.Target, _ uint64) {
	e.target = target
	e.cx = target.Width / 2
	e.cy = target.Height / 2
	e.startColor = e.gradient.At(0)

	n := len(target.Glyphs)
	if cap(e.colors) < n {
		e.colors = make([]tarang.Color, n)
	} else {
		e.colors = e.colors[:n]
	}
	for i, g := range target.Glyphs {
		e.colors[i] = finalColor(e.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	e.Reset()
}

// Reset rewinds the expansion, keeping the target and options.
func (e *expand) Reset() {
	e.elapsed = 0
	e.cleared = false
}

// Step advances the expansion by dt and draws the current frame.
func (e *expand) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(e.target.Glyphs) == 0 {
		if e.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		e.cleared = true
		return true, true
	}

	if dt > 0 {
		e.elapsed += dt
	}
	done := e.elapsed >= e.duration
	t := 1.0
	if !done {
		t = e.easeFn(clamp01(float64(e.elapsed) / float64(e.duration)))
	}

	dst.Clear(tarang.Style{})
	for i, g := range e.target.Glyphs {
		x := lerpRound(e.cx, g.X, t)
		y := lerpRound(e.cy, g.Y, t)
		dst.SetGlyph(x, y, g, tarang.Style{FG: e.startColor.Lerp(e.colors[i], t)})
	}
	return true, done
}
