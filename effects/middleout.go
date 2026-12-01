package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// MiddleOutOption configures a [MiddleOut] effect.
type MiddleOutOption func(*middleOutConfig)

type middleOutConfig struct {
	duration       time.Duration
	vertical       bool
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool
}

// WithMiddleOutDuration scales the two-phase expansion to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithMiddleOutDuration(d time.Duration) MiddleOutOption {
	return func(c *middleOutConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithMiddleOutEase sets the easing curve applied within each phase.
//
// A nil function is ignored, keeping the terminaltexteffects in-out-sine
// default.
func WithMiddleOutEase(fn ease.Func) MiddleOutOption {
	return func(c *middleOutConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithMiddleOutGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithMiddleOutGradient(g tarang.Gradient) MiddleOutOption {
	return func(c *middleOutConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithMiddleOutVertical selects the center line glyphs expand onto.
//
// The default false grows onto the center row first, then expands vertically.
// True grows onto the center column first, then expands horizontally. Both
// match terminaltexteffects' vertical and horizontal expand directions.
func WithMiddleOutVertical(v bool) MiddleOutOption {
	return func(c *middleOutConfig) {
		c.vertical = v
	}
}

// TTE MiddleOutConfig defaults.
const (
	middleOutSpeed       = 0.6
	middleOutGradSteps   = 12
	middleOutSceneSteps  = 10
	middleOutSceneLen    = middleOutSceneSteps + 1 // 11 gradient frames per glyph
	middleOutSceneTicks  = 6
	middleOutCenterPhase = 0
	middleOutFullPhase   = 1
)

var (
	middleOutStartColor = tarang.MustHex("#FFFFFF")
	middleOutDefault    = [3]tarang.Color{
		tarang.MustHex("#8A008A"),
		tarang.MustHex("#00D1FF"),
		tarang.MustHex("#FFFFFF"),
	}
)

type middleOutGlyph struct {
	homeX, homeY int
	lineX, lineY int
	centerDist   float64
	fullDist     float64
	centerSteps  int
	fullSteps    int
	colors       [middleOutSceneLen]tarang.Color

	// Mutable simulation state (rewound in Reset).
	centerOn     bool
	centerStep   int
	fullOn       bool
	fullMotionOn bool
	fullStep     int
	cellX        int
	cellY        int
	sceneLive    bool
	sceneFrame   int
	sceneTicks   int
	drawFrame    int
}

// MiddleOut expands glyphs from the canvas center in two phases.
//
// Every glyph first reaches the center row or column, then spreads to its
// target cell while a 6-tick-per-frame scene fades the starting white into the
// vertical final gradient.
func MiddleOut(opts ...MiddleOutOption) tarang.Effect {
	cfg := middleOutConfig{
		easeFn: ease.InOutSine,
		gradient: tarang.NewGradient(
			middleOutDefault[0],
			middleOutDefault[1],
			middleOutDefault[2],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &middleOut{
		duration:       cfg.duration,
		vertical:       cfg.vertical,
		easeFn:         cfg.easeFn,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type middleOut struct {
	duration       time.Duration
	vertical       bool
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool

	target    tarang.Target
	width     int
	height    int
	cx, cy    int
	unstyled  bool
	totalTick int

	glyphs   []middleOutGlyph
	spectrum []tarang.Color

	// Simulation state (rewound in Reset).
	phase        uint8
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes the center line, both path lengths, and each glyph's
// 11-frame settle gradient.
func (m *middleOut) Init(target tarang.Target, _ uint64) {
	m.target = target
	m.width, m.height = target.Width, target.Height
	n := len(target.Glyphs)
	if n == 0 || m.width <= 0 || m.height <= 0 {
		m.glyphs = m.glyphs[:0]
		m.spectrum = m.spectrum[:0]
		m.totalTick = 0
		m.Reset()
		return
	}

	m.cx = (m.width - 1) / 2
	m.cy = m.height - 1 - (m.height-1)/2
	m.unstyled = m.customGradient && len(m.gradient.Stops) == 0

	var stops []tarang.Color
	if m.customGradient {
		stops = m.gradient.Stops
	} else {
		stops = middleOutDefault[:]
	}
	steps := [1]int{middleOutGradSteps}
	m.spectrum = tteBuildSpectrum(m.spectrum, stops, steps[:])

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

	if cap(m.glyphs) < n {
		m.glyphs = make([]middleOutGlyph, n)
	} else {
		m.glyphs = m.glyphs[:n]
	}

	var pair [2]tarang.Color
	var ramp [middleOutSceneLen]tarang.Color
	for i, g := range target.Glyphs {
		mg := &m.glyphs[i]
		lineX, lineY := g.X, m.cy
		if m.vertical {
			lineX, lineY = m.cx, g.Y
		}
		*mg = middleOutGlyph{
			homeX: g.X,
			homeY: g.Y,
			lineX: lineX,
			lineY: lineY,
		}
		mg.centerDist = math.Hypot(float64(lineX-m.cx), float64(lineY-m.cy)*2.0)
		mg.centerSteps = int(math.RoundToEven(mg.centerDist / middleOutSpeed))
		mg.fullDist = math.Hypot(float64(g.X-lineX), float64(g.Y-lineY)*2.0)
		mg.fullSteps = int(math.RoundToEven(mg.fullDist / middleOutSpeed))

		if m.unstyled || len(m.spectrum) == 0 {
			continue
		}
		frac := 0.0
		if maxY > minY {
			// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
			frac = float64(maxY-g.Y) / float64(maxY-minY)
		}
		pair[0] = middleOutStartColor
		pair[1] = tteSpectrumAt(m.spectrum, frac)
		transition := [1]int{middleOutSceneSteps}
		copy(mg.colors[:], tteBuildSpectrum(ramp[:0], pair[:], transition[:]))
	}

	m.totalTick = 0
	if m.duration > 0 {
		m.Reset()
		const maxDryTicks = 20000
		for !m.done && m.tick < maxDryTicks {
			m.advanceTick()
		}
		m.totalTick = m.tick
	}
	m.Reset()
}

// Reset rewinds both phases, keeping the target and options.
func (m *middleOut) Reset() {
	m.phase = middleOutCenterPhase
	m.tick = 0
	m.elapsed = 0
	m.drawnInitial = false
	m.done = len(m.glyphs) == 0

	for i := range m.glyphs {
		g := &m.glyphs[i]
		g.centerOn = true
		g.centerStep = 0
		g.fullOn = false
		g.fullMotionOn = false
		g.fullStep = 0
		g.cellX = m.cx
		g.cellY = m.cy
		g.sceneLive = false
		g.sceneFrame = 0
		g.sceneTicks = 0
		g.drawFrame = 0
	}
}

// Step advances the expansion by dt and draws the current frame.
func (m *middleOut) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(m.glyphs) == 0 {
		if m.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		m.drawnInitial = true
		m.done = true
		return true, true
	}

	if m.done && m.drawnInitial {
		return false, true
	}

	if dt > 0 {
		m.elapsed += dt
	}

	targetTick := m.targetTick()

	if !m.drawnInitial {
		if m.duration > 0 && m.totalTick <= 1 && m.elapsed < m.duration {
			m.drawnInitial = true
			m.render(dst)
			return true, false
		}
		m.advanceTick()
		m.drawnInitial = true
		for m.tick < targetTick && !m.done {
			m.advanceTick()
		}
		m.render(dst)
		return true, m.finished()
	}

	if m.duration > 0 && m.totalTick <= 1 && m.elapsed < m.duration {
		return false, false
	}

	if targetTick <= m.tick {
		return false, false
	}

	for m.tick < targetTick && !m.done {
		m.advanceTick()
	}
	m.render(dst)
	return true, m.finished()
}

// finished reports whether the effect is complete. At native speed the host
// presents the finished frame for one more step, matching the interval a 60 FPS
// host shows terminaltexteffects' final frame before iteration stops. An
// explicit duration reports completion on the tick that reaches it.
func (m *middleOut) finished() bool {
	return m.done && m.duration > 0
}

// targetTick returns the 1-based simulation tick the current elapsed time maps
// to. Native playback rounds to the nearest 60 FPS tick and counts the frame at
// t=0; an explicit duration maps elapsed time across the measured final tick.
func (m *middleOut) targetTick() int {
	if m.duration > 0 {
		return tteScaleTargetTick(m.elapsed, m.duration, m.totalTick) + 1
	}
	return tteScaleTargetTick(m.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick runs terminaltexteffects' per-tick update: the center phase hands
// over to the full phase on the first tick with no active center paths, then
// every glyph moves before its scene advances.
func (m *middleOut) advanceTick() {
	m.tick++

	if m.phase == middleOutCenterPhase && !m.anyCenterActive() {
		m.phase = middleOutFullPhase
		for i := range m.glyphs {
			g := &m.glyphs[i]
			g.fullOn = true
			g.fullMotionOn = true
			g.sceneLive = true
			g.sceneFrame = 0
			g.sceneTicks = 0
			g.drawFrame = 0
		}
	}

	if m.phase == middleOutCenterPhase {
		for i := range m.glyphs {
			g := &m.glyphs[i]
			if g.centerOn {
				m.stepCenterPath(g)
			}
		}
		return
	}

	anyActive := false
	for i := range m.glyphs {
		g := &m.glyphs[i]
		if !g.fullOn {
			continue
		}
		m.stepFullPath(g)
		m.stepScene(g)
		if !g.fullMotionOn && !g.sceneLive {
			g.fullOn = false
		}
		if g.fullOn {
			anyActive = true
		}
	}
	if !anyActive {
		m.done = true
	}
}

func (m *middleOut) anyCenterActive() bool {
	for i := range m.glyphs {
		if m.glyphs[i].centerOn {
			return true
		}
	}
	return false
}

func (m *middleOut) stepCenterPath(g *middleOutGlyph) {
	if g.centerSteps <= 0 || g.centerStep >= g.centerSteps {
		g.cellX, g.cellY = g.lineX, g.lineY
		g.centerOn = false
		return
	}
	g.centerStep++
	factor := m.easeFn(float64(g.centerStep) / float64(g.centerSteps))
	g.cellX, g.cellY = m.roundCell(m.cx, m.cy, g.lineX, g.lineY, factor, g.centerDist)
	if g.centerStep >= g.centerSteps {
		g.centerOn = false
	}
}

func (m *middleOut) stepFullPath(g *middleOutGlyph) {
	if !g.fullMotionOn {
		return
	}
	if g.fullSteps <= 0 || g.fullStep >= g.fullSteps {
		g.cellX, g.cellY = g.homeX, g.homeY
		g.fullMotionOn = false
		return
	}
	g.fullStep++
	factor := m.easeFn(float64(g.fullStep) / float64(g.fullSteps))
	g.cellX, g.cellY = m.roundCell(g.lineX, g.lineY, g.homeX, g.homeY, factor, g.fullDist)
	if g.fullStep >= g.fullSteps {
		g.fullMotionOn = false
	}
}

// roundCell blends two cells the way terminaltexteffects does: the eased
// distance is divided by the segment length, then (1-t)*start + t*end is
// rounded ties-to-even in its 1-based, bottom-up cell space.
func (m *middleOut) roundCell(fromX, fromY, toX, toY int, factor, distance float64) (int, int) {
	t := factor
	if distance > 0 {
		t = (factor * distance) / distance
	}
	u := 1 - t
	h := float64(m.height)
	startCol := float64(fromX) + 1
	endCol := float64(toX) + 1
	startRow := h - float64(fromY)
	endRow := h - float64(toY)
	col := math.RoundToEven(u*startCol + t*endCol)
	row := math.RoundToEven(u*startRow + t*endRow)
	return int(col) - 1, m.height - int(row)
}

func (m *middleOut) stepScene(g *middleOutGlyph) {
	if !g.sceneLive {
		return
	}
	g.drawFrame = min(g.sceneFrame, middleOutSceneLen-1)
	g.sceneTicks++
	if g.sceneTicks >= middleOutSceneTicks {
		g.sceneTicks = 0
		g.sceneFrame++
		if g.sceneFrame >= middleOutSceneLen {
			g.sceneLive = false
		}
	}
}

func (m *middleOut) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	centerPhase := m.phase == middleOutCenterPhase
	for i := range m.glyphs {
		g := &m.glyphs[i]
		var st tarang.Style
		switch {
		case m.unstyled:
		case centerPhase:
			st.FG = middleOutStartColor
		default:
			st.FG = g.colors[g.drawFrame]
		}
		dst.SetGlyph(g.cellX, g.cellY, m.target.Glyphs[i], st)
	}
}
