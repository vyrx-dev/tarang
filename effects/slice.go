package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SliceOption configures a [Slice] effect.
type SliceOption func(*sliceConfig)

type sliceConfig struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	gradient tarang.Gradient
}

// WithSliceDuration sets how long the two halves take to align.
//
// Non-positive durations are ignored, keeping the 1100ms default.
func WithSliceDuration(d time.Duration) SliceOption {
	return func(c *sliceConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSliceDirection sets the axis the text is split along and the edges the
// halves slide in from.
func WithSliceDirection(dir Direction) SliceOption {
	return func(c *sliceConfig) {
		c.dir = dir
	}
}

// WithSliceEase sets the easing curve applied to each half's travel.
//
// A nil function is ignored, keeping [ease.OutCubic].
func WithSliceEase(fn ease.Func) SliceOption {
	return func(c *sliceConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithSliceGradient sets the color ramp applied across the settled glyphs.
//
// An empty gradient renders glyphs unstyled.
func WithSliceGradient(g tarang.Gradient) SliceOption {
	return func(c *sliceConfig) {
		c.gradient = g
	}
}

// Slice splits the text into two halves and slides them together from opposite
// off-frame edges.
//
// Horizontal directions split rows into top and bottom halves, vertical
// directions split columns into left and right halves, and [Diagonal] splits
// along x+y.
func Slice(opts ...SliceOption) tarang.Effect {
	cfg := sliceConfig{
		duration: 1100 * time.Millisecond,
		dir:      LeftToRight,
		easeFn:   ease.OutCubic,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &slice{
		duration: cfg.duration,
		dir:      cfg.dir,
		easeFn:   cfg.easeFn,
		gradient: cfg.gradient,
	}
}

type slice struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	gradient tarang.Gradient
	target   tarang.Target
	groups   []uint8
	startX   []int
	startY   []int
	colors   []tarang.Color
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's half, off-frame start, and final color.
func (s *slice) Init(target tarang.Target, _ uint64) {
	s.target = target
	n := len(target.Glyphs)
	if cap(s.groups) < n {
		s.groups = make([]uint8, n)
		s.startX = make([]int, n)
		s.startY = make([]int, n)
		s.colors = make([]tarang.Color, n)
	} else {
		s.groups = s.groups[:n]
		s.startX = s.startX[:n]
		s.startY = s.startY[:n]
		s.colors = s.colors[:n]
	}

	for i, g := range target.Glyphs {
		s.groups[i] = sliceGroup(g, s.dir, target.Width, target.Height)
	}
	// A single row or column leaves one side empty, so fall back to splitting
	// the reading order into two equal halves.
	if n > 0 && sliceUniform(s.groups) {
		for i := range n {
			s.groups[i] = uint8(i * 2 / n)
		}
	}

	for i, g := range target.Glyphs {
		s.startX[i], s.startY[i] = sliceStart(g, int(s.groups[i]), s.dir, target.Width, target.Height)
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, s.dir)
	}
	s.Reset()
}

// Reset rewinds the slide, keeping the target and options.
func (s *slice) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the slide by dt and draws the current frame.
func (s *slice) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
	t := 1.0
	if !done {
		t = s.easeFn(clamp01(float64(s.elapsed) / float64(s.duration)))
	}

	dst.Clear(tarang.Style{})
	for i, g := range s.target.Glyphs {
		x := lerpRound(s.startX[i], g.X, t)
		y := lerpRound(s.startY[i], g.Y, t)
		dst.SetGlyph(x, y, g, tarang.Style{FG: s.colors[i]})
	}
	return true, done
}

// sliceGroup returns the half a glyph belongs to for the split axis.
func sliceGroup(g tarang.Glyph, dir Direction, w, h int) uint8 {
	switch dir {
	case TopToBottom, BottomToTop:
		if g.X*2 < w {
			return 0
		}
		return 1
	case Diagonal:
		if 2*(g.X+g.Y) < w+h-2 {
			return 0
		}
		return 1
	default:
		if g.Y*2 < h {
			return 0
		}
		return 1
	}
}

// sliceUniform reports whether every glyph landed in the same half.
func sliceUniform(groups []uint8) bool {
	for _, g := range groups[1:] {
		if g != groups[0] {
			return false
		}
	}
	return true
}

// sliceStart returns the off-frame coordinate a half travels in from.
func sliceStart(g tarang.Glyph, group int, dir Direction, w, h int) (int, int) {
	switch dir {
	case TopToBottom:
		if group == 0 {
			return g.X, g.Y - h
		}
		return g.X, g.Y + h
	case BottomToTop:
		if group == 0 {
			return g.X, g.Y + h
		}
		return g.X, g.Y - h
	case Diagonal:
		if group == 0 {
			return g.X - w, g.Y - h
		}
		return g.X + w, g.Y + h
	case RightToLeft:
		if group == 0 {
			return g.X + w, g.Y
		}
		return g.X - w, g.Y
	default:
		if group == 0 {
			return g.X - w, g.Y
		}
		return g.X + w, g.Y
	}
}
