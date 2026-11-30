package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// WipeOption configures a [Wipe] effect.
type WipeOption func(*wipeConfig)

type wipeConfig struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	gradient tarang.Gradient
}

// WithWipeDuration sets how long the reveal takes.
//
// Non-positive durations are ignored, keeping the 800ms default.
func WithWipeDuration(d time.Duration) WipeOption {
	return func(c *wipeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithWipeDirection sets the axis the reveal sweeps along.
func WithWipeDirection(dir Direction) WipeOption {
	return func(c *wipeConfig) {
		c.dir = dir
	}
}

// WithWipeEase sets the easing curve applied to reveal progress.
//
// A nil function is ignored, keeping [ease.InOutQuad].
func WithWipeEase(fn ease.Func) WipeOption {
	return func(c *wipeConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithWipeGradient sets the color ramp applied across revealed glyphs.
//
// An empty gradient renders unstyled text.
func WithWipeGradient(g tarang.Gradient) WipeOption {
	return func(c *wipeConfig) {
		c.gradient = g
	}
}

// Wipe reveals text along a direction behind a bright moving edge.
func Wipe(opts ...WipeOption) tarang.Effect {
	cfg := wipeConfig{
		duration: 800 * time.Millisecond,
		dir:      LeftToRight,
		easeFn:   ease.InOutQuad,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &wipe{
		duration: cfg.duration,
		dir:      cfg.dir,
		easeFn:   cfg.easeFn,
		gradient: cfg.gradient,
	}
}

type wipe struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	gradient tarang.Gradient
	target   tarang.Target
	norms    []float64
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's sweep coordinate and rewinds the reveal.
func (w *wipe) Init(target tarang.Target, _ uint64) {
	w.target = target
	n := len(target.Glyphs)
	if cap(w.norms) < n {
		w.norms = make([]float64, n)
	} else {
		w.norms = w.norms[:n]
	}
	for i, g := range target.Glyphs {
		w.norms[i] = dirNorm(g.X, g.Y, target.Width, target.Height, w.dir)
	}
	w.Reset()
}

// Reset rewinds the reveal, keeping the target and options.
func (w *wipe) Reset() {
	w.elapsed = 0
	w.cleared = false
}

// Step advances the reveal by dt and draws the current frame.
func (w *wipe) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(w.target.Glyphs) == 0 {
		if w.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		w.cleared = true
		return true, true
	}

	if dt > 0 {
		w.elapsed += dt
	}
	done := w.elapsed >= w.duration
	p := w.easeFn(clamp01(float64(w.elapsed) / float64(w.duration)))

	dst.Clear(tarang.Style{})
	unstyled := len(w.gradient.Stops) == 0
	white := tarang.RGB(255, 255, 255)
	for i, g := range w.target.Glyphs {
		if w.norms[i] > p {
			continue
		}
		// The trailing edge fades from white into the final gradient color.
		edge := clamp01((p - w.norms[i]) / 0.15)
		if done {
			edge = 1
		}
		var style tarang.Style
		if !unstyled {
			fc := finalColor(w.gradient, g.X, g.Y, w.target.Width, w.target.Height, w.dir)
			style.FG = white.Lerp(fc, edge)
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, done
}
