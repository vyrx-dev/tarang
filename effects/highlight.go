package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// HighlightOption configures a [Highlight] effect.
type HighlightOption func(*highlightConfig)

type highlightConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	color          tarang.Color
	customColor    bool
	dir            Direction
	width          int
}

// WithHighlightDuration scales the full sweep to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithHighlightDuration(d time.Duration) HighlightOption {
	return func(c *highlightConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithHighlightGradient sets the color ramp the settled text sits in.
//
// An empty gradient renders the text unstyled.
func WithHighlightGradient(g tarang.Gradient) HighlightOption {
	return func(c *highlightConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithHighlightColor sets the peak color of the specular band.
//
// By default each glyph brightens its own base color by 1.75, matching
// terminaltexteffects; an explicit color replaces that derived peak.
func WithHighlightColor(c tarang.Color) HighlightOption {
	return func(cfg *highlightConfig) {
		cfg.color = c
		cfg.customColor = true
	}
}

// WithHighlightDirection sets the grouping the specular band sweeps along.
//
// The default is [Diagonal], matching terminaltexteffects' diagonal
// bottom-left to top-right character groups.
func WithHighlightDirection(dir Direction) HighlightOption {
	return func(c *highlightConfig) {
		c.dir = dir
	}
}

// WithHighlightWidth sets the width of the specular band in gradient steps.
//
// terminaltexteffects measures the width as a positive integer number of steps
// per half of the band. Non-positive values are ignored, keeping the 8-step
// default; positive values round to the nearest step and clamp to at least 1.
func WithHighlightWidth(w float64) HighlightOption {
	return func(c *highlightConfig) {
		if w > 0 {
			c.width = max(int(math.Round(w)), 1)
		}
	}
}

// TTE HighlightConfig defaults.
const (
	highlightBrightness = 1.75
	highlightWidth      = 8
	highlightGradSteps  = 12
	highlightEaseSteps  = 100
	highlightFrameTicks = 2
	highlightEdgeSteps  = 3
	highlightSceneBase  = 1 + highlightEdgeSteps + highlightEdgeSteps // fixed colors besides the middle run
)

var highlightDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

// highlightInOutCirc mirrors terminaltexteffects' in_out_circ easing.
func highlightInOutCirc(t float64) float64 {
	if t < 0.5 {
		return (1 - math.Sqrt(1-(2*t)*(2*t))) / 2
	}
	u := -2*t + 2
	return (math.Sqrt(1-u*u) + 1) / 2
}

type highlightGlyph struct {
	// Mutable simulation state (rewound in Reset).
	active     bool
	sceneLive  bool
	sceneFrame int
	sceneTicks int
	drawFrame  int
}

// Highlight runs a specular band across the text in terminaltexteffects'
// diagonal character groups.
//
// Groups are eased in over 100 ticks with in-out-circ; each glyph then plays a
// two-tick-per-frame gradient that brightens its vertical final color and
// settles back to it.
func Highlight(opts ...HighlightOption) tarang.Effect {
	cfg := highlightConfig{
		gradient: tarang.NewGradient(
			highlightDefaultStops[0],
			highlightDefaultStops[1],
			highlightDefaultStops[2],
		),
		dir:   Diagonal,
		width: highlightWidth,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &highlight{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		color:          cfg.color,
		customColor:    cfg.customColor,
		dir:            cfg.dir,
		width:          cfg.width,
	}
}

type highlight struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	color          tarang.Color
	customColor    bool
	dir            Direction
	width          int

	target    tarang.Target
	height    int
	unstyled  bool
	frames    int
	totalTick int

	glyphs     []highlightGlyph
	colors     []tarang.Color // frames colors per glyph, flattened
	order      []int
	groupStart []int
	spectrum   []tarang.Color
	scratch    []tarang.Color

	// Simulation state (rewound in Reset).
	easerStep    int
	selected     int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes the TTE group order, the vertical final gradient, and each
// glyph's specular gradient.
func (h *highlight) Init(target tarang.Target, _ uint64) {
	h.target = target
	h.height = target.Height
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || h.height <= 0 {
		h.glyphs = h.glyphs[:0]
		h.colors = h.colors[:0]
		h.order = h.order[:0]
		h.groupStart = h.groupStart[:0]
		h.totalTick = 0
		h.Reset()
		return
	}

	h.unstyled = h.customGradient && len(h.gradient.Stops) == 0
	h.frames = h.width + highlightSceneBase

	var stops []tarang.Color
	if h.customGradient {
		stops = h.gradient.Stops
	} else {
		stops = highlightDefaultStops[:]
	}
	steps := [1]int{highlightGradSteps}
	h.spectrum = tteBuildSpectrum(h.spectrum, stops, steps[:])

	maxY := target.Glyphs[0].Y
	minY := target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	if cap(h.glyphs) < n {
		h.glyphs = make([]highlightGlyph, n)
	} else {
		h.glyphs = h.glyphs[:n]
	}
	if cap(h.colors) < n*h.frames {
		h.colors = make([]tarang.Color, n*h.frames)
	} else {
		h.colors = h.colors[:n*h.frames]
	}
	h.scratch = resizeColors(h.scratch, h.frames)

	rampSteps := [3]int{highlightEdgeSteps, h.width, highlightEdgeSteps}
	var rampStops [4]tarang.Color
	for i, g := range target.Glyphs {
		index := i * h.frames
		base := tarang.Color{}
		if !h.unstyled && len(h.spectrum) > 0 {
			frac := 0.0
			if maxY > minY {
				// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
				frac = float64(maxY-g.Y) / float64(maxY-minY)
			}
			base = tteSpectrumAt(h.spectrum, frac)
		}
		if h.unstyled && !h.customColor {
			// Nothing to brighten: the glyphs stay fully unstyled.
			continue
		}
		peak := h.color
		if !h.customColor {
			peak = tteAdjustBrightness(base, highlightBrightness)
		}
		rampStops = [4]tarang.Color{base, peak, peak, base}
		ramp := tteBuildSpectrum(h.scratch[:0], rampStops[:], rampSteps[:])
		copy(h.colors[index:index+h.frames], ramp)
	}

	h.buildGroups()

	h.totalTick = 0
	if h.duration > 0 {
		h.Reset()
		const maxDryTicks = 20000
		for !h.done && h.tick < maxDryTicks {
			h.advanceTick()
		}
		h.totalTick = h.tick
	}
	h.Reset()
}

// buildGroups flattens the TTE grouping into group order and records the
// cumulative start of every group.
func (h *highlight) buildGroups() {
	n := len(h.target.Glyphs)
	h.order = resizeInts(h.order, n)
	for i := range n {
		h.order[i] = i
	}

	dir := h.dir
	slices.SortStableFunc(h.order, func(a, b int) int {
		ga, gb := h.target.Glyphs[a], h.target.Glyphs[b]
		switch dir {
		case LeftToRight:
			if ga.X != gb.X {
				return ga.X - gb.X
			}
			return gb.Y - ga.Y
		case RightToLeft:
			if ga.X != gb.X {
				return gb.X - ga.X
			}
			return gb.Y - ga.Y
		case TopToBottom:
			if ga.Y != gb.Y {
				return ga.Y - gb.Y
			}
			return ga.X - gb.X
		case BottomToTop:
			if ga.Y != gb.Y {
				return gb.Y - ga.Y
			}
			return ga.X - gb.X
		default: // Diagonal bottom-left to top-right, then bottom-up within a group.
			ka := h.diagonalKey(ga.X, ga.Y)
			kb := h.diagonalKey(gb.X, gb.Y)
			if ka != kb {
				return ka - kb
			}
			return gb.Y - ga.Y
		}
	})

	h.groupStart = h.groupStart[:0]
	h.groupStart = append(h.groupStart, 0)
	for i := 1; i < n; i++ {
		if h.groupKey(i-1) != h.groupKey(i) {
			h.groupStart = append(h.groupStart, i)
		}
	}
	h.groupStart = append(h.groupStart, n)
}

// diagonalKey returns terminaltexteffects' bottom-left to top-right diagonal
// index, which ignores the constant canvas-height offset.
func (h *highlight) diagonalKey(x, y int) int {
	return x - y
}

func (h *highlight) groupKey(orderPos int) int {
	g := h.target.Glyphs[h.order[orderPos]]
	switch h.dir {
	case LeftToRight, RightToLeft:
		return g.X
	case TopToBottom, BottomToTop:
		return g.Y
	default:
		return h.diagonalKey(g.X, g.Y)
	}
}

// Reset rewinds the sweep, keeping the target and options.
func (h *highlight) Reset() {
	h.easerStep = 0
	h.selected = 0
	h.tick = 0
	h.elapsed = 0
	h.drawnInitial = false
	h.done = len(h.glyphs) == 0

	for i := range h.glyphs {
		g := &h.glyphs[i]
		g.active = false
		g.sceneLive = false
		g.sceneFrame = 0
		g.sceneTicks = 0
		g.drawFrame = 0
	}
}

// Step advances the highlight by dt and draws the current frame.
func (h *highlight) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(h.glyphs) == 0 {
		if h.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		h.drawnInitial = true
		h.done = true
		return true, true
	}

	if h.done && h.drawnInitial {
		return false, true
	}

	if dt > 0 {
		h.elapsed += dt
	}

	targetTick := h.targetTick()

	if !h.drawnInitial {
		if h.duration > 0 && h.totalTick <= 1 && h.elapsed < h.duration {
			h.drawnInitial = true
			h.render(dst)
			return true, false
		}
		h.advanceTick()
		h.drawnInitial = true
		for h.tick < targetTick && !h.done {
			h.advanceTick()
		}
		h.render(dst)
		return true, h.finished()
	}

	if h.duration > 0 && h.totalTick <= 1 && h.elapsed < h.duration {
		return false, false
	}

	if targetTick <= h.tick {
		return false, false
	}

	for h.tick < targetTick && !h.done {
		h.advanceTick()
	}
	h.render(dst)
	return true, h.finished()
}

// finished reports whether the effect is complete. At native speed the host
// presents the finished frame for one more step, matching the interval a 60 FPS
// host shows terminaltexteffects' final frame before iteration stops. An
// explicit duration reports completion on the tick that reaches it.
func (h *highlight) finished() bool {
	return h.done && h.duration > 0
}

// targetTick returns the 1-based simulation tick the current elapsed time maps
// to. Native playback rounds to the nearest 60 FPS tick and counts the frame at
// t=0; an explicit duration maps elapsed time across the measured final tick.
func (h *highlight) targetTick() int {
	if h.duration > 0 {
		return tteScaleTargetTick(h.elapsed, h.duration, h.totalTick) + 1
	}
	return tteScaleTargetTick(h.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick steps the sequence easer, activates newly selected groups, then
// advances every active glyph's scene.
func (h *highlight) advanceTick() {
	h.tick++

	prev := h.selected
	if h.easerStep < highlightEaseSteps {
		h.easerStep++
		eased := clamp01(highlightInOutCirc(float64(h.easerStep) / float64(highlightEaseSteps)))
		groups := len(h.groupStart) - 1
		length := int(eased * float64(groups))
		// Endpoint rounding can otherwise leave the final group unselected.
		if h.easerStep == highlightEaseSteps && math.Abs(eased-1) <= 1e-12 {
			length = groups
		}
		if length > prev {
			start := h.groupStart[prev]
			end := h.groupStart[length]
			for _, idx := range h.order[start:end] {
				g := &h.glyphs[idx]
				g.active = true
				g.sceneLive = true
				g.sceneFrame = 0
				g.sceneTicks = 0
				g.drawFrame = 0
			}
		}
		h.selected = length
	}

	anyActive := false
	for i := range h.glyphs {
		g := &h.glyphs[i]
		if !g.active {
			continue
		}
		if !g.sceneLive {
			g.active = false
			continue
		}
		// TTE returns the current frame's visual, then advances playback.
		g.drawFrame = min(g.sceneFrame, h.frames-1)
		g.sceneTicks++
		if g.sceneTicks >= highlightFrameTicks {
			g.sceneTicks = 0
			g.sceneFrame++
			if g.sceneFrame >= h.frames {
				g.sceneLive = false
				g.active = false
				continue
			}
		}
		anyActive = true
	}

	if h.easerStep >= highlightEaseSteps && !anyActive {
		h.done = true
	}
}

func (h *highlight) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range h.glyphs {
		g := &h.glyphs[i]
		var st tarang.Style
		if !h.unstyled {
			st.FG = h.colors[i*h.frames+g.drawFrame]
		}
		dst.SetGlyph(h.target.Glyphs[i].X, h.target.Glyphs[i].Y, h.target.Glyphs[i], st)
	}
}
