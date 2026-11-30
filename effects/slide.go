package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SlideOption configures a [Slide] effect.
type SlideOption func(*slideConfig)

type slideConfig struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	stagger  time.Duration
	gradient tarang.Gradient
}

// WithSlideDuration sets how long each glyph takes to reach its home cell.
//
// Non-positive durations are ignored, keeping the 900ms default.
func WithSlideDuration(d time.Duration) SlideOption {
	return func(c *slideConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSlideDirection sets the edge the glyphs enter from.
func WithSlideDirection(dir Direction) SlideOption {
	return func(c *slideConfig) {
		c.dir = dir
	}
}

// WithSlideEase sets the easing curve applied to each glyph's travel.
//
// A nil function is ignored, keeping [ease.OutCubic].
func WithSlideEase(fn ease.Func) SlideOption {
	return func(c *slideConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithSlideStagger sets the delay between successive rows or columns.
//
// Negative durations are ignored, keeping the 40ms default. Zero starts every
// glyph together.
func WithSlideStagger(d time.Duration) SlideOption {
	return func(c *slideConfig) {
		if d >= 0 {
			c.stagger = d
		}
	}
}

// WithSlideGradient sets the color ramp applied across the settled glyphs.
//
// An empty gradient renders unstyled text.
func WithSlideGradient(g tarang.Gradient) SlideOption {
	return func(c *slideConfig) {
		c.gradient = g
	}
}

// Slide moves glyphs from off-frame start cells into their target positions.
//
// Rows, columns, or diagonals start in sequence according to the stagger.
func Slide(opts ...SlideOption) tarang.Effect {
	cfg := slideConfig{
		duration: 900 * time.Millisecond,
		dir:      LeftToRight,
		easeFn:   ease.OutCubic,
		stagger:  40 * time.Millisecond,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &slide{
		duration: cfg.duration,
		dir:      cfg.dir,
		easeFn:   cfg.easeFn,
		stagger:  cfg.stagger,
		gradient: cfg.gradient,
	}
}

type slide struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	stagger  time.Duration
	gradient tarang.Gradient
	target   tarang.Target
	startX   []int
	startY   []int
	delay    []time.Duration
	colors   []tarang.Color
	total    time.Duration
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's off-frame start, stagger delay, final color,
// and the total animation duration.
func (s *slide) Init(target tarang.Target, _ uint64) {
	s.target = target
	n := len(target.Glyphs)
	if cap(s.startX) < n {
		s.startX = make([]int, n)
		s.startY = make([]int, n)
		s.delay = make([]time.Duration, n)
		s.colors = make([]tarang.Color, n)
	} else {
		s.startX = s.startX[:n]
		s.startY = s.startY[:n]
		s.delay = s.delay[:n]
		s.colors = s.colors[:n]
	}

	maxGroup := 0
	for i, g := range target.Glyphs {
		group := slideGroup(g, s.dir)
		if group > maxGroup {
			maxGroup = group
		}
		s.delay[i] = time.Duration(group) * s.stagger
		s.startX[i], s.startY[i] = slideStart(g, s.dir, target.Width, target.Height)
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, s.dir)
	}
	s.total = time.Duration(maxGroup)*s.stagger + s.duration
	s.Reset()
}

// Reset rewinds the slide, keeping the target and options.
func (s *slide) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the slide by dt and draws the current frame.
func (s *slide) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
	done := s.elapsed >= s.total

	dst.Clear(tarang.Style{})
	for i, g := range s.target.Glyphs {
		style := tarang.Style{FG: s.colors[i]}
		if done {
			dst.SetGlyph(g.X, g.Y, g, style)
			continue
		}
		local := clamp01(float64(s.elapsed-s.delay[i]) / float64(s.duration))
		t := s.easeFn(local)
		dst.SetGlyph(lerpRound(s.startX[i], g.X, t), lerpRound(s.startY[i], g.Y, t), g, style)
	}
	return true, done
}

// slideGroup maps a glyph to the stagger group for the slide direction.
func slideGroup(g tarang.Glyph, dir Direction) int {
	switch dir {
	case TopToBottom, BottomToTop:
		return g.X
	case Diagonal:
		return g.X + g.Y
	default:
		return g.Y
	}
}

// slideStart returns the off-frame coordinate a glyph travels in from.
func slideStart(g tarang.Glyph, dir Direction, w, h int) (int, int) {
	switch dir {
	case RightToLeft:
		return g.X + w, g.Y
	case TopToBottom:
		return g.X, g.Y - h
	case BottomToTop:
		return g.X, g.Y + h
	case Diagonal:
		return g.X - w, g.Y - h
	default:
		return g.X - w, g.Y
	}
}

func lerpRound(from, to int, t float64) int {
	return int(math.Round(float64(from) + (float64(to)-float64(from))*t))
}
