package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SweepOption configures a [Sweep] effect.
type SweepOption func(*sweepConfig)

type sweepConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	dir      Direction
}

// WithSweepDuration sets how long both sweep passes take.
//
// Non-positive durations are ignored, keeping the 1400ms default.
func WithSweepDuration(d time.Duration) SweepOption {
	return func(c *sweepConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSweepGradient sets the color ramp painted during the second pass.
//
// An empty gradient leaves the painted text unstyled.
func WithSweepGradient(g tarang.Gradient) SweepOption {
	return func(c *sweepConfig) {
		c.gradient = g
	}
}

// WithSweepDirection sets the axis the first pass sweeps along.
//
// The second pass runs back along the opposite direction.
func WithSweepDirection(dir Direction) SweepOption {
	return func(c *sweepConfig) {
		c.dir = dir
	}
}

// sweepEdgeWidth is the normalized width of the bright first-pass leading edge.
const sweepEdgeWidth = 0.14

// sweepFlashWidth is the normalized width of the second-pass wavefront flash.
const sweepFlashWidth = 0.12

// Sweep reveals text in two passes.
//
// The first pass sweeps along dir, drawing glyphs as dim gray characters with a
// bright leading edge. The second pass sweeps back along the opposite
// direction, painting every glyph into its final gradient color with a flash at
// the wavefront.
func Sweep(opts ...SweepOption) tarang.Effect {
	cfg := sweepConfig{
		duration: 1400 * time.Millisecond,
		gradient: defaultGradient(),
		dir:      LeftToRight,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &sweep{
		duration: cfg.duration,
		gradient: cfg.gradient,
		dir:      cfg.dir,
	}
}

type sweep struct {
	duration time.Duration
	gradient tarang.Gradient
	dir      Direction
	target   tarang.Target
	norms    []float64
	colors   []tarang.Color
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's sweep coordinate and final color.
func (s *sweep) Init(target tarang.Target, _ uint64) {
	s.target = target
	n := len(target.Glyphs)
	if cap(s.norms) < n {
		s.norms = make([]float64, n)
		s.colors = make([]tarang.Color, n)
	} else {
		s.norms = s.norms[:n]
		s.colors = s.colors[:n]
	}
	for i, g := range target.Glyphs {
		s.norms[i] = dirNorm(g.X, g.Y, target.Width, target.Height, s.dir)
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, s.dir)
	}
	s.Reset()
}

// Reset rewinds both passes, keeping the target and options.
func (s *sweep) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the sweep by dt and draws the current frame.
func (s *sweep) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
	progress := 1.0
	if s.duration > 0 {
		progress = math.Min(1, float64(s.elapsed)/float64(s.duration))
	}
	done := progress >= 1

	dst.Clear(tarang.Style{})
	unstyled := len(s.gradient.Stops) == 0
	if done {
		for i, g := range s.target.Glyphs {
			style := tarang.Style{}
			if !unstyled {
				style.FG = s.colors[i]
			}
			dst.SetGlyph(g.X, g.Y, g, style)
		}
		return true, true
	}

	dim := tarang.RGB(96, 102, 116)
	edge := tarang.RGB(235, 245, 255)

	if progress < 0.5 {
		p := progress * 2
		for i, g := range s.target.Glyphs {
			n := s.norms[i]
			if n > p {
				continue
			}
			if p-n < sweepEdgeWidth {
				r := '░'
				if p-n < sweepEdgeWidth*0.4 {
					r = '▒'
				}
				dst.SetRune(g.X, g.Y, r, tarang.Style{FG: edge})
				continue
			}
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: dim})
		}
		return true, false
	}

	p := (progress - 0.5) * 2
	front := 1 - p*(1+sweepFlashWidth)
	for i, g := range s.target.Glyphs {
		n := s.norms[i]
		if n < front {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: dim})
			continue
		}
		style := tarang.Style{}
		if !unstyled {
			style.FG = s.colors[i]
			if d := n - front; d < sweepFlashWidth {
				style.FG = s.colors[i].Lerp(edge, 1-d/sweepFlashWidth)
				style.Attr |= tarang.AttrBold
			}
		} else if d := n - front; d < sweepFlashWidth {
			style.FG = edge
			style.Attr |= tarang.AttrBold
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, false
}
