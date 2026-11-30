package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// OverflowOption configures an [Overflow] effect.
type OverflowOption func(*overflowConfig)

type overflowConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	cycles   int
}

// WithOverflowDuration sets how long the overflow pass takes.
//
// Non-positive durations are ignored, keeping the 1500ms default.
func WithOverflowDuration(d time.Duration) OverflowOption {
	return func(c *overflowConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithOverflowGradient sets the color ramp applied to settled rows.
//
// An empty gradient renders rows unstyled.
func WithOverflowGradient(g tarang.Gradient) OverflowOption {
	return func(c *overflowConfig) {
		c.gradient = g
	}
}

// WithOverflowCycles sets how many shuffled overflow passes run.
//
// Values below 1 are clamped to 1.
func WithOverflowCycles(n int) OverflowOption {
	return func(c *overflowConfig) {
		c.cycles = max(1, n)
	}
}

// Overflow scrolls shuffled rows upward before settling the real rows home.
func Overflow(opts ...OverflowOption) tarang.Effect {
	cfg := overflowConfig{
		duration: 1500 * time.Millisecond,
		gradient: defaultGradient(),
		cycles:   3,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &overflow{
		duration: cfg.duration,
		gradient: cfg.gradient,
		cycles:   cfg.cycles,
	}
}

type overflow struct {
	duration    time.Duration
	gradient    tarang.Gradient
	cycles      int
	target      tarang.Target
	rowStart    []int
	order       []int
	colors      []tarang.Color
	overflowEnd time.Duration
	elapsed     time.Duration
	cleared     bool
}

// Init prepares the effect for target, indexing rows and shuffling their order.
func (o *overflow) Init(target tarang.Target, seed uint64) {
	o.target = target
	h := max(0, target.Height)
	o.rowStart = resizeInts(o.rowStart, h+1)
	o.order = resizeInts(o.order, h)
	o.colors = resizeColors(o.colors, len(target.Glyphs))
	o.overflowEnd = o.duration * 3 / 4

	gi := 0
	for y := range h {
		o.rowStart[y] = gi
		for gi < len(target.Glyphs) && target.Glyphs[gi].Y == y {
			gi++
		}
	}
	o.rowStart[h] = gi

	for i := range h {
		o.order[i] = i
	}
	rng := newRNG(seed)
	for i := h - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		o.order[i], o.order[j] = o.order[j], o.order[i]
	}
	for i, g := range target.Glyphs {
		o.colors[i] = finalColor(o.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	o.Reset()
}

// Reset rewinds the overflow pass, keeping the target and options.
func (o *overflow) Reset() {
	o.elapsed = 0
	o.cleared = false
}

// Step advances the overflow pass by dt and draws the current frame.
func (o *overflow) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(o.target.Glyphs) == 0 {
		if o.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		o.cleared = true
		return true, true
	}

	if dt > 0 {
		o.elapsed += dt
	}
	done := o.elapsed >= o.duration
	dst.Clear(tarang.Style{})

	if done {
		o.drawFinal(dst)
		return true, true
	}
	if o.overflowEnd > 0 && o.elapsed < o.overflowEnd {
		o.drawOverflow(dst)
	} else {
		o.drawTransition(dst)
	}
	return true, false
}

func (o *overflow) drawFinal(dst *tarang.Frame) {
	for i, g := range o.target.Glyphs {
		style := tarang.Style{}
		if len(o.gradient.Stops) > 0 {
			style.FG = o.colors[i]
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
}

func (o *overflow) drawOverflow(dst *tarang.Frame) {
	h := len(o.order)
	if h == 0 {
		return
	}
	passLen := o.overflowEnd / time.Duration(o.cycles)
	if passLen <= 0 {
		passLen = time.Nanosecond
	}
	pass := int(o.elapsed / passLen)
	if pass >= o.cycles {
		pass = o.cycles - 1
	}
	if pass < 0 {
		pass = 0
	}
	local := clamp01(float64(o.elapsed-time.Duration(pass)*passLen) / float64(passLen))
	scroll := int(math.Round(local * float64(h)))
	tint := overflowTint(pass)
	for y := range h {
		o.drawRow(dst, o.order[(y+scroll)%h], y, tint, true)
	}
}

func (o *overflow) drawTransition(dst *tarang.Frame) {
	h := len(o.order)
	if h == 0 {
		return
	}
	denom := o.duration - o.overflowEnd
	q := 1.0
	if denom > 0 {
		q = clamp01(float64(o.elapsed-o.overflowEnd) / float64(denom))
	}
	shift := int(math.Round((1 - q) * float64(h)))
	if shift < 0 {
		shift = 0
	} else if shift > h {
		shift = h
	}
	tint := overflowTint(o.cycles - 1)
	for y := range h {
		if y < shift {
			o.drawRow(dst, o.order[(y+shift)%h], y, tint, true)
			continue
		}
		o.drawRow(dst, y-shift, y, tarang.Color{}, false)
	}
}

func (o *overflow) drawRow(dst *tarang.Frame, row, screenY int, tint tarang.Color, tinted bool) {
	if row < 0 || row+1 >= len(o.rowStart) {
		return
	}
	start, end := o.rowStart[row], o.rowStart[row+1]
	for i := start; i < end; i++ {
		g := o.target.Glyphs[i]
		style := tarang.Style{}
		if len(o.gradient.Stops) > 0 {
			c := o.colors[i]
			if tinted {
				c = c.Lerp(tint, 0.35)
			}
			style.FG = c
		}
		dst.SetGlyph(g.X, screenY, g, style)
	}
}

func overflowTint(pass int) tarang.Color {
	switch ((pass % 3) + 3) % 3 {
	case 1:
		return tarang.RGB(129, 140, 248)
	case 2:
		return tarang.RGB(244, 114, 182)
	default:
		return tarang.RGB(56, 189, 248)
	}
}
