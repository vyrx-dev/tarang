package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SpotlightsOption configures a [Spotlights] effect.
type SpotlightsOption func(*spotlightsConfig)

type spotlightsConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	count          int
}

// WithSpotlightsDuration scales the full search and expansion to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithSpotlightsDuration(d time.Duration) SpotlightsOption {
	return func(c *spotlightsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSpotlightsGradient sets the color ramp the lights reveal.
//
// An empty gradient leaves the lit text unstyled.
func WithSpotlightsGradient(g tarang.Gradient) SpotlightsOption {
	return func(c *spotlightsConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithSpotlightsCount sets how many spotlights roam the canvas.
//
// Values below 1 clamp to 1.
func WithSpotlightsCount(n int) SpotlightsOption {
	return func(c *spotlightsConfig) {
		c.count = max(1, n)
	}
}

// TTE SpotlightsConfig defaults.
const (
	spotBeamWidthRatio  = 2.0
	spotBeamFalloff     = 0.3
	spotSearchDuration  = 550
	spotSearchSpeedMin  = 0.35
	spotSearchSpeedMax  = 0.75
	spotGradientSteps   = 12
	spotPathCount       = 11 // ten roaming targets plus the initial target
	spotCenterPath      = spotPathCount
	spotPathTotal       = spotPathCount + 1
	spotDarkBrightness  = 0.2
	spotCenterSpeed     = 0.5
	spotMinFalloffLevel = 0.2
)

var spotDefaultStops = [3]tarang.Color{
	tarang.MustHex("#ab48ff"),
	tarang.MustHex("#e7b2b2"),
	tarang.MustHex("#fffebd"),
}

// Spotlights roams soft circular lights over dimmed text, then converges on
// the center and expands until the whole canvas is lit.
//
// Each light follows terminaltexteffects' seeded bezier search paths, replayed
// from CPython's Mersenne Twister stream so a seeded Tarang run matches TTE
// tick for tick.
func Spotlights(opts ...SpotlightsOption) tarang.Effect {
	cfg := spotlightsConfig{
		gradient: tarang.NewGradient(
			spotDefaultStops[0],
			spotDefaultStops[1],
			spotDefaultStops[2],
		),
		count: 3,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &spotlights{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		count:          cfg.count,
	}
}

// spotPt is a point in terminaltexteffects coordinate space: 1-based columns
// and rows counted upward.
type spotPt struct {
	x, y float64
}

// spotPath is one single-waypoint bezier path of a spotlight.
type spotPath struct {
	speed    float64
	easeSine bool

	first     spotPt
	firstCtrl spotPt
	firstHas  bool

	// Dynamic state (rewound by activation).
	start       spotPt
	total       float64
	maxSteps    int
	currentStep int
}

// spotBody is one spotlight's roaming and convergence state.
type spotBody struct {
	start  spotPt
	pos    spotPt
	cellX  int
	cellY  int
	paths  []spotPath
	active int
}

type spotlights struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	count          int

	target   tarang.Target
	width    int
	height   int
	unstyled bool
	spectrum []tarang.Color

	bright     []tarang.Color
	dark       []tarang.Color
	frameColor []tarang.Color
	cellCol    []int
	cellRow    []int
	cellWidth  []int

	bodies []spotBody

	initialRange int
	expandLimit  float64
	totalTick    int

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	rangeNow     int
	searchLeft   int
	searching    bool
	expanding    bool
	complete     bool
	drawnInitial bool
	done         bool
}

// Init seeds the roaming paths, precomputes the final gradient, and dry-runs
// the simulation to measure the animation length.
func (s *spotlights) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.spectrum = s.spectrum[:0]
	s.bright = s.bright[:0]
	s.dark = s.dark[:0]
	s.frameColor = s.frameColor[:0]
	s.cellCol = s.cellCol[:0]
	s.cellRow = s.cellRow[:0]
	s.cellWidth = s.cellWidth[:0]
	s.bodies = s.bodies[:0]
	s.totalTick = 0

	n := len(target.Glyphs)
	s.width, s.height = target.Width, target.Height
	if n == 0 || s.width <= 0 || s.height <= 0 {
		s.Reset()
		return
	}

	s.unstyled = s.customGradient && len(s.gradient.Stops) == 0

	var stops []tarang.Color
	if s.customGradient {
		stops = s.gradient.Stops
	} else {
		stops = spotDefaultStops[:]
	}
	steps := []int{spotGradientSteps}
	s.spectrum = tteBuildSpectrum(s.spectrum, stops, steps)

	minX := target.Glyphs[0].X
	maxX := target.Glyphs[0].X + int(target.Glyphs[0].Width) - 1
	minY := target.Glyphs[0].Y
	maxY := target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if right := g.X + int(g.Width) - 1; right > maxX {
			maxX = right
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	if cap(s.bright) < n {
		s.bright = make([]tarang.Color, n)
		s.dark = make([]tarang.Color, n)
		s.frameColor = make([]tarang.Color, n)
	} else {
		s.bright = s.bright[:n]
		s.dark = s.dark[:n]
		s.frameColor = s.frameColor[:n]
	}
	if cap(s.cellCol) < n {
		s.cellCol = make([]int, n)
		s.cellRow = make([]int, n)
		s.cellWidth = make([]int, n)
	} else {
		s.cellCol = s.cellCol[:n]
		s.cellRow = s.cellRow[:n]
		s.cellWidth = s.cellWidth[:n]
	}
	for i, g := range target.Glyphs {
		s.cellCol[i] = g.X + 1
		s.cellRow[i] = s.height - g.Y
		s.cellWidth[i] = max(int(g.Width), 1)
		frac := 0.0
		if maxY > minY {
			frac = float64(maxY-g.Y) / float64(maxY-minY)
		}
		if s.unstyled {
			s.bright[i] = tarang.Color{}
			s.dark[i] = tarang.Color{}
			continue
		}
		s.bright[i] = tteSpectrumAt(s.spectrum, frac)
		s.dark[i] = tteAdjustBrightness(s.bright[i], spotDarkBrightness)
	}

	// terminaltexteffects' canvas geometry.
	right := s.width
	top := s.height
	smallest := min(right, top)
	s.initialRange = max(int(math.Floor(float64(smallest)/spotBeamWidthRatio)), 1)
	s.expandLimit = math.Floor(float64(max(right, top)) / 1.5)

	s.buildBodies(seed, right, top)

	// Dry-run the simulation once so explicit durations can scale cleanly.
	s.Reset()
	frames := 0
	for !s.complete && frames < 20000 {
		s.advanceState()
		frames++
	}
	s.totalTick = frames
	s.Reset()
}

// buildBodies replays CPython's random stream to build every spotlight path.
func (s *spotlights) buildBodies(seed uint64, right, top int) {
	n := max(1, s.count)
	if cap(s.bodies) < n {
		s.bodies = make([]spotBody, n)
	} else {
		s.bodies = s.bodies[:n]
	}
	rng := newTTEPythonRand(seed)
	minDistance := right / 4
	for k := range n {
		b := &s.bodies[k]
		initCol, initRow := spotRandomOutside(&rng, right, top)
		b.start = spotPt{x: float64(initCol), y: float64(initRow)}
		b.pos = b.start
		b.cellX, b.cellY = initCol, initRow

		var targets [spotPathCount]spotPt
		lastCol, lastRow := spotRandomInside(&rng, right, top)
		targets[0] = spotPt{x: float64(lastCol), y: float64(lastRow)}
		for t := 1; t < spotPathCount; t++ {
			for {
				col, row := spotRandomInside(&rng, right, top)
				dc := float64(col - lastCol)
				dr := float64(row - lastRow)
				if math.Hypot(dc, dr*2) >= float64(minDistance) {
					lastCol, lastRow = col, row
					break
				}
			}
			targets[t] = spotPt{x: float64(lastCol), y: float64(lastRow)}
		}

		if cap(b.paths) < spotPathTotal {
			b.paths = make([]spotPath, spotPathTotal)
		} else {
			b.paths = b.paths[:spotPathTotal]
		}
		for p := range spotPathTotal {
			path := &b.paths[p]
			*path = spotPath{}
			if p == spotCenterPath {
				path.speed = spotCenterSpeed
				path.easeSine = true
				path.first = spotPt{
					x: float64(1 + (right-1)/2),
					y: float64(1 + (top-1)/2),
				}
				path.firstHas = false
				continue
			}
			path.speed = spotSearchSpeedMin + (spotSearchSpeedMax-spotSearchSpeedMin)*rng.float64()
			path.easeSine = false
			path.first = targets[p]
			ctrlCol, ctrlRow := spotRandomOutside(&rng, right, top)
			path.firstCtrl = spotPt{x: float64(ctrlCol), y: float64(ctrlRow)}
			path.firstHas = true
		}
	}
}

// spotRandomInside returns a uniform coordinate within the canvas.
func spotRandomInside(rng *ttePythonRand, right, top int) (int, int) {
	col := 1 + rng.below(right)
	row := 1 + rng.below(top)
	return col, row
}

// float64 returns CPython's random.random() 53-bit uniform value.
func (r *ttePythonRand) float64() float64 {
	a := r.uint32() >> 5
	b := r.uint32() >> 6
	return (float64(a)*67108864.0 + float64(b)) / 9007199254740992.0
}

// spotRandomOutside returns a coordinate exactly one cell beyond a random edge.
func spotRandomOutside(rng *ttePythonRand, right, top int) (int, int) {
	aboveCol := 1 + rng.below(right)
	belowCol := 1 + rng.below(right)
	leftRow := 1 + rng.below(top)
	rightRow := 1 + rng.below(top)
	choice := rng.below(4)
	switch choice {
	case 0:
		return aboveCol, top + 1
	case 1:
		return belowCol, 0
	case 2:
		return 0, leftRow
	default:
		return right + 1, rightRow
	}
}

// activate starts a path from the given exact position.
func (p *spotPath) activate(from spotPt) {
	p.start = from
	p.total = spotSegmentDist(from, p.firstCtrl, p.first, p.firstHas)
	p.maxSteps = int(math.RoundToEven(p.total / p.speed))
	p.currentStep = 0
}

// step advances the path once and reports the new exact position.
func (p *spotPath) step() spotPt {
	if p.maxSteps == 0 || p.currentStep >= p.maxSteps || p.total == 0 {
		return p.first
	}
	p.currentStep++
	factor := float64(p.currentStep) / float64(p.maxSteps)
	if p.easeSine {
		factor = -(math.Cos(math.Pi*factor) - 1) / 2
	} else {
		factor = spotInOutQuad(factor)
	}
	dist := factor * p.total
	t := dist / p.total
	return spotSegmentPoint(p.start, p.firstCtrl, p.first, p.firstHas, t)
}

// spotInOutQuad mirrors terminaltexteffects' in_out_quad easing.
func spotInOutQuad(t float64) float64 {
	if t < 0.5 {
		square := t * t
		return 2 * square
	}
	d := -2*t + 2
	return 1 - float64(d*d)/2
}

// spotSegmentDist measures a segment with terminal row scaling.
func spotSegmentDist(a, ctrl, b spotPt, curve bool) float64 {
	if !curve {
		return math.Hypot(b.x-a.x, (b.y-a.y)*2)
	}
	return spotCurveLength(a, ctrl, b)
}

// spotSegmentPoint evaluates a linear or quadratic segment at t.
func spotSegmentPoint(a, ctrl, b spotPt, curve bool, t float64) spotPt {
	if !curve {
		u := 1 - t
		return spotPt{
			x: float64(u*a.x) + float64(t*b.x),
			y: float64(u*a.y) + float64(t*b.y),
		}
	}
	u := 1 - t
	aa := float64(u * u)
	q := float64(2*u) * t
	rr := float64(t * t)
	return spotPt{
		x: float64(aa*a.x) + float64(q*ctrl.x) + float64(rr*b.x),
		y: float64(aa*a.y) + float64(q*ctrl.y) + float64(rr*b.y),
	}
}

// spotCurveLength approximates a quadratic bezier's row-scaled length with
// terminaltexteffects' adaptive subdivision.
func spotCurveLength(a, ctrl, b spotPt) float64 {
	pa := spotPt{x: a.x, y: a.y * 2}
	pc := spotPt{x: ctrl.x, y: ctrl.y * 2}
	pb := spotPt{x: b.x, y: b.y * 2}
	return spotApproxLength(pa, pc, pb, 0)
}

func spotApproxLength(a, ctrl, b spotPt, depth int) float64 {
	chord := spotDist(a, b)
	polygon := spotDist(a, ctrl) + spotDist(ctrl, b)
	if depth >= 12 || polygon-chord <= 1e-4 {
		return (polygon + chord) / 2
	}
	ab := spotMid(a, ctrl)
	bc := spotMid(ctrl, b)
	ac := spotMid(ab, bc)
	return spotApproxLength(a, ab, ac, depth+1) + spotApproxLength(ac, bc, b, depth+1)
}

func spotMid(a, b spotPt) spotPt {
	return spotPt{x: (a.x + b.x) / 2, y: (a.y + b.y) / 2}
}

func spotDist(a, b spotPt) float64 {
	return math.Hypot(b.x-a.x, b.y-a.y)
}

// Reset rewinds both the roaming and expansion phases.
func (s *spotlights) Reset() {
	s.tick = 0
	s.elapsed = 0
	s.rangeNow = s.initialRange
	s.searchLeft = spotSearchDuration
	s.searching = true
	s.expanding = false
	s.complete = len(s.bodies) == 0
	s.drawnInitial = false
	s.done = len(s.bodies) == 0

	if len(s.bodies) == 0 {
		return
	}
	active := max(1, s.count)
	if cap(s.bodies) >= active {
		s.bodies = s.bodies[:active]
	}
	for k := range active {
		b := &s.bodies[k]
		b.pos = b.start
		b.cellX = int(math.RoundToEven(b.start.x))
		b.cellY = int(math.RoundToEven(b.start.y))
		for i := range b.paths {
			b.paths[i].currentStep = 0
			b.paths[i].total = 0
			b.paths[i].maxSteps = 0
		}
		b.active = 0
		b.paths[0].activate(b.start)
	}
}

// Step advances the spotlights by dt and draws the current frame.
func (s *spotlights) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.bodies) == 0 || len(s.bright) == 0 {
		if s.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.drawnInitial = true
		s.done = true
		return true, true
	}

	if s.done && s.drawnInitial {
		return false, true
	}

	if dt > 0 {
		s.elapsed += dt
	}

	targetTick := s.targetTick()

	if !s.drawnInitial {
		if s.duration > 0 && s.totalTick <= 1 && s.elapsed < s.duration {
			s.drawnInitial = true
			s.render(dst)
			return true, false
		}
		s.advanceTick()
		s.drawnInitial = true
		for s.tick < targetTick && !s.done {
			s.advanceTick()
		}
		s.render(dst)
		return true, s.finished()
	}

	if s.duration > 0 && s.totalTick <= 1 && s.elapsed < s.duration {
		return false, false
	}

	if targetTick <= s.tick {
		return false, false
	}

	for s.tick < targetTick && !s.done {
		s.advanceTick()
	}
	s.render(dst)
	return true, s.finished()
}

// finished reports whether an explicitly timed spotlight run has completed.
func (s *spotlights) finished() bool {
	return s.done && s.duration > 0
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (s *spotlights) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick captures one rendered frame and then advances the simulation.
func (s *spotlights) advanceTick() {
	s.tick++
	s.computeFrame()
	s.advanceState()
	if s.complete {
		s.done = true
	}
}

// advanceState performs terminaltexteffects' per-frame search and motion logic.
func (s *spotlights) advanceState() {
	if s.complete {
		return
	}
	if s.searching {
		s.searchLeft--
		if s.searchLeft == 0 {
			for k := range len(s.bodies) {
				b := &s.bodies[k]
				b.active = spotCenterPath
				b.paths[spotCenterPath].activate(b.pos)
			}
			s.searching = false
		}
	}

	anyActive := false
	for k := range len(s.bodies) {
		if s.bodies[k].active >= 0 {
			anyActive = true
			break
		}
	}
	if !anyActive {
		if len(s.bodies) > 1 {
			s.bodies = s.bodies[:1]
		}
		s.expanding = true
		s.rangeNow++
		if float64(s.rangeNow) > s.expandLimit {
			s.complete = true
		}
	}

	for k := range len(s.bodies) {
		s.moveBody(&s.bodies[k])
	}
}

// moveBody advances one spotlight along its active path.
func (s *spotlights) moveBody(b *spotBody) {
	if b.active < 0 {
		return
	}
	p := &b.paths[b.active]
	pos := p.step()
	b.pos = pos
	b.cellX = int(math.RoundToEven(pos.x))
	b.cellY = int(math.RoundToEven(pos.y))
	if p.currentStep == p.maxSteps {
		if b.active == spotCenterPath {
			b.active = -1
			return
		}
		next := (b.active + 1) % spotPathCount
		b.active = next
		b.paths[next].activate(pos)
	}
}

// computeFrame evaluates illumination and stores one frame's glyph colors.
func (s *spotlights) computeFrame() {
	if s.unstyled {
		clear(s.frameColor)
		return
	}
	litRange := s.rangeNow
	count := len(s.bodies)
	a2 := litRange * litRange
	b2 := (float64(litRange) / 2) * (float64(litRange) / 2)
	inner := float64(litRange) * (1 - spotBeamFalloff)
	falloffWidth := float64(litRange) * spotBeamFalloff

	for i := range s.bright {
		col := s.cellCol[i]
		row := s.cellRow[i]
		width := s.cellWidth[i]

		lit := false
		for off := range width {
			cellCol := col + off
			for k := range count {
				cx := s.bodies[k].cellX
				cy := s.bodies[k].cellY
				dc := cellCol - cx
				if dc < -litRange || dc > litRange {
					continue
				}
				offset := 0
				if litRange != 0 {
					ratio := float64(dc*dc) / float64(a2)
					offset = int(math.Trunc(math.Sqrt(b2 * (1 - ratio))))
				}
				if row >= cy-offset && row <= cy+offset {
					lit = true
					break
				}
			}
			if lit {
				break
			}
		}
		if !lit {
			s.frameColor[i] = s.dark[i]
			continue
		}

		distance := math.Inf(1)
		for k := range count {
			dx := float64(col - s.bodies[k].cellX)
			dy := float64(row - s.bodies[k].cellY)
			if d := math.Hypot(dx, dy*2); d < distance {
				distance = d
			}
		}
		if spotBeamFalloff > 0 && distance > inner {
			factor := 1 - (distance-inner)/falloffWidth
			if factor < spotMinFalloffLevel {
				factor = spotMinFalloffLevel
			}
			s.frameColor[i] = tteAdjustBrightness(s.bright[i], factor)
			continue
		}
		s.frameColor[i] = s.bright[i]
	}
}

func (s *spotlights) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i, g := range s.target.Glyphs {
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: s.frameColor[i]})
	}
}
