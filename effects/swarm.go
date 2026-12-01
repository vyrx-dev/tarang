package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SwarmOption configures a [Swarm] effect.
type SwarmOption func(*swarmConfig)

type swarmConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	flash    tarang.Color
	custom   bool
}

// WithSwarmDuration scales the swarm animation to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithSwarmDuration(d time.Duration) SwarmOption {
	return func(c *swarmConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSwarmGradient sets the color ramp glyphs land in.
//
// An empty gradient renders landed glyphs unstyled.
func WithSwarmGradient(g tarang.Gradient) SwarmOption {
	return func(c *swarmConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithSwarmColor sets the color glyphs flash toward while riding a swarm.
func WithSwarmColor(c tarang.Color) SwarmOption {
	return func(cfg *swarmConfig) {
		cfg.flash = c
	}
}

// TTE SwarmConfig defaults.
const (
	swarmGradientSteps  = 12
	swarmGradientStepsS = 7
	swarmFlashList      = 10
	swarmMinSize        = 0.1
	swarmCoordination   = 0.80
	swarmAreaMin        = 2
	swarmAreaMax        = 4
	swarmRowScale       = 2
	swarmMaxAreas       = swarmAreaMax
	swarmMirrorLen      = swarmFlashList + 2*(swarmGradientStepsS+1)
)

var (
	swarmDefaultStops = [2]tarang.Color{
		tarang.MustHex("#31b900"),
		tarang.MustHex("#f0ff65"),
	}
	swarmBaseColors = [1]tarang.Color{
		tarang.MustHex("#31a0d4"),
	}
	swarmDefaultFlash = tarang.MustHex("#f2ea79")
)

// Path kinds, mirroring the TTE effect's per-character path chain.
const (
	swarmPathNone = iota
	swarmPathOrigin
	swarmPathInner
	swarmPathInput
)

// Scene kinds.
const (
	swarmSceneNone = iota
	swarmSceneFlash
	swarmSceneInput
)

type swarmCoord struct {
	col, row int
}

type swarmPath struct {
	kind    int
	active  bool
	area    int
	inner   int
	wp      swarmCoord
	speed   float64
	ease    func(float64) float64
	startX  float64
	startY  float64
	total   float64
	maxStep int
	step    int
	last    float64
}

type swarmGlyph struct {
	col, row       int
	exactX, exactY float64
	targetCol      int
	targetRow      int
	swarm          int
	areaCount      int
	originWP       [swarmMaxAreas]swarmCoord
	inner0WP       [swarmMaxAreas]swarmCoord
	inner1WP       [swarmMaxAreas]swarmCoord
	inputWP        swarmCoord
	final          tarang.Color

	visible bool
	active  bool
	layer   int
	color   tarang.Color
	path    swarmPath

	scene      int
	sceneIndex int
	sceneTick  int
}

type swarmGroup struct {
	chars []int
	spawn swarmCoord
	flash [swarmMirrorLen]tarang.Color
}

type swarm struct {
	duration       time.Duration
	gradient       tarang.Gradient
	flash          tarang.Color
	customGradient bool
	unstyled       bool

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	glyphs        []swarmGlyph
	groups        []swarmGroup
	swarmSize     int

	rng      ttePythonRand
	rngStart ttePythonRand

	pop         int
	current     int
	callNext    bool
	activeArea  int
	activeCount int
	elapsed     time.Duration
	totalTick   int
	tick        int
	drawn       bool
	done        bool
	haveCurrent bool
}

// Swarm groups glyphs into swarms that fly in from outside the canvas, visit
// seeded focus areas, and peel off into their input cells.
//
// Grouping, focus areas, waypoints, and coordination draws replay
// terminaltexteffects' seeded Mersenne Twister stream, so a seeded Tarang run
// matches TTE tick for tick.
func Swarm(opts ...SwarmOption) tarang.Effect {
	cfg := swarmConfig{
		gradient: tarang.NewGradient(swarmDefaultStops[0], swarmDefaultStops[1]),
		flash:    swarmDefaultFlash,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &swarm{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		flash:          cfg.flash,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
	}
}

// Init replays terminaltexteffects' build RNG, then dry-runs the timeline so an
// explicit duration maps its final tick.
func (s *swarm) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.width, s.height = target.Width, target.Height
	s.totalTick = 0
	s.glyphs = s.glyphs[:0]
	s.groups = s.groups[:0]

	n := len(target.Glyphs)
	if n == 0 || s.width <= 0 || s.height <= 0 {
		s.Reset()
		return
	}

	var stops []tarang.Color
	if s.customGradient {
		stops = s.gradient.Stops
	} else {
		stops = swarmDefaultStops[:]
	}
	s.spectrum = tteBuildSpectrum(s.spectrum[:0], stops, []int{swarmGradientSteps})

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	for _, g := range target.Glyphs[1:] {
		minX = min(minX, g.X)
		maxX = max(maxX, g.X+int(g.Width)-1)
	}
	minCol, maxCol := minX+1, maxX+1

	if cap(s.glyphs) < n {
		s.glyphs = make([]swarmGlyph, n)
	} else {
		s.glyphs = s.glyphs[:n]
		clear(s.glyphs)
	}
	for i, g := range target.Glyphs {
		sg := &s.glyphs[i]
		sg.col = g.X + 1
		sg.row = s.height - g.Y
		sg.targetCol, sg.targetRow = sg.col, sg.row
		if s.unstyled {
			sg.final = tarang.Color{}
		} else {
			sg.final = swarmHorizontalColor(s.spectrum, sg.col, minCol, maxCol)
		}
		sg.color = sg.final
	}

	s.swarmSize = int(max(math.RoundToEven(float64(n)*swarmMinSize), 1))
	s.makeGroups()

	minRowEnough := min(s.width, s.height)
	areaRadius := max(minRowEnough/6, 1) * swarmRowScale
	focusRadius := swarmRowScale * max(minRowEnough/2, 1)

	baseColor := swarmBaseColors[0]
	baseSpectrum := tteBuildSpectrum(nil, []tarang.Color{baseColor, s.flash}, []int{swarmGradientStepsS})

	rng := newTTEPythonRand(seed)
	for gi := range s.groups {
		group := &s.groups[gi]
		// random.choice still draws from a one-element tuple.
		_ = rng.below(len(swarmBaseColors))
		mirror := make([]tarang.Color, 0, len(baseSpectrum)+swarmFlashList+len(baseSpectrum))
		mirror = append(mirror, baseSpectrum...)
		for range swarmFlashList {
			mirror = append(mirror, s.flash)
		}
		for _, c := range slices.Backward(baseSpectrum) {
			mirror = append(mirror, c)
		}
		for k := range group.flash {
			group.flash[k] = s.flash
			if k < len(mirror) {
				group.flash[k] = mirror[k]
			}
		}

		spawn := s.randomOutside(&rng)
		group.spawn = spawn
		areaCount := swarmAreaMin + rng.below(swarmAreaMax-swarmAreaMin+1)

		var areaCoords [swarmMaxAreas][]swarmCoord
		lastFocus := spawn
		for a := range areaCount {
			limit := int(math.RoundToEven(2 * math.Pi * float64(focusRadius) / swarmRowScale))
			potential := ringsCircleCoords(lastFocus.col, lastFocus.row, focusRadius, limit)
			order := make([]int, len(potential))
			for k := range order {
				order[k] = k
			}
			rng.shuffle(order)
			next := swarmCoord{}
			found := false
			for _, k := range order {
				pc := potential[k]
				c := swarmCoord(pc)
				if s.swarmInCanvas(c) {
					next = c
					found = true
					break
				}
			}
			if !found {
				next = swarmCoord{1 + rng.below(s.width), 1 + rng.below(s.height)}
			}
			areaCoords[a] = swarmCircleCoords(lastFocus.col, lastFocus.row, areaRadius)
			lastFocus = next
		}

		for _, giChar := range group.chars {
			sg := &s.glyphs[giChar]
			sg.swarm = gi
			sg.areaCount = areaCount
			sg.originWP = [swarmMaxAreas]swarmCoord{}
			sg.inner0WP = [swarmMaxAreas]swarmCoord{}
			sg.inner1WP = [swarmMaxAreas]swarmCoord{}
			for a := range areaCount {
				coords := areaCoords[a]
				sg.originWP[a] = coords[rng.below(len(coords))]
				sg.inner0WP[a] = coords[rng.below(len(coords))]
				sg.inner1WP[a] = coords[rng.below(len(coords))]
			}
			sg.inputWP = swarmCoord{sg.targetCol, sg.targetRow}
			sg.exactX, sg.exactY = float64(spawn.col), float64(spawn.row)
			sg.col, sg.row = spawn.col, spawn.row
		}
	}

	s.rngStart = rng
	s.Reset()
	for s.pop != 0 || s.activeCount != 0 {
		s.advanceTick()
	}
	s.totalTick = s.tick
	s.Reset()
}

// makeGroups mirrors make_swarms: consecutive reading-order chunks, with a
// short final chunk merged into its predecessor.
func (s *swarm) makeGroups() {
	n := len(s.glyphs)
	start := 0
	for start < n {
		end := min(start+s.swarmSize, n)
		group := swarmGroup{chars: make([]int, end-start)}
		for k := start; k < end; k++ {
			group.chars[k-start] = k
		}
		s.groups = append(s.groups, group)
		start = end
	}
	if len(s.groups) == 0 {
		return
	}
	last := s.groups[len(s.groups)-1]
	s.groups = s.groups[:len(s.groups)-1]
	if len(last.chars) < s.swarmSize/2 {
		if len(s.groups) > 0 {
			s.groups[len(s.groups)-1].chars = append(s.groups[len(s.groups)-1].chars, last.chars...)
		} else {
			s.groups = append(s.groups, last)
		}
	} else {
		s.groups = append(s.groups, last)
	}
}

// randomOutside mirrors Canvas.random_coord(outside_scope=True).
func (s *swarm) randomOutside(rng *ttePythonRand) swarmCoord {
	aboveCol := 1 + rng.below(s.width)
	belowCol := 1 + rng.below(s.width)
	leftRow := 1 + rng.below(s.height)
	rightRow := 1 + rng.below(s.height)
	switch rng.below(4) {
	case 0:
		return swarmCoord{aboveCol, s.height + 1}
	case 1:
		return swarmCoord{belowCol, 0}
	case 2:
		return swarmCoord{0, leftRow}
	default:
		return swarmCoord{s.width + 1, rightRow}
	}
}

// swarmInCanvas reports whether c is within the inclusive canvas bounds.
func (s *swarm) swarmInCanvas(c swarmCoord) bool {
	return c.col >= 1 && c.col <= s.width && c.row >= 1 && c.row <= s.height
}

// swarmCircleCoords mirrors geometry.find_coords_in_circle.
func swarmCircleCoords(centerCol, centerRow, radius int) []swarmCoord {
	if radius == 0 {
		return []swarmCoord{{centerCol, centerRow}}
	}
	aSquared := float64(radius * radius)
	bSquared := math.Pow(float64(radius)/swarmRowScale, 2)
	coords := make([]swarmCoord, 0, (2*radius+1)*radius)
	for x := centerCol - radius; x <= centerCol+radius; x++ {
		xComponent := float64((x-centerCol)*(x-centerCol)) / aSquared
		maxY := int(math.Sqrt(float64(bSquared * (1 - xComponent))))
		for y := centerRow - maxY; y <= centerRow+maxY; y++ {
			coords = append(coords, swarmCoord{x, y})
		}
	}
	return coords
}

// swarmHorizontalColor returns the final gradient color for a TTE column.
func swarmHorizontalColor(spectrum []tarang.Color, col, minCol, maxCol int) tarang.Color {
	frac := 0.0
	if maxCol > minCol {
		frac = float64(col-minCol) / float64(maxCol-minCol)
	}
	return tteSpectrumAt(spectrum, frac)
}

// Reset rewinds the animation to its post-build state.
func (s *swarm) Reset() {
	s.rng = s.rngStart
	s.pop = len(s.groups)
	s.current = -1
	s.haveCurrent = false
	s.callNext = true
	s.activeArea = 0
	s.activeCount = 0
	s.tick = 0
	s.elapsed = 0
	s.drawn = false
	s.done = len(s.target.Glyphs) == 0
	for i := range s.glyphs {
		sg := &s.glyphs[i]
		sg.visible = false
		sg.active = false
		sg.layer = 0
		sg.scene = swarmSceneNone
		sg.sceneIndex = 0
		sg.sceneTick = 0
		sg.path = swarmPath{}
		group := &s.groups[sg.swarm]
		sg.exactX, sg.exactY = float64(group.spawn.col), float64(group.spawn.row)
		sg.col, sg.row = group.spawn.col, group.spawn.row
		sg.color = tarang.Color{}
	}
}

// activatePath starts one single-waypoint path from the glyph's exact position.
func (s *swarm) activatePath(sg *swarmGlyph, kind, area, inner int, wp swarmCoord, speed float64, easeFn func(float64) float64) {
	sg.path = swarmPath{kind: kind, area: area, inner: inner, wp: wp, speed: speed, ease: easeFn}
	sg.path.startX, sg.path.startY = sg.exactX, sg.exactY
	dx := float64(wp.col) - sg.exactX
	dy := float64(wp.row) - sg.exactY
	sg.path.total = tteHypot(dx, dy*swarmRowScale)
	sg.path.maxStep = int(math.RoundToEven(sg.path.total / speed))
	sg.path.active = true
}

// activateOrigin starts an area's approach path and its flash scene.
func (s *swarm) activateOrigin(sg *swarmGlyph, area int) {
	s.activatePath(sg, swarmPathOrigin, area, 0, sg.originWP[area], 0.4, swarmOutSine)
	sg.layer = 1
	sg.scene = swarmSceneFlash
	sg.sceneIndex = 0
	sg.sceneTick = 0
	sg.color = s.groups[sg.swarm].flash[0]
}

// activateInner starts one inner swarm-area path.
func (s *swarm) activateInner(sg *swarmGlyph, area, inner int) {
	wp := sg.inner0WP[area]
	if inner == 1 {
		wp = sg.inner1WP[area]
	}
	s.activatePath(sg, swarmPathInner, area, inner, wp, 0.18, ease.InOutSine)
}

// activateInput starts the landing path and its flash scene.
func (s *swarm) activateInput(sg *swarmGlyph) {
	s.activatePath(sg, swarmPathInput, 0, 0, sg.inputWP, 0.45, ease.InOutQuad)
	sg.layer = 1
	sg.scene = swarmSceneFlash
	sg.sceneIndex = 0
	sg.sceneTick = 0
	sg.color = s.groups[sg.swarm].flash[0]
}

// stepPath advances a path one tick and reports whether it completed.
func (p *swarmPath) stepPath() bool {
	if p.maxStep == 0 || p.step >= p.maxStep || p.total == 0 {
		return p.step == p.maxStep
	}
	p.step++
	var factor float64
	if p.ease != nil {
		factor = p.ease(float64(p.step) / float64(p.maxStep))
	} else {
		factor = float64(p.step) / float64(p.maxStep)
	}
	dist := float64(factor * p.total)
	p.last = dist
	return p.step == p.maxStep
}

// pathPosition returns the exact position after stepPath.
func (p *swarmPath) pathPosition() (float64, float64) {
	if p.maxStep == 0 || p.total == 0 {
		return float64(p.wp.col), float64(p.wp.row)
	}
	t := p.last / p.total
	u := 1 - t
	return float64(u*p.startX) + float64(t*float64(p.wp.col)),
		float64(u*p.startY) + float64(t*float64(p.wp.row))
}

// move advances the active path and runs the chain's completion events.
func (s *swarm) move(sg *swarmGlyph) {
	if !sg.path.active {
		return
	}
	completed := sg.path.stepPath()
	x, y := sg.path.pathPosition()
	sg.exactX, sg.exactY = x, y
	sg.col = int(math.RoundToEven(x))
	sg.row = int(math.RoundToEven(y))
	if !completed {
		return
	}
	switch sg.path.kind {
	case swarmPathOrigin:
		area := sg.path.area
		sg.path.active = false
		sg.scene = swarmSceneNone
		s.activateInner(sg, area, 0)
	case swarmPathInner:
		area, inner := sg.path.area, sg.path.inner
		sg.path.active = false
		switch {
		case inner == 0:
			s.activateInner(sg, area, 1)
		case area+1 < sg.areaCount:
			s.activateOrigin(sg, area+1)
		default:
			s.activateInput(sg)
		}
	case swarmPathInput:
		sg.path.active = false
		sg.layer = 0
		sg.scene = swarmSceneInput
		sg.sceneIndex = 0
		sg.sceneTick = 0
		sg.color = s.inputColor(sg, 0)
	}
}

// inputColor returns an input scene frame color.
func (s *swarm) inputColor(sg *swarmGlyph, index int) tarang.Color {
	if s.unstyled {
		return tarang.Color{}
	}
	return tteLerpColor(s.flash, sg.final, float64(min(max(index, 0), swarmFlashList))/float64(swarmFlashList))
}

// stepScene advances the glyph's active scene.
func (s *swarm) stepScene(sg *swarmGlyph) {
	switch sg.scene {
	case swarmSceneFlash:
		if sg.path.active && sg.path.total > 0 {
			progress := clamp01(sg.path.last / sg.path.total)
			index := int(math.RoundToEven(float64(len(s.groups[sg.swarm].flash)-1) * progress))
			index = min(max(index, 0), len(s.groups[sg.swarm].flash)-1)
			sg.color = s.groups[sg.swarm].flash[index]
		}
	case swarmSceneInput:
		sg.color = s.inputColor(sg, sg.sceneIndex)
		sg.sceneTick++
		if sg.sceneTick >= 3 {
			sg.sceneTick = 0
			sg.sceneIndex++
			if sg.sceneIndex >= swarmFlashList+1 {
				sg.scene = swarmSceneNone
				sg.sceneIndex = 0
				sg.color = s.inputColor(sg, swarmFlashList)
			}
		}
	}
}

// tickGlyph advances one glyph: motion, then its scene.
func (s *swarm) tickGlyph(sg *swarmGlyph) {
	s.move(sg)
	s.stepScene(sg)
	if !sg.path.active && sg.scene == swarmSceneNone {
		sg.active = false
		s.activeCount--
	}
}

// advanceTick runs one terminaltexteffects frame.
func (s *swarm) advanceTick() {
	s.tick++
	if s.totalTick > 0 && s.tick >= s.totalTick {
		s.done = true
	}

	if s.pop > 0 || s.activeCount > 0 {
		if s.pop > 0 && s.callNext {
			s.callNext = false
			s.pop--
			s.current = s.pop
			s.haveCurrent = true
			s.activeArea = 0
			group := &s.groups[s.current]
			for _, gi := range group.chars {
				sg := &s.glyphs[gi]
				s.activateOrigin(sg, 0)
				sg.visible = true
				if !sg.active {
					sg.active = true
					s.activeCount++
				}
			}
		}
		if s.haveCurrent && s.activeCount < len(s.groups[s.current].chars) {
			s.callNext = true
		}
		if s.haveCurrent {
			group := &s.groups[s.current]
			for _, gi := range group.chars {
				sg := &s.glyphs[gi]
				if sg.path.active && sg.path.kind == swarmPathOrigin && sg.path.area > s.activeArea {
					s.activeArea = sg.path.area
					for _, oj := range group.chars {
						if oj == gi {
							continue
						}
						if s.rng.float64() < swarmCoordination {
							other := &s.glyphs[oj]
							s.activateOrigin(other, s.activeArea)
						}
					}
					break
				}
			}
		}
		for i := range s.glyphs {
			if s.glyphs[i].active {
				s.tickGlyph(&s.glyphs[i])
			}
		}
	}
}

// Step advances the swarm by dt and draws the current frame.
func (s *swarm) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
		if s.drawn {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.drawn = true
		s.done = true
		return true, true
	}
	if s.done && s.drawn {
		return false, true
	}
	if dt > 0 {
		s.elapsed += dt
	}
	targetTick := s.targetTick()

	if !s.drawn {
		if s.duration > 0 && s.totalTick <= 1 {
			if s.elapsed < s.duration {
				s.drawn = true
				s.render(dst)
				return true, false
			}
			s.advanceTick()
			s.drawn = true
			s.done = true
			s.render(dst)
			return true, true
		}
		s.advanceTick()
		s.drawn = true
		for s.tick < targetTick && !s.done {
			s.advanceTick()
		}
		s.render(dst)
		return true, s.done
	}
	if s.duration > 0 && s.totalTick <= 1 {
		if s.elapsed < s.duration {
			return false, false
		}
		s.done = true
		s.render(dst)
		return true, true
	}
	if targetTick <= s.tick {
		return false, false
	}
	for s.tick < targetTick && !s.done {
		s.advanceTick()
	}
	s.render(dst)
	return true, s.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (s *swarm) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints layer 0 glyphs before layer 1 ones, in id order inside a layer.
func (s *swarm) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for layer := range 2 {
		for i := range s.glyphs {
			sg := &s.glyphs[i]
			if !sg.visible || sg.layer != layer {
				continue
			}
			x, y := sg.col-1, s.height-sg.row
			if x < 0 || x >= s.width || y < 0 || y >= s.height {
				continue
			}
			dst.SetGlyph(x, y, s.target.Glyphs[i], tarang.Style{FG: sg.color})
		}
	}
}

// swarmOutSine mirrors terminaltexteffects' out_sine easing.
func swarmOutSine(t float64) float64 {
	return math.Sin((t * math.Pi) / 2)
}
