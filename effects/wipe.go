package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// WipeOption configures a [Wipe] effect.
type WipeOption func(*wipeConfig)

type wipeConfig struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool
}

// WithWipeDuration scales the full reveal sequence to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithWipeDuration(d time.Duration) WipeOption {
	return func(c *wipeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithWipeDirection sets the grouping the reveal sweeps along.
//
// The default is [Diagonal], matching terminaltexteffects' diagonal top-left to
// bottom-right character groups.
func WithWipeDirection(dir Direction) WipeOption {
	return func(c *wipeConfig) {
		c.dir = dir
	}
}

// WithWipeEase sets the easing curve applied to reveal progress.
//
// A nil function is ignored, keeping the terminaltexteffects in-out-circ
// default.
func WithWipeEase(fn ease.Func) WipeOption {
	return func(c *wipeConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithWipeGradient sets the color ramp revealed glyphs settle into.
//
// An empty gradient renders revealed glyphs unstyled.
func WithWipeGradient(g tarang.Gradient) WipeOption {
	return func(c *wipeConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE WipeConfig defaults.
const (
	wipeEaseSteps   = 100
	wipeGradSteps   = 12
	wipeFrameFrames = 3
	wipeSceneFrames = wipeGradSteps + 1 // 13 gradient frames per revealed glyph
)

var wipeDefaultStops = [3]tarang.Color{
	tarang.MustHex("#833ab4"),
	tarang.MustHex("#fd1d1d"),
	tarang.MustHex("#fcb045"),
}

// wipeInOutCirc mirrors terminaltexteffects' in_out_circ easing.
func wipeInOutCirc(t float64) float64 {
	if t < 0.5 {
		return (1 - math.Sqrt(1-(2*t)*(2*t))) / 2
	}
	u := -2*t + 2
	return (math.Sqrt(1-u*u) + 1) / 2
}

type wipeGlyph struct {
	finalColor tarang.Color
	colors     [wipeSceneFrames]tarang.Color

	// Mutable simulation state (rewound in Reset).
	visible    bool
	active     bool
	sceneFrame int
	sceneTicks int
	drawFrame  int
}

// Wipe reveals text along a direction behind a bright moving edge.
//
// Characters appear in terminaltexteffects' spatial group order, then play a
// per-character gradient scene that fades the leading edge color into the
// vertical final gradient.
func Wipe(opts ...WipeOption) tarang.Effect {
	cfg := wipeConfig{
		dir:    Diagonal,
		easeFn: wipeInOutCirc,
		gradient: tarang.NewGradient(
			wipeDefaultStops[0],
			wipeDefaultStops[1],
			wipeDefaultStops[2],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &wipe{
		duration:       cfg.duration,
		dir:            cfg.dir,
		easeFn:         cfg.easeFn,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type wipe struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool

	target    tarang.Target
	unstyled  bool
	totalTick int

	glyphs     []wipeGlyph
	order      []int
	groupStart []int
	spectrum   []tarang.Color
	active     []int
	inActive   []bool

	// Simulation state (rewound in Reset).
	easerStep    int
	easerGroups  int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes the TTE group order, the vertical final gradient, and each
// glyph's 13-frame wipe gradient.
func (w *wipe) Init(target tarang.Target, _ uint64) {
	w.target = target
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		w.glyphs = w.glyphs[:0]
		w.order = w.order[:0]
		w.groupStart = w.groupStart[:0]
		w.active = w.active[:0]
		w.inActive = w.inActive[:0]
		w.totalTick = 0
		w.Reset()
		return
	}

	w.unstyled = w.customGradient && len(w.gradient.Stops) == 0

	// Build the vertical final gradient spectrum over the text bounding box.
	var stops []tarang.Color
	if w.customGradient {
		stops = w.gradient.Stops
	} else {
		stops = wipeDefaultStops[:]
	}
	steps := [1]int{wipeGradSteps}
	w.spectrum = tteBuildSpectrum(w.spectrum, stops, steps[:])

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	w.glyphs = resizeWipeGlyphs(w.glyphs, n)
	w.inActive = resizeBools(w.inActive, n)

	var pair [2]tarang.Color
	var sceneTmp [wipeSceneFrames]tarang.Color
	for i, g := range target.Glyphs {
		wg := &w.glyphs[i]
		*wg = wipeGlyph{}
		if w.unstyled || len(w.spectrum) == 0 {
			continue
		}
		frac := 0.0
		if maxY > minY {
			// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
			frac = float64(maxY-g.Y) / float64(maxY-minY)
		}
		wg.finalColor = tteSpectrumAt(w.spectrum, frac)
		pair[0] = w.spectrum[0]
		pair[1] = wg.finalColor
		ramp := tteBuildSpectrum(sceneTmp[:0], pair[:], steps[:])
		copy(wg.colors[:], ramp)
	}

	w.buildOrder()

	if cap(w.active) < n {
		w.active = make([]int, 0, n)
	} else {
		w.active = w.active[:0]
	}

	w.totalTick = 0
	if w.duration > 0 {
		w.Reset()
		const maxDryTicks = 20000
		for !w.done && w.tick < maxDryTicks {
			w.advanceTick()
		}
		w.totalTick = w.tick
	}
	w.Reset()
}

// buildOrder flattens the TTE spatial groups into a single glyph index order
// and records the cumulative start of every group.
func (w *wipe) buildOrder() {
	n := len(w.target.Glyphs)
	w.order = resizeInts(w.order, n)
	for i := range n {
		w.order[i] = i
	}

	dir := w.dir
	slices.SortStableFunc(w.order, func(a, b int) int {
		ga, gb := w.target.Glyphs[a], w.target.Glyphs[b]
		switch dir {
		case LeftToRight, RightToLeft:
			if ga.X != gb.X {
				if dir == LeftToRight {
					return ga.X - gb.X
				}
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
		default: // Diagonal: column - row ascending, then bottom-to-top.
			ka, kb := ga.X+ga.Y, gb.X+gb.Y
			if ka != kb {
				return ka - kb
			}
			return ga.X - gb.X
		}
	})

	w.groupStart = w.groupStart[:0]
	if n == 0 {
		w.groupStart = append(w.groupStart, 0)
		return
	}
	w.groupStart = append(w.groupStart, 0)
	for i := 1; i < n; i++ {
		if w.groupKey(i-1) != w.groupKey(i) {
			w.groupStart = append(w.groupStart, i)
		}
	}
	w.groupStart = append(w.groupStart, n)
}

func (w *wipe) groupKey(orderPos int) int {
	g := w.target.Glyphs[w.order[orderPos]]
	switch w.dir {
	case LeftToRight, RightToLeft:
		return g.X
	case TopToBottom, BottomToTop:
		return g.Y
	default:
		return g.X + g.Y
	}
}

// Reset rewinds the reveal, keeping the target and options.
func (w *wipe) Reset() {
	w.easerStep = 0
	w.easerGroups = 0
	w.tick = 0
	w.elapsed = 0
	w.drawnInitial = false
	w.done = len(w.glyphs) == 0
	w.active = w.active[:0]
	clear(w.inActive)

	for i := range w.glyphs {
		wg := &w.glyphs[i]
		wg.visible = false
		wg.active = false
		wg.sceneFrame = 0
		wg.sceneTicks = 0
		wg.drawFrame = 0
	}
}

// Step advances the reveal by dt and draws the current frame.
func (w *wipe) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(w.glyphs) == 0 {
		if w.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		w.drawnInitial = true
		w.done = true
		return true, true
	}

	if w.done && w.drawnInitial {
		return false, true
	}

	if dt > 0 {
		w.elapsed += dt
	}

	targetTick := tteScaleTargetTick(w.elapsed, w.duration, w.totalTick)

	if !w.drawnInitial {
		w.advanceTick()
		w.drawnInitial = true
		for w.tick <= targetTick && !w.done {
			w.advanceTick()
		}
		w.render(dst)
		return true, w.done
	}

	if targetTick < w.tick {
		return false, false
	}

	for w.tick <= targetTick && !w.done {
		w.advanceTick()
	}
	w.render(dst)
	return true, w.done
}

// advanceTick steps the TTE sequence easer, activates or removes whole groups,
// then ticks the 13-frame scene of every currently active glyph.
func (w *wipe) advanceTick() {
	w.tick++

	prev := w.easerGroups
	length := prev
	if w.easerStep < wipeEaseSteps {
		w.easerStep++
		progress := float64(w.easerStep) / float64(wipeEaseSteps)
		eased := clamp01(w.easeFn(progress))
		groups := len(w.groupStart) - 1
		length = int(eased * float64(groups))
		// Endpoint rounding can otherwise leave the final group unselected.
		if w.easerStep == wipeEaseSteps && math.Abs(eased-1) <= 1e-12 {
			length = groups
		}
	}

	switch {
	case length > prev:
		start := w.groupStart[prev]
		end := w.groupStart[length]
		for _, idx := range w.order[start:end] {
			wg := &w.glyphs[idx]
			wg.visible = true
			wg.active = true
			wg.sceneFrame = 0
			wg.sceneTicks = 0
			wg.drawFrame = 0
			if !w.inActive[idx] {
				w.inActive[idx] = true
				w.active = append(w.active, idx)
			}
		}
	case length < prev:
		start := w.groupStart[length]
		end := w.groupStart[prev]
		for _, idx := range w.order[start:end] {
			wg := &w.glyphs[idx]
			wg.active = false
			wg.visible = false
			wg.sceneFrame = 0
			wg.sceneTicks = 0
		}
	}
	w.easerGroups = length

	kept := 0
	for _, idx := range w.active {
		wg := &w.glyphs[idx]
		if !wg.active {
			w.inActive[idx] = false
			continue
		}
		// TTE returns the current frame's visual, then advances playback.
		wg.drawFrame = min(wg.sceneFrame, wipeSceneFrames-1)
		wg.sceneTicks++
		if wg.sceneTicks >= wipeFrameFrames {
			wg.sceneTicks = 0
			wg.sceneFrame++
			if wg.sceneFrame >= wipeSceneFrames {
				wg.active = false
				w.inActive[idx] = false
				continue
			}
		}
		w.active[kept] = idx
		kept++
	}
	w.active = w.active[:kept]

	if w.easerStep >= wipeEaseSteps && len(w.active) == 0 {
		w.done = true
	}
}

func (w *wipe) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range w.glyphs {
		wg := &w.glyphs[i]
		if !wg.visible {
			continue
		}
		var st tarang.Style
		if !w.unstyled {
			st.FG = wg.colors[min(wg.drawFrame, wipeSceneFrames-1)]
		}
		g := w.target.Glyphs[i]
		dst.SetGlyph(g.X, g.Y, g, st)
	}
}

func resizeWipeGlyphs(s []wipeGlyph, n int) []wipeGlyph {
	if cap(s) < n {
		return make([]wipeGlyph, n)
	}
	return s[:n]
}

func resizeBools(s []bool, n int) []bool {
	if cap(s) < n {
		return make([]bool, n)
	}
	s = s[:n]
	clear(s)
	return s
}
