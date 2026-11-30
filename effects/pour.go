package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// PourOption configures a [Pour] effect.
type PourOption func(*pourConfig)

type pourConfig struct {
	duration time.Duration
	dir      Direction
	easeFn   ease.Func
	gradient tarang.Gradient
}

// WithPourDuration sets how long the pour takes.
//
// Non-positive durations are ignored, keeping the 1400ms default.
func WithPourDuration(d time.Duration) PourOption {
	return func(c *pourConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithPourDirection sets the edge glyphs slide in from and the sweep order.
func WithPourDirection(dir Direction) PourOption {
	return func(c *pourConfig) {
		c.dir = dir
	}
}

// WithPourEase sets the easing curve applied to each glyph's slide.
//
// A nil function is ignored, keeping [ease.OutQuad].
func WithPourEase(fn ease.Func) PourOption {
	return func(c *pourConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithPourGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithPourGradient(g tarang.Gradient) PourOption {
	return func(c *pourConfig) {
		c.gradient = g
	}
}

// Pour slides glyphs in from outside the canvas in a serpentine sweep.
//
// Vertical directions pour rows top-to-bottom or bottom-to-top; horizontal
// directions pour columns. Within each row or column the sweep alternates
// direction.
func Pour(opts ...PourOption) tarang.Effect {
	cfg := pourConfig{
		duration: 1400 * time.Millisecond,
		dir:      TopToBottom,
		easeFn:   ease.OutQuad,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &pour{
		duration: cfg.duration,
		dir:      cfg.dir,
		easeFn:   cfg.easeFn,
		gradient: cfg.gradient,
	}
}

type pour struct {
	duration   time.Duration
	dir        Direction
	easeFn     ease.Func
	gradient   tarang.Gradient
	target     tarang.Target
	startX     []int
	startY     []int
	delay      []time.Duration
	colors     []tarang.Color
	counts     []int
	cursor     []int
	groupStart []int
	travel     time.Duration
	elapsed    time.Duration
	cleared    bool
}

// Init assigns each glyph its sweep order, off-frame start, and final color.
func (p *pour) Init(target tarang.Target, _ uint64) {
	p.target = target
	n := len(target.Glyphs)
	if cap(p.startX) < n {
		p.startX = make([]int, n)
		p.startY = make([]int, n)
		p.delay = make([]time.Duration, n)
		p.colors = make([]tarang.Color, n)
	} else {
		p.startX = p.startX[:n]
		p.startY = p.startY[:n]
		p.delay = p.delay[:n]
		p.colors = p.colors[:n]
	}

	horizontal := p.dir == LeftToRight || p.dir == RightToLeft
	groups := max(1, target.Height)
	if horizontal {
		groups = max(1, target.Width)
	}
	p.counts = resizeInts(p.counts, groups)
	p.cursor = resizeInts(p.cursor, groups)
	p.groupStart = resizeInts(p.groupStart, groups)
	clear(p.counts)
	clear(p.cursor)

	for _, g := range target.Glyphs {
		p.counts[pourGroup(g, horizontal)]++
	}

	sum := 0
	if p.dir == BottomToTop || p.dir == RightToLeft {
		for group := groups - 1; group >= 0; group-- {
			p.groupStart[group] = sum
			sum += p.counts[group]
		}
	} else {
		for group := range groups {
			p.groupStart[group] = sum
			sum += p.counts[group]
		}
	}

	spread := p.duration * 6 / 10
	den := int64(max(1, n-1))
	var maxDelay time.Duration
	for i, g := range target.Glyphs {
		group := pourGroup(g, horizontal)
		rank := p.cursor[group]
		p.cursor[group]++
		if group%2 == 1 {
			rank = p.counts[group] - 1 - rank
		}
		order := p.groupStart[group] + rank
		p.delay[i] = time.Duration(int64(order) * int64(spread) / den)
		maxDelay = max(maxDelay, p.delay[i])
		p.startX[i], p.startY[i] = pourStart(g, p.dir, target.Width, target.Height)
		p.colors[i] = finalColor(p.gradient, g.X, g.Y, target.Width, target.Height, p.dir)
	}

	p.travel = max(p.duration-maxDelay, time.Nanosecond)
	p.Reset()
}

// Reset rewinds the pour, keeping the target and options.
func (p *pour) Reset() {
	p.elapsed = 0
	p.cleared = false
}

// Step advances the pour by dt and draws the current frame.
func (p *pour) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(p.target.Glyphs) == 0 {
		if p.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		p.cleared = true
		return true, true
	}

	if dt > 0 {
		p.elapsed += dt
	}
	done := p.elapsed >= p.duration

	dst.Clear(tarang.Style{})
	for i, g := range p.target.Glyphs {
		local := clamp01(float64(p.elapsed-p.delay[i]) / float64(p.travel))
		t := p.easeFn(local)
		x := lerpRound(p.startX[i], g.X, t)
		y := lerpRound(p.startY[i], g.Y, t)
		dst.SetGlyph(x, y, g, tarang.Style{FG: p.colors[i]})
	}
	return true, done
}

// pourGroup returns the row or column a glyph is poured with.
func pourGroup(g tarang.Glyph, horizontal bool) int {
	if horizontal {
		return g.X
	}
	return g.Y
}

// pourStart returns the off-frame coordinate a glyph slides in from.
func pourStart(g tarang.Glyph, dir Direction, w, h int) (int, int) {
	switch dir {
	case BottomToTop:
		return g.X, g.Y + h
	case LeftToRight:
		return g.X - w, g.Y
	case RightToLeft:
		return g.X + w, g.Y
	case Diagonal:
		return g.X - w, g.Y - h
	default:
		return g.X, g.Y - h
	}
}

// resizeInts resizes an int slice to n, reusing its backing array.
func resizeInts(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}
