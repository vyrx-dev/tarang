package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// RingsOption configures a [Rings] effect.
type RingsOption func(*ringsConfig)

type ringsConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	count    int
	custom   bool
}

// WithRingsDuration scales the rings animation to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithRingsDuration(d time.Duration) RingsOption {
	return func(c *ringsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithRingsGradient sets the color ramp the rings dissolve into.
//
// An empty gradient renders dissipated glyphs unstyled.
func WithRingsGradient(g tarang.Gradient) RingsOption {
	return func(c *ringsConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithRingsCount caps how many concentric rings the glyphs spread across.
//
// Zero, the default, keeps terminaltexteffects' geometry-driven ring count.
// Values below 1 clamp to 1.
func WithRingsCount(n int) RingsOption {
	return func(c *ringsConfig) {
		c.count = max(1, n)
	}
}

// TTE RingsConfig defaults.
const (
	ringsGradientSteps  = 12
	ringsGapFraction    = 0.1
	ringsSpinDuration   = 200
	ringsDisperseDur    = 200
	ringsSpinCycles     = 3
	ringsInitialHold    = 100
	ringsSceneTicks     = 9
	ringsGradientDur    = 3
	ringsDisperseDurScn = 10
	ringsRowScale       = 2
	ringsSpeedMin       = 0.25
	ringsSpeedMax       = 1.0
	ringsRingCoordLimit = 7
)

var ringsDefaultStops = [3]tarang.Color{
	tarang.MustHex("#ab48ff"),
	tarang.MustHex("#e7b2b2"),
	tarang.MustHex("#fffebd"),
}

var ringsColors = [3]tarang.Color{
	tarang.MustHex("#ab48ff"),
	tarang.MustHex("#e7b2b2"),
	tarang.MustHex("#fffebd"),
}

// Rings disperses glyphs into spinning concentric rings, then lets each ring
// dissolve and the glyphs settle into terminaltexteffects' vertical gradient.
//
// Ring geometry, rotation speeds, shuffle order, and dispersion waypoints
// replay terminaltexteffects' seeded Mersenne Twister stream, so a seeded
// Tarang run matches TTE tick for tick.
func Rings(opts ...RingsOption) tarang.Effect {
	cfg := ringsConfig{
		gradient: tarang.NewGradient(ringsDefaultStops[0], ringsDefaultStops[1], ringsDefaultStops[2]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &rings{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
		maxRings:       cfg.count,
	}
}

type ringsCoord struct {
	col, row int
}

// Path kinds, mirroring the TTE effect's named paths.
const (
	ringsPathNone = iota
	ringsPathExternal
	ringsPathInitial
	ringsPathDisperse
	ringsPathCondense
	ringsPathRing
	ringsPathHome
)

// Scene kinds, mirroring the TTE effect's named scenes.
const (
	ringsSceneNone = iota
	ringsSceneStart
	ringsSceneGradient
	ringsSceneDisperse
)

type ringsPath struct {
	kind    int
	active  bool
	count   int
	pathIdx int
	wps     [5]ringsCoord
	speed   float64
	ease    func(float64) float64
	loop    bool

	startX, startY float64
	total          float64
	maxStep        int
	step           int

	segN     int
	segStart [5][2]float64
	segEnd   [5][2]float64
	segDist  [5]float64
}

type ringsGlyph struct {
	col, row       int
	exactX, exactY float64
	targetCol      int
	targetRow      int

	final    tarang.Color
	color    tarang.Color
	ringTint tarang.Color

	visible bool
	active  bool
	ringIdx int

	startIdx     int
	lastRingPath int
	extCol       int
	extRow       int

	disperse [5]ringsCoord
	path     ringsPath

	sceneKind  int
	sceneIndex int
	sceneTick  int
	sceneLive  bool
}

type ringsRing struct {
	coords    []ringsCoord
	speed     float64
	color     tarang.Color
	clockwise bool
	chars     []int
}

// coordAt returns the ring cell for rotation path pathIdx of a glyph.
func (rr *ringsRing) coordAt(start, pathIdx int) ringsCoord {
	n := len(rr.coords)
	k := ((start+pathIdx)%n + n) % n
	if rr.clockwise {
		k = n - 1 - k
	}
	return rr.coords[k]
}

type rings struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool
	maxRings       int

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	glyphs        []ringsGlyph
	rings         []ringsRing
	ringGap       int
	centerCol     int
	centerRow     int
	rectBuf       []ringsCoord

	rng      ttePythonRand
	rngStart ttePythonRand

	phase           int
	initialDisperse bool
	initialRemain   int
	spinRemain      int
	disperseRemain  int
	cyclesRemain    int
	activeCount     int
	elapsed         time.Duration
	totalTick       int
	tick            int
	drawnInitial    bool
	done            bool
}

const (
	ringsPhaseStart = iota
	ringsPhaseDisperse
	ringsPhaseSpin
	ringsPhaseFinal
	ringsPhaseComplete
)

// Init replays terminaltexteffects' build RNG to create rings and assign
// glyphs, then dry-runs the timeline so an explicit duration maps its last tick.
func (r *rings) Init(target tarang.Target, seed uint64) {
	r.target = target
	r.width, r.height = target.Width, target.Height
	r.totalTick = 0
	r.glyphs = r.glyphs[:0]
	r.rings = r.rings[:0]

	n := len(target.Glyphs)
	if n == 0 || r.width <= 0 || r.height <= 0 {
		r.Reset()
		return
	}

	var stops []tarang.Color
	if r.customGradient {
		stops = r.gradient.Stops
	} else {
		stops = ringsDefaultStops[:]
	}
	r.spectrum = tteBuildSpectrum(r.spectrum[:0], stops, []int{ringsGradientSteps})

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}

	if cap(r.glyphs) < n {
		r.glyphs = make([]ringsGlyph, n)
	} else {
		r.glyphs = r.glyphs[:n]
		clear(r.glyphs)
	}
	for i, g := range target.Glyphs {
		rg := &r.glyphs[i]
		rg.col = g.X + 1
		rg.row = r.height - g.Y
		rg.exactX, rg.exactY = float64(rg.col), float64(rg.row)
		rg.targetCol, rg.targetRow = rg.col, rg.row
		rg.ringIdx = -1
		rg.visible = true
		rg.sceneKind = ringsSceneStart
		rg.sceneLive = true
		if r.unstyled {
			rg.final = tarang.Color{}
		} else {
			rg.final = tteVerticalColor(r.spectrum, g.Y, minY, maxY)
		}
		rg.color = rg.final
	}

	r.centerCol = 1 + (r.width-1)/2
	r.centerRow = 1 + (r.height-1)/2
	r.ringGap = int(max(math.RoundToEven(float64(min(r.height, r.width))*ringsGapFraction), 1))

	pending := make([]int, n)
	for i := range pending {
		pending[i] = i
	}
	rng := newTTEPythonRand(seed)
	rng.shuffle(pending)

	// Create the rings. Each ring draws its rotation speed when constructed.
	for radiusScale := 1; radiusScale < max(r.width, r.height); radiusScale += r.ringGap {
		if r.maxRings > 0 && len(r.rings) >= r.maxRings {
			break
		}
		radius := radiusScale * ringsRowScale
		coords := ringsCircleCoords(r.centerCol, r.centerRow, radius, ringsRingCoordLimit*radiusScale)
		if len(coords) == 0 {
			break
		}
		inside := 0
		for _, c := range coords {
			if r.inCanvas(c) {
				inside++
			}
		}
		if float64(inside)/float64(len(coords)) < 0.25 {
			break
		}
		color := ringsColors[len(r.rings)%len(ringsColors)]
		r.rings = append(r.rings, ringsRing{
			coords:    coords,
			speed:     ringsSpeedMin + float64((ringsSpeedMax-ringsSpeedMin)*rng.float64()),
			color:     color,
			clockwise: len(r.rings)%2 == 1,
		})
	}

	// Assign glyphs to rings in shuffled order.
	next := 0
	for ri := range r.rings {
		ring := &r.rings[ri]
		if cap(ring.chars) < len(ring.coords) {
			ring.chars = make([]int, 0, len(ring.coords))
		} else {
			ring.chars = ring.chars[:0]
		}
		for range ring.coords {
			if next >= len(pending) {
				break
			}
			gi := pending[next]
			next++
			rg := &r.glyphs[gi]
			rg.ringIdx = ri
			rg.startIdx = len(ring.chars)
			rg.ringTint = ring.color
			rg.color = rg.final
			ring.chars = append(ring.chars, gi)
		}
	}

	// External paths for every glyph that did not land in a ring.
	for i := range r.glyphs {
		rg := &r.glyphs[i]
		if rg.ringIdx >= 0 {
			continue
		}
		rg.extCol, rg.extRow = r.randomOutside(rng)
	}

	r.rngStart = rng
	r.Reset()
	for {
		r.advanceTick()
		if r.phase == ringsPhaseComplete {
			break
		}
	}
	r.totalTick = r.tick
	r.Reset()
}

// inCanvas reports whether c is within the inclusive canvas bounds.
func (r *rings) inCanvas(c ringsCoord) bool {
	return c.col >= 1 && c.col <= r.width && c.row >= 1 && c.row <= r.height
}

// randomOutside mirrors Canvas.random_coord(outside_scope=True).
func (r *rings) randomOutside(rng ttePythonRand) (int, int) {
	aboveCol := 1 + rng.below(r.width)
	belowCol := 1 + rng.below(r.width)
	leftRow := 1 + rng.below(r.height)
	rightRow := 1 + rng.below(r.height)
	switch rng.below(4) {
	case 0:
		return aboveCol, r.height + 1
	case 1:
		return belowCol, 0
	case 2:
		return 0, leftRow
	default:
		return r.width + 1, rightRow
	}
}

// ringsCircleCoords mirrors geometry.find_coords_on_circle with unique points.
func ringsCircleCoords(originCol, originRow, radius, limit int) []ringsCoord {
	if radius == 0 {
		return []ringsCoord{{originCol, originRow}}
	}
	angleStep := 2 * math.Pi / float64(limit)
	rowRadius := radius / ringsRowScale
	coords := make([]ringsCoord, 0, limit)
	for i := range limit {
		angle := angleStep * float64(i)
		x := int(math.RoundToEven(float64(originCol) + float64(float64(radius)*math.Cos(angle))))
		y := int(math.RoundToEven(float64(originRow) + float64(float64(rowRadius)*math.Sin(angle))))
		duplicate := false
		for _, c := range coords {
			if c.col == x && c.row == y {
				duplicate = true
				break
			}
		}
		if !duplicate {
			coords = append(coords, ringsCoord{x, y})
		}
	}
	return coords
}

// ringsRectCoords mirrors geometry.find_coords_in_rect into a reused buffer.
func (r *rings) rectCoords(origin ringsCoord) []ringsCoord {
	d := r.ringGap
	if d == 0 {
		if len(r.rectBuf) < 1 {
			r.rectBuf = make([]ringsCoord, 1)
		}
		r.rectBuf[0] = origin
		return r.rectBuf[:1]
	}
	size := (2*d + 1) * (2*d + 1)
	if cap(r.rectBuf) < size {
		r.rectBuf = make([]ringsCoord, size)
	}
	r.rectBuf = r.rectBuf[:size]
	k := 0
	for col := origin.col - d; col <= origin.col+d; col++ {
		for row := origin.row - d; row <= origin.row+d; row++ {
			r.rectBuf[k] = ringsCoord{col, row}
			k++
		}
	}
	return r.rectBuf
}

// Reset rewinds the animation to its post-build state.
func (r *rings) Reset() {
	r.rng = r.rngStart
	r.phase = ringsPhaseStart
	r.initialDisperse = false
	r.initialRemain = ringsInitialHold
	r.spinRemain = ringsSpinDuration
	r.disperseRemain = ringsDisperseDur
	r.cyclesRemain = ringsSpinCycles
	r.activeCount = 0
	r.tick = 0
	r.elapsed = 0
	r.drawnInitial = false
	r.done = len(r.target.Glyphs) == 0
	for i := range r.glyphs {
		rg := &r.glyphs[i]
		rg.exactX, rg.exactY = float64(rg.col), float64(rg.row)
		rg.visible = true
		rg.active = false
		rg.lastRingPath = 0
		rg.path = ringsPath{}
		rg.sceneKind = ringsSceneStart
		rg.sceneIndex = 0
		rg.sceneTick = 0
		rg.sceneLive = true
		rg.color = rg.final
	}
}

// activateRingPath activates the glyph's single-waypoint rotation path.
func (r *rings) activateRingPath(rg *ringsGlyph, pathIdx int) {
	ring := &r.rings[rg.ringIdx]
	rg.path = ringsPath{kind: ringsPathRing, count: 1, pathIdx: pathIdx, speed: ring.speed}
	rg.path.wps[0] = ring.coordAt(rg.startIdx, pathIdx)
	rg.path.activate(rg.exactX, rg.exactY)
}

// activateCondense sends a glyph back to the ring path it was on.
func (r *rings) activateCondense(rg *ringsGlyph) {
	ring := &r.rings[rg.ringIdx]
	rg.path = ringsPath{kind: ringsPathCondense, count: 1, speed: 0.1}
	rg.path.wps[0] = ring.coordAt(rg.startIdx, rg.lastRingPath)
	rg.path.activate(rg.exactX, rg.exactY)
}

// activateScene switches a glyph to the named built scene.
func (rg *ringsGlyph) activateScene(kind int) {
	rg.sceneKind = kind
	rg.sceneIndex = 0
	rg.sceneTick = 0
	rg.sceneLive = true
	rg.color = rg.sceneColor(0)
}

// sceneFrames returns the frame count and per-frame duration for a scene.
func ringsSceneShape(kind int) (frames, dur int) {
	switch kind {
	case ringsSceneGradient:
		return ringsSceneTicks, ringsGradientDur
	case ringsSceneDisperse:
		return ringsSceneTicks, ringsDisperseDurScn
	default:
		return 1, 1
	}
}

// sceneColor returns the visual color for a scene frame.
func (rg *ringsGlyph) sceneColor(index int) tarang.Color {
	finalColor := rg.final
	switch rg.sceneKind {
	case ringsSceneGradient:
		return tteLerpColor(finalColor, rg.ringColor(), float64(min(index, ringsSceneTicks-1))/float64(ringsSceneTicks-1))
	case ringsSceneDisperse:
		return tteLerpColor(rg.ringColor(), finalColor, float64(min(index, ringsSceneTicks-1))/float64(ringsSceneTicks-1))
	default:
		return rg.final
	}
}

// ringColor is filled in by the effect when assigning scenes.
func (rg *ringsGlyph) ringColor() tarang.Color {
	return rg.ringTint
}

// stepScene advances one scene tick.
func (rg *ringsGlyph) stepScene() {
	if !rg.sceneLive {
		return
	}
	rg.color = rg.sceneColor(rg.sceneIndex)
	rg.sceneTick++
	frames, dur := ringsSceneShape(rg.sceneKind)
	if rg.sceneTick >= dur {
		rg.sceneTick = 0
		rg.sceneIndex++
		if rg.sceneIndex >= frames {
			rg.sceneIndex = 0
			rg.sceneLive = false
			rg.color = rg.sceneColor(frames - 1)
		}
	}
}

// activate starts a path from the given exact position.
func (p *ringsPath) activate(fromX, fromY float64) {
	p.step = 0
	p.startX, p.startY = fromX, fromY
	p.segN = p.count
	for k := 0; k < p.count; k++ {
		if k == 0 {
			p.segStart[0] = [2]float64{fromX, fromY}
		} else {
			p.segStart[k] = [2]float64{float64(p.wps[k-1].col), float64(p.wps[k-1].row)}
		}
		p.segEnd[k] = [2]float64{float64(p.wps[k].col), float64(p.wps[k].row)}
		dx := p.segEnd[k][0] - p.segStart[k][0]
		dy := p.segEnd[k][1] - p.segStart[k][1]
		p.segDist[k] = tteHypot(dx, dy*ringsRowScale)
	}
	total := 0.0
	for k := 0; k < p.segN; k++ {
		total += p.segDist[k]
	}
	p.total = total
	p.maxStep = int(math.RoundToEven(total / p.speed))
	p.active = true
}

// stepOnce advances one tick and returns the exact position.
func (p *ringsPath) stepOnce() (float64, float64) {
	if p.maxStep == 0 || p.step >= p.maxStep || p.total == 0 {
		last := p.wps[p.count-1]
		return float64(last.col), float64(last.row)
	}
	p.step++
	var factor float64
	if p.ease != nil {
		factor = p.ease(float64(p.step) / float64(p.maxStep))
	} else {
		factor = float64(p.step) / float64(p.maxStep)
	}
	dist := float64(factor * p.total)
	for k := 0; k < p.segN; k++ {
		d := p.segDist[k]
		if dist <= d {
			return p.point(k, dist, d)
		}
		dist -= d
	}
	k := p.segN - 1
	dist += p.segDist[k]
	return p.point(k, dist, p.segDist[k])
}

// point interpolates the active segment.
func (p *ringsPath) point(k int, dist, d float64) (float64, float64) {
	t := 0.0
	if d != 0 {
		t = dist / d
		if p.ease == nil && t > 1 {
			t = 1
		}
	}
	u := 1 - t
	return float64(u*p.segStart[k][0]) + float64(t*p.segEnd[k][0]),
		float64(u*p.segStart[k][1]) + float64(t*p.segEnd[k][1])
}

// move advances the glyph's active path and fires completion events.
func (r *rings) move(rg *ringsGlyph) {
	if !rg.path.active {
		return
	}
	x, y := rg.path.stepOnce()
	rg.exactX, rg.exactY = x, y
	rg.col = int(math.RoundToEven(x))
	rg.row = int(math.RoundToEven(y))
	p := &rg.path
	if p.step != p.maxStep {
		return
	}
	// The path is complete.
	switch p.kind {
	case ringsPathRing:
		p.active = false
		next := (p.pathIdx + 1) % len(r.rings[rg.ringIdx].coords)
		r.activateRingPath(rg, next)
	case ringsPathCondense:
		p.active = false
		r.activateRingPath(rg, rg.lastRingPath)
	case ringsPathInitial:
		p.active = false
		rg.path = ringsPath{kind: ringsPathDisperse, count: 5, speed: 0.14, loop: true}
		copy(rg.path.wps[:], rg.disperse[:])
		rg.path.activate(rg.exactX, rg.exactY)
	case ringsPathDisperse:
		if p.loop {
			p.activate(rg.exactX, rg.exactY)
		} else {
			p.active = false
		}
	case ringsPathExternal:
		p.active = false
		rg.visible = false
	case ringsPathHome:
		p.active = false
	}
}

// tickGlyph advances one glyph: motion, then its scene.
func (r *rings) tickGlyph(rg *ringsGlyph) {
	r.move(rg)
	rg.stepScene()
	if !rg.path.active && !rg.sceneLive {
		rg.active = false
		r.activeCount--
	}
}

// ringSpin condenses every ring glyph back onto its rotation path.
func (r *rings) ringSpin() {
	for ri := range r.rings {
		ring := &r.rings[ri]
		for _, gi := range ring.chars {
			rg := &r.glyphs[gi]
			r.activateCondense(rg)
			rg.activateScene(ringsSceneGradient)
		}
	}
}

// ringDisperse scatters every ring glyph and starts its dissolve scene.
func (r *rings) ringDisperse() {
	for ri := range r.rings {
		ring := &r.rings[ri]
		for _, gi := range ring.chars {
			rg := &r.glyphs[gi]
			rg.lastRingPath = rg.path.pathIdx
			r.makeDisperse(rg, ringsCoord{rg.col, rg.row})
			rg.activateScene(ringsSceneDisperse)
		}
	}
}

// makeDisperse fills a glyph's five-waypoint looping dispersion path.
func (r *rings) makeDisperse(rg *ringsGlyph, origin ringsCoord) {
	if rg.ringIdx < 0 {
		return
	}
	p := &rg.path
	// TTE pops any previous path named "disperse" and builds a new one.
	coords := r.rectCoords(origin)
	for k := range rg.disperse {
		rg.disperse[k] = coords[r.rng.below(len(coords))]
	}
	p.kind = ringsPathDisperse
	p.count = 5
	p.speed = 0.14
	p.ease = nil
	p.loop = true
	p.pathIdx = 0
	copy(p.wps[:], rg.disperse[:])
	p.activate(rg.exactX, rg.exactY)
}

// advanceTick runs one terminaltexteffects frame.
func (r *rings) advanceTick() {
	r.tick++
	if r.totalTick > 0 && r.tick >= r.totalTick {
		r.done = true
	}

	switch r.phase {
	case ringsPhaseStart:
		if r.initialRemain == 0 {
			r.phase = ringsPhaseDisperse
		} else {
			r.initialRemain--
		}
	case ringsPhaseDisperse:
		switch {
		case !r.initialDisperse:
			r.initialDisperse = true
			for ri := range r.rings {
				ring := &r.rings[ri]
				for _, gi := range ring.chars {
					rg := &r.glyphs[gi]
					r.makeDisperse(rg, r.rings[ri].coordAt(rg.startIdx, 0))
					first := rg.disperse[0]
					rg.path = ringsPath{kind: ringsPathInitial, count: 1, speed: 0.3, ease: ease.OutCubic}
					rg.path.wps[0] = first
					rg.path.activate(rg.exactX, rg.exactY)
					rg.activateScene(ringsSceneDisperse)
					if !rg.active {
						rg.active = true
						r.activeCount++
					}
				}
			}
			for i := range r.glyphs {
				rg := &r.glyphs[i]
				if rg.ringIdx >= 0 || rg.active {
					continue
				}
				rg.path = ringsPath{kind: ringsPathExternal, count: 1, speed: 0.8, ease: ringsOutSine}
				rg.path.wps[0] = ringsCoord{rg.extCol, rg.extRow}
				rg.path.activate(rg.exactX, rg.exactY)
				rg.active = true
				r.activeCount++
			}
		case r.disperseRemain == 0:
			r.phase = ringsPhaseSpin
			r.cyclesRemain--
			r.spinRemain = ringsSpinDuration
			r.ringSpin()
		default:
			r.disperseRemain--
		}
	case ringsPhaseSpin:
		if r.spinRemain == 0 {
			if r.cyclesRemain == 0 {
				r.phase = ringsPhaseFinal
				for i := range r.glyphs {
					rg := &r.glyphs[i]
					rg.visible = true
					rg.path = ringsPath{kind: ringsPathHome, count: 1, speed: 0.8, ease: ease.OutQuad}
					rg.path.wps[0] = ringsCoord{rg.targetCol, rg.targetRow}
					rg.path.activate(rg.exactX, rg.exactY)
					if !rg.active {
						rg.active = true
						r.activeCount++
					}
					if rg.ringIdx >= 0 {
						rg.activateScene(ringsSceneDisperse)
					}
				}
			} else {
				r.disperseRemain = ringsDisperseDur
				r.ringDisperse()
				r.phase = ringsPhaseDisperse
			}
		} else {
			r.spinRemain--
		}
	case ringsPhaseFinal:
		if r.activeCount == 0 {
			r.phase = ringsPhaseComplete
		}
	}

	for i := range r.glyphs {
		if r.glyphs[i].active {
			r.tickGlyph(&r.glyphs[i])
		}
	}
}

// Step advances the rings by dt and draws the current frame.
func (r *rings) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(r.target.Glyphs) == 0 {
		if r.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		r.drawnInitial = true
		r.done = true
		return true, true
	}

	if r.done && r.drawnInitial {
		return false, true
	}
	if dt > 0 {
		r.elapsed += dt
	}
	targetTick := r.targetTick()

	if !r.drawnInitial {
		if r.duration > 0 && r.totalTick <= 1 {
			if r.elapsed < r.duration {
				r.drawnInitial = true
				r.render(dst)
				return true, false
			}
			r.advanceTick()
			r.drawnInitial = true
			r.done = true
			r.render(dst)
			return true, true
		}
		r.advanceTick()
		r.drawnInitial = true
		for r.tick < targetTick && !r.done {
			r.advanceTick()
		}
		r.render(dst)
		return true, r.done
	}

	if r.duration > 0 && r.totalTick <= 1 {
		if r.elapsed < r.duration {
			return false, false
		}
		r.done = true
		r.render(dst)
		return true, true
	}
	if targetTick <= r.tick {
		return false, false
	}
	for r.tick < targetTick && !r.done {
		r.advanceTick()
	}
	r.render(dst)
	return true, r.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (r *rings) targetTick() int {
	if r.duration > 0 {
		return tteScaleTargetTick(r.elapsed, r.duration, r.totalTick) + 1
	}
	return tteScaleTargetTick(r.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// ringsOutSine mirrors terminaltexteffects' out_sine easing.
func ringsOutSine(t float64) float64 {
	return math.Sin((t * math.Pi) / 2)
}

// render paints visible glyphs in character-id order.
func (r *rings) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range r.glyphs {
		rg := &r.glyphs[i]
		if !rg.visible {
			continue
		}
		x, y := rg.col-1, r.height-rg.row
		if x < 0 || x >= r.width || y < 0 || y >= r.height {
			continue
		}
		dst.SetGlyph(x, y, r.target.Glyphs[i], tarang.Style{FG: rg.color})
	}
}
