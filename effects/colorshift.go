package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// ColorShiftOption configures a [ColorShift] effect.
type ColorShiftOption func(*colorShiftConfig)

type colorShiftConfig struct {
	duration time.Duration
	loop     bool
	dir      Direction
	gradient tarang.Gradient
}

// WithColorShiftDuration sets how long one full gradient cycle takes.
//
// Non-positive durations are ignored, keeping the 1500ms default.
func WithColorShiftDuration(d time.Duration) ColorShiftOption {
	return func(c *colorShiftConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithColorShiftLoop keeps the gradient cycling forever when on.
//
// A looping effect never reports done.
func WithColorShiftLoop(loop bool) ColorShiftOption {
	return func(c *colorShiftConfig) {
		c.loop = loop
	}
}

// WithColorShiftDirection sets the axis the gradient sweeps along.
func WithColorShiftDirection(dir Direction) ColorShiftOption {
	return func(c *colorShiftConfig) {
		c.dir = dir
	}
}

// WithColorShiftGradient sets the color ramp applied to the text.
//
// An empty gradient renders the text unstyled.
func WithColorShiftGradient(g tarang.Gradient) ColorShiftOption {
	return func(c *colorShiftConfig) {
		c.gradient = g
	}
}

// ColorShift slides a gradient wave across static glyphs.
//
// In finite mode the wave travels one cycle and settles on the gradient's
// natural left-to-right mapping. In loop mode it cycles forever.
func ColorShift(opts ...ColorShiftOption) tarang.Effect {
	cfg := colorShiftConfig{
		duration: 1500 * time.Millisecond,
		dir:      LeftToRight,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &colorShift{
		duration: cfg.duration,
		loop:     cfg.loop,
		dir:      cfg.dir,
		gradient: cfg.gradient,
	}
}

type colorShift struct {
	duration time.Duration
	loop     bool
	dir      Direction
	gradient tarang.Gradient
	target   tarang.Target
	coord    []float64
	elapsed  time.Duration
	cleared  bool
}

// Init prepares the effect for target and rewinds the phase.
func (c *colorShift) Init(target tarang.Target, _ uint64) {
	c.target = target
	n := len(target.Glyphs)
	if cap(c.coord) < n {
		c.coord = make([]float64, n)
	} else {
		c.coord = c.coord[:n]
	}
	for i, g := range target.Glyphs {
		c.coord[i] = dirNorm(g.X, g.Y, target.Width, target.Height, c.dir)
	}
	c.Reset()
}

// Reset rewinds the phase, keeping the target and options.
func (c *colorShift) Reset() {
	c.elapsed = 0
	c.cleared = false
}

// Step advances the gradient phase by dt and draws the current frame.
func (c *colorShift) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(c.target.Glyphs) == 0 {
		dst.Clear(tarang.Style{})
		if c.loop {
			return false, false
		}
		if c.cleared {
			return false, true
		}
		c.cleared = true
		return true, true
	}

	if dt > 0 {
		c.elapsed += dt
	}
	phase := 0.0
	done := false
	if c.loop {
		if c.duration > 0 {
			phase = math.Mod(float64(c.elapsed)/float64(c.duration), 1)
		}
	} else {
		phase = 1
		if c.duration > 0 {
			phase = math.Min(1, float64(c.elapsed)/float64(c.duration))
		}
		done = c.elapsed >= c.duration
	}

	dst.Clear(tarang.Style{})
	for i, g := range c.target.Glyphs {
		u := math.Mod(c.coord[i]+phase, 1)
		if done {
			// The settled frame samples the base gradient exactly so the final
			// colors do not depend on floating-point phase drift.
			u = c.coord[i]
		}
		style := tarang.Style{}
		if len(c.gradient.Stops) > 0 {
			style.FG = c.gradient.At(u)
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, done
}
