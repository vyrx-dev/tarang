package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// ExpandOption configures an [Expand] effect.
type ExpandOption func(*expandConfig)

type expandConfig struct {
	duration       time.Duration
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool
}

// WithExpandDuration scales the full expansion to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithExpandDuration(d time.Duration) ExpandOption {
	return func(c *expandConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithExpandEase sets the easing curve applied to each glyph's travel.
//
// A nil function is ignored, keeping the terminaltexteffects in-out-quart
// default.
func WithExpandEase(fn ease.Func) ExpandOption {
	return func(c *expandConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithExpandGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithExpandGradient(g tarang.Gradient) ExpandOption {
	return func(c *expandConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE ExpandConfig defaults.
const (
	expandSpeed      = 0.35
	expandGradSteps  = 12
	expandSceneSteps = 10
	expandSceneLen   = expandSceneSteps + 1 // 11 gradient frames per glyph
)

var expandDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

// expandInOutQuart mirrors terminaltexteffects' in_out_quart easing.
func expandInOutQuart(t float64) float64 {
	if t < 0.5 {
		return 8 * t * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u*u/2
}

type expandGlyph struct {
	homeX, homeY int
	startX       int
	startY       int
	distance     float64
	maxSteps     int
	colors       [expandSceneLen]tarang.Color

	// Mutable simulation state (rewound in Reset).
	layer      uint8
	cellX      int
	cellY      int
	motionOn   bool
	pathStep   int
	lastFactor float64
	drawFrame  int
	active     bool
}

// Expand grows glyphs outward from the canvas center into their target cells.
//
// Glyphs travel from the canvas center with terminaltexteffects' row-scaled
// distances and in-out-quart ease, while a distance-synced scene fades the
// leading gradient color into each glyph's vertical final gradient.
func Expand(opts ...ExpandOption) tarang.Effect {
	cfg := expandConfig{
		easeFn: expandInOutQuart,
		gradient: tarang.NewGradient(
			expandDefaultStops[0],
			expandDefaultStops[1],
			expandDefaultStops[2],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &expand{
		duration:       cfg.duration,
		easeFn:         cfg.easeFn,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type expand struct {
	duration       time.Duration
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool

	target    tarang.Target
	width     int
	height    int
	cx, cy    int
	unstyled  bool
	totalTick int

	glyphs   []expandGlyph
	spectrum []tarang.Color

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes the canvas center, the vertical final gradient, each glyph's
// path length, and the 11-frame travel gradient.
func (e *expand) Init(target tarang.Target, _ uint64) {
	e.target = target
	e.width, e.height = target.Width, target.Height
	n := len(target.Glyphs)
	if n == 0 || e.width <= 0 || e.height <= 0 {
		e.glyphs = e.glyphs[:0]
		e.spectrum = e.spectrum[:0]
		e.totalTick = 0
		e.Reset()
		return
	}

	e.cx = (e.width - 1) / 2
	e.cy = e.height - 1 - (e.height-1)/2

	e.unstyled = e.customGradient && len(e.gradient.Stops) == 0

	var stops []tarang.Color
	if e.customGradient {
		stops = e.gradient.Stops
	} else {
		stops = expandDefaultStops[:]
	}
	steps := [1]int{expandGradSteps}
	e.spectrum = tteBuildSpectrum(e.spectrum, stops, steps[:])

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

	if cap(e.glyphs) < n {
		e.glyphs = make([]expandGlyph, n)
	} else {
		e.glyphs = e.glyphs[:n]
	}

	var pair [2]tarang.Color
	var ramp [expandSceneLen]tarang.Color
	for i, g := range target.Glyphs {
		eg := &e.glyphs[i]
		*eg = expandGlyph{
			homeX:  g.X,
			homeY:  g.Y,
			startX: e.cx,
			startY: e.cy,
		}
		dx := float64(g.X - e.cx)
		dy := float64(g.Y - e.cy)
		eg.distance = math.Hypot(dx, dy*2.0)
		eg.maxSteps = int(math.RoundToEven(eg.distance / expandSpeed))

		if e.unstyled || len(e.spectrum) == 0 {
			continue
		}
		frac := 0.0
		if maxY > minY {
			// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
			frac = float64(maxY-g.Y) / float64(maxY-minY)
		}
		finalColor := tteSpectrumAt(e.spectrum, frac)
		pair[0] = e.spectrum[0]
		pair[1] = finalColor
		transition := [1]int{expandSceneSteps}
		copy(eg.colors[:], tteBuildSpectrum(ramp[:0], pair[:], transition[:]))
	}

	e.totalTick = 0
	if e.duration > 0 {
		e.Reset()
		const maxDryTicks = 20000
		for !e.done && e.tick < maxDryTicks {
			e.advanceTick()
		}
		e.totalTick = e.tick
	}
	e.Reset()
}

// Reset rewinds the expansion, keeping the target and options.
func (e *expand) Reset() {
	e.tick = 0
	e.elapsed = 0
	e.drawnInitial = false
	e.done = len(e.glyphs) == 0

	for i := range e.glyphs {
		g := &e.glyphs[i]
		g.layer = 1
		g.cellX = g.startX
		g.cellY = g.startY
		g.motionOn = true
		g.pathStep = 0
		g.lastFactor = 0
		g.drawFrame = 0
		g.active = true
	}
}

// Step advances the expansion by dt and draws the current frame.
func (e *expand) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(e.glyphs) == 0 {
		if e.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		e.drawnInitial = true
		e.done = true
		return true, true
	}

	if e.done && e.drawnInitial {
		return false, true
	}

	if dt > 0 {
		e.elapsed += dt
	}

	targetTick := e.targetTick()

	if !e.drawnInitial {
		if e.duration > 0 && e.totalTick <= 1 && e.elapsed < e.duration {
			// A one-tick animation still has to wait for the requested duration.
			e.drawnInitial = true
			e.render(dst)
			return true, false
		}
		e.advanceTick()
		e.drawnInitial = true
		for e.tick < targetTick && !e.done {
			e.advanceTick()
		}
		e.render(dst)
		return true, e.finished()
	}

	if e.duration > 0 && e.totalTick <= 1 && e.elapsed < e.duration {
		return false, false
	}

	if targetTick <= e.tick {
		return false, false
	}

	for e.tick < targetTick && !e.done {
		e.advanceTick()
	}
	e.render(dst)
	return true, e.finished()
}

// finished reports whether the effect is complete. At native speed the host
// presents the finished frame for one more step, matching the interval a 60 FPS
// host shows terminaltexteffects' final frame before iteration stops. An
// explicit duration reports completion on the tick that reaches it.
func (e *expand) finished() bool {
	return e.done && e.duration > 0
}

// targetTick returns the 1-based simulation tick the current elapsed time maps
// to. Native playback rounds to the nearest 60 FPS tick and counts the frame at
// t=0; an explicit duration maps elapsed time across the measured final tick.
func (e *expand) targetTick() int {
	if e.duration > 0 {
		return tteScaleTargetTick(e.elapsed, e.duration, e.totalTick) + 1
	}
	return tteScaleTargetTick(e.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick moves and animates every active glyph once for terminaltexteffects'
// motion-then-animation tick order.
func (e *expand) advanceTick() {
	e.tick++

	anyActive := false
	for i := range e.glyphs {
		g := &e.glyphs[i]
		if !g.active {
			continue
		}
		e.stepGlyph(g)
		if g.active {
			anyActive = true
		}
	}
	if !anyActive {
		e.done = true
	}
}

func (e *expand) stepGlyph(g *expandGlyph) {
	if g.motionOn {
		if g.maxSteps <= 0 || g.pathStep >= g.maxSteps {
			g.cellX, g.cellY = g.homeX, g.homeY
			g.motionOn = false
			g.layer = 0
		} else {
			g.pathStep++
			g.lastFactor = e.easeFn(float64(g.pathStep) / float64(g.maxSteps))
			// TTE divides the eased distance by the segment length, then blends
			// (1-t)*start + t*end, so its float rounding matches here too.
			t := g.lastFactor
			if g.distance > 0 {
				t = (g.lastFactor * g.distance) / g.distance
			}
			u := 1 - t
			// Round in terminaltexteffects cell space (1-based columns, 1-based
			// bottom-up rows) so ties-to-even lands on the same cell.
			h := float64(e.height)
			startCol := float64(e.cx) + 1
			homeCol := float64(g.homeX) + 1
			startRow := h - float64(e.cy)
			homeRow := h - float64(g.homeY)
			col := math.RoundToEven(u*startCol + t*homeCol)
			row := math.RoundToEven(u*startRow + t*homeRow)
			g.cellX = int(col) - 1
			g.cellY = e.height - int(row)
			if g.pathStep >= g.maxSteps {
				g.motionOn = false
				g.layer = 0
			}
		}
	}

	if !g.motionOn {
		// TTE finishes a distance-synced scene on the tick its path completes.
		g.drawFrame = expandSceneLen - 1
		g.active = false
		return
	}

	progress := clamp01(g.lastFactor)
	g.drawFrame = int(math.RoundToEven(float64(expandSceneLen-1) * progress))
}

func (e *expand) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	// TTE paints lower layers first, then ascending character ID within a layer.
	for layer := uint8(0); layer <= 1; layer++ {
		for i := range e.glyphs {
			g := &e.glyphs[i]
			if g.layer != layer {
				continue
			}
			var st tarang.Style
			if !e.unstyled {
				st.FG = g.colors[g.drawFrame]
			}
			dst.SetGlyph(g.cellX, g.cellY, e.target.Glyphs[i], st)
		}
	}
}
