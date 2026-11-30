package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// MiddleOutOption configures a [MiddleOut] effect.
type MiddleOutOption func(*middleOutConfig)

type middleOutConfig struct {
	duration time.Duration
	vertical bool
	easeFn   ease.Func
	gradient tarang.Gradient
}

// WithMiddleOutDuration sets how long the two-phase expansion takes.
//
// Non-positive durations are ignored, keeping the 1300ms default.
func WithMiddleOutDuration(d time.Duration) MiddleOutOption {
	return func(c *middleOutConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithMiddleOutEase sets the easing curve applied within each phase.
//
// A nil function is ignored, keeping [ease.InOutCubic].
func WithMiddleOutEase(fn ease.Func) MiddleOutOption {
	return func(c *middleOutConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithMiddleOutGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithMiddleOutGradient(g tarang.Gradient) MiddleOutOption {
	return func(c *middleOutConfig) {
		c.gradient = g
	}
}

// WithMiddleOutVertical selects the center line glyphs expand onto.
//
// The default false grows onto the center row first, then expands vertically.
// True grows onto the center column first, then expands horizontally.
func WithMiddleOutVertical(v bool) MiddleOutOption {
	return func(c *middleOutConfig) {
		c.vertical = v
	}
}

// MiddleOut expands glyphs from the canvas center in two phases.
//
// Glyphs first reach the center row or column, then spread to their target
// cells.
func MiddleOut(opts ...MiddleOutOption) tarang.Effect {
	cfg := middleOutConfig{
		duration: 1300 * time.Millisecond,
		easeFn:   ease.InOutCubic,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &middleOut{
		duration: cfg.duration,
		vertical: cfg.vertical,
		easeFn:   cfg.easeFn,
		gradient: cfg.gradient,
	}
}

type middleOut struct {
	duration time.Duration
	vertical bool
	easeFn   ease.Func
	gradient tarang.Gradient
	target   tarang.Target
	colors   []tarang.Color
	cx, cy   int
	elapsed  time.Duration
	cleared  bool
}

// middleOutSplit is the fraction of the animation spent reaching the center
// line.
const middleOutSplit = 0.45

// Init precomputes each glyph's final color and the canvas center.
func (m *middleOut) Init(target tarang.Target, _ uint64) {
	m.target = target
	m.cx = target.Width / 2
	m.cy = target.Height / 2

	n := len(target.Glyphs)
	if cap(m.colors) < n {
		m.colors = make([]tarang.Color, n)
	} else {
		m.colors = m.colors[:n]
	}
	for i, g := range target.Glyphs {
		m.colors[i] = finalColor(m.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	m.Reset()
}

// Reset rewinds the expansion, keeping the target and options.
func (m *middleOut) Reset() {
	m.elapsed = 0
	m.cleared = false
}

// Step advances the expansion by dt and draws the current frame.
func (m *middleOut) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(m.target.Glyphs) == 0 {
		if m.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		m.cleared = true
		return true, true
	}

	if dt > 0 {
		m.elapsed += dt
	}
	done := m.elapsed >= m.duration
	p := 1.0
	if !done {
		p = clamp01(float64(m.elapsed) / float64(m.duration))
	}

	var first, second float64
	if p < middleOutSplit {
		first = m.easeFn(p / middleOutSplit)
	} else {
		first = 1
		second = m.easeFn((p - middleOutSplit) / (1 - middleOutSplit))
	}

	dst.Clear(tarang.Style{})
	for i, g := range m.target.Glyphs {
		lineX, lineY := g.X, m.cy
		if m.vertical {
			lineX, lineY = m.cx, g.Y
		}

		x, y := lerpRound(m.cx, lineX, first), lerpRound(m.cy, lineY, first)
		if p >= middleOutSplit {
			x = lerpRound(lineX, g.X, second)
			y = lerpRound(lineY, g.Y, second)
		}
		dst.SetGlyph(x, y, g, tarang.Style{FG: m.colors[i]})
	}
	return true, done
}
