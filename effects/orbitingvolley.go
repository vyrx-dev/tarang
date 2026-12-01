package effects

import (
	"math"
	"sort"
	"time"

	"github.com/vyrx-dev/tarang"
)

// OrbitingVolleyOption configures an [OrbitingVolley] effect.
type OrbitingVolleyOption func(*orbitingVolleyConfig)

type orbitingVolleyConfig struct {
	duration      time.Duration
	gradient      tarang.Gradient
	launcherColor tarang.Color
	customColor   bool
	custom        bool
}

// WithOrbitingVolleyDuration scales the volley to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithOrbitingVolleyDuration(d time.Duration) OrbitingVolleyOption {
	return func(c *orbitingVolleyConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithOrbitingVolleyGradient sets the color ramp assembled glyphs settle into.
//
// An empty gradient renders assembled glyphs and launchers unstyled.
func WithOrbitingVolleyGradient(g tarang.Gradient) OrbitingVolleyOption {
	return func(c *orbitingVolleyConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithOrbitingVolleyLauncherColor overrides the gradient color of the orbiting
// launchers.
//
// An unset color keeps terminaltexteffects' gradient-derived launcher colors.
func WithOrbitingVolleyLauncherColor(c tarang.Color) OrbitingVolleyOption {
	return func(cfg *orbitingVolleyConfig) {
		cfg.launcherColor = c
		cfg.customColor = true
	}
}

// TTE OrbittingVolleyConfig defaults.
const (
	orbitingGradientSteps  = 12
	orbitingLauncherSpeed  = 0.8
	orbitingCharacterSpeed = 1.5
	orbitingVolleySize     = 0.03
	orbitingLaunchDelay    = 1
	orbitingRowScale       = 2
	orbitingLauncherCount  = 4
	orbitingMaxRingsFlight = 2
	// orbitingMinTicks keeps very small canvases animating long enough for a
	// host to observe the volley instead of completing in its first frames.
	orbitingMinTicks = 24
)

var (
	orbitingDefaultStops = [2]tarang.Color{
		tarang.MustHex("#FFA15C"),
		tarang.MustHex("#44D492"),
	}
	orbitingLauncherSymbol = '█'
)

// orbitingPath is a single- or two-waypoint linear path.
type orbitingPath struct {
	active  bool
	count   int
	wps     [2]orbitingCoord
	speed   float64
	ease    func(float64) float64
	startX  float64
	startY  float64
	total   float64
	maxStep int
	step    int

	segN     int
	segStart [2][2]float64
	segEnd   [2][2]float64
	segDist  [2]float64
}

type orbitingCoord struct {
	col, row int
}

type orbitingGlyph struct {
	col, row       int
	exactX, exactY float64
	targetCol      int
	targetRow      int
	final          tarang.Color
	ringID         int

	visible bool
	active  bool
	layer   int
	path    orbitingPath
}

type orbitingLauncher struct {
	col, row       int
	exactX, exactY float64
	color          tarang.Color
	visible        bool
	path           orbitingPath
}

type orbitingRing struct {
	mag  [orbitingLauncherCount][]int
	head [orbitingLauncherCount]int
}

type orbitingVolley struct {
	duration       time.Duration
	gradient       tarang.Gradient
	launcherColor  tarang.Color
	customColor    bool
	customGradient bool
	unstyled       bool

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	glyphs        []orbitingGlyph
	launchers     [orbitingLauncherCount]orbitingLauncher
	rings         []orbitingRing
	ringAt        int
	currentRing   int
	ringActive    []int
	inflight      []int

	delay     int
	complete  bool
	elapsed   time.Duration
	totalTick int
	tick      int
	drawn     bool
	done      bool
}

// OrbitingVolley orbits four launchers around the canvas, firing glyphs
// inward to build the text from the center out.
//
// Launcher paths and ring groupings replay terminaltexteffects' engine, so a
// seeded Tarang run matches TTE tick for tick.
func OrbitingVolley(opts ...OrbitingVolleyOption) tarang.Effect {
	cfg := orbitingVolleyConfig{
		gradient: tarang.NewGradient(orbitingDefaultStops[0], orbitingDefaultStops[1]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &orbitingVolley{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		launcherColor:  cfg.launcherColor,
		customColor:    cfg.customColor && cfg.launcherColor.Set,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
	}
}

// orbitingSpectrum returns the effect's final gradient spectrum.
func (o *orbitingVolley) buildSpectrum() {
	var stops []tarang.Color
	if o.customGradient {
		stops = o.gradient.Stops
	} else {
		stops = orbitingDefaultStops[:]
	}
	o.spectrum = tteBuildSpectrum(o.spectrum[:0], stops, []int{orbitingGradientSteps})
}

// Init lays out the launch rings and launcher paths, then dry-runs the timeline
// so an explicit duration maps its final tick.
func (o *orbitingVolley) Init(target tarang.Target, _ uint64) {
	o.target = target
	o.width, o.height = target.Width, target.Height
	o.totalTick = 0
	o.glyphs = o.glyphs[:0]
	o.rings = o.rings[:0]
	o.ringActive = o.ringActive[:0]
	o.inflight = o.inflight[:0]

	n := len(target.Glyphs)
	if n == 0 || o.width <= 0 || o.height <= 0 {
		o.Reset()
		return
	}

	o.buildSpectrum()

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minX = min(minX, g.X)
		maxX = max(maxX, g.X+int(g.Width)-1)
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}
	textLeft, textRight := minX+1, maxX+1
	textBottom, textTop := o.height-maxY, o.height-minY

	if cap(o.glyphs) < n {
		o.glyphs = make([]orbitingGlyph, n)
	} else {
		o.glyphs = o.glyphs[:n]
		clear(o.glyphs)
	}
	for i, g := range target.Glyphs {
		og := &o.glyphs[i]
		og.col = g.X + 1
		og.row = o.height - g.Y
		og.targetCol, og.targetRow = og.col, og.row
		og.exactX, og.exactY = float64(og.col), float64(og.row)
		if o.unstyled {
			og.final = tarang.Color{}
		} else {
			og.final = o.radialColor(og.col, og.row, textBottom, textTop, textLeft, textRight)
		}
	}

	o.buildRings(textLeft, textRight, textBottom, textTop)

	// Launchers: top-left, top-right, bottom-right, bottom-left.
	coords := [orbitingLauncherCount]orbitingCoord{
		{1, o.height},
		{o.width, o.height},
		{o.width, 1},
		{1, 1},
	}
	for i := range o.launchers {
		o.launchers[i] = orbitingLauncher{
			col:     coords[i].col,
			row:     coords[i].row,
			exactX:  float64(coords[i].col),
			exactY:  float64(coords[i].row),
			visible: true,
		}
		o.launchers[i].color = o.launcherColorAt(coords[i].col, coords[i].row)
	}
	if !o.unstyled {
		o.launchers[0].color = o.spectrum[len(o.spectrum)-1]
	}
	// The main launcher cycles along the top edge.
	o.launchers[0].path = orbitingPath{count: 2, speed: orbitingLauncherSpeed}
	o.launchers[0].path.wps[0] = orbitingCoord{1, o.height}
	o.launchers[0].path.wps[1] = orbitingCoord{o.width, o.height}

	o.Reset()
	for {
		o.advanceTick()
		if o.complete {
			break
		}
	}
	o.totalTick = o.tick
	o.totalTick = max(o.totalTick, orbitingMinTicks)
	o.Reset()
}

// buildRings groups glyphs by terminal-adjusted distance from the text center.
func (o *orbitingVolley) buildRings(textLeft, textRight, textBottom, textTop int) {
	n := len(o.glyphs)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		ga, gb := &o.glyphs[order[a]], &o.glyphs[order[b]]
		if ga.row != gb.row {
			return ga.row < gb.row
		}
		return ga.col < gb.col
	})

	centerCol := (float64(textLeft) + float64(textRight)) / 2
	centerRow := (float64(textBottom) + float64(textTop)) / 2
	radiusOf := func(gi int) int {
		og := &o.glyphs[gi]
		return int(math.Ceil(tteHypot(float64(og.col)-centerCol, (float64(og.row)-centerRow)*orbitingRowScale)))
	}

	byRadius := make(map[int]*orbitingRing)
	radii := make([]int, 0, n)
	for _, gi := range order {
		radius := radiusOf(gi)
		ring, ok := byRadius[radius]
		if !ok {
			ring = &orbitingRing{}
			byRadius[radius] = ring
			radii = append(radii, radius)
		}
		og := &o.glyphs[gi]
		distances := [orbitingLauncherCount]int{
			(o.height - og.row) * orbitingRowScale,
			o.width - og.col,
			(og.row - 1) * orbitingRowScale,
			og.col - 1,
		}
		side := 0
		for s := 1; s < orbitingLauncherCount; s++ {
			if distances[s] < distances[side] ||
				(distances[s] == distances[side] && len(ring.mag[s]) < len(ring.mag[side])) {
				side = s
			}
		}
		ring.mag[side] = append(ring.mag[side], gi)
	}
	sort.Ints(radii)
	for _, radius := range radii {
		o.rings = append(o.rings, *byRadius[radius])
	}
	o.ringActive = make([]int, len(o.rings))
	o.currentRing = -1
}

// radialColor mirrors Gradient.build_coordinate_color_mapping for RADIAL.
func (o *orbitingVolley) radialColor(col, row, bottom, top, left, right int) tarang.Color {
	centerCol := (float64(left) + float64(right)) / 2
	centerRow := (float64(bottom) + float64(top)) / 2
	maxDistance := tteHypot((float64(right)-float64(left))/2, ((float64(top)-float64(bottom))/2)*orbitingRowScale)
	frac := 0.0
	if maxDistance != 0 {
		frac = tteHypot(float64(col)-centerCol, (float64(row)-centerRow)*orbitingRowScale) / maxDistance
	}
	return tteSpectrumAt(o.spectrum, frac)
}

// launcherColorAt returns a launcher's gradient color over the full canvas.
func (o *orbitingVolley) launcherColorAt(col, row int) tarang.Color {
	if o.customColor || o.unstyled {
		return o.launcherColor
	}
	return o.radialColor(col, row, 1, o.height, 1, o.width)
}

// Reset rewinds the animation to its post-build state.
func (o *orbitingVolley) Reset() {
	o.ringAt = 0
	o.currentRing = -1
	o.ringActive = o.ringActive[:0]
	for range o.rings {
		o.ringActive = append(o.ringActive, 0)
	}
	o.inflight = o.inflight[:0]
	for i := range o.rings {
		o.rings[i].head = [orbitingLauncherCount]int{}
	}
	o.delay = 0
	o.complete = false
	o.tick = 0
	o.elapsed = 0
	o.drawn = false
	o.done = len(o.target.Glyphs) == 0

	for i := range o.glyphs {
		og := &o.glyphs[i]
		og.visible = false
		og.active = false
		og.layer = 0
		og.path = orbitingPath{}
		og.exactX, og.exactY = float64(og.col), float64(og.row)
		og.ringID = -1
	}
	for i := range o.launchers {
		l := &o.launchers[i]
		l.visible = true
		l.path.active = false
	}
	o.launchers[0].exactX = float64(o.launchers[0].col)
	o.launchers[0].exactY = float64(o.launchers[0].row)
	o.launchers[0].col = 1
	o.launchers[0].row = o.height
}

// anyMagazine reports whether the current ring still has characters to fire.
func (o *orbitingVolley) anyMagazine() bool {
	if o.currentRing < 0 {
		return false
	}
	ring := &o.rings[o.currentRing]
	for s := range ring.mag {
		if ring.head[s] < len(ring.mag[s]) {
			return true
		}
	}
	return false
}

// loadNextRing advances to the next circular ring.
func (o *orbitingVolley) loadNextRing() {
	o.currentRing = o.ringAt
	o.ringAt++
	ring := &o.rings[o.currentRing]
	ring.head = [orbitingLauncherCount]int{}
	o.ringActive[o.currentRing] = 0
}

// removeInflight drops a ring from the in-flight list once it empties.
func (o *orbitingVolley) removeInflight(ringID int) {
	for k, id := range o.inflight {
		if id == ringID {
			o.inflight = append(o.inflight[:k], o.inflight[k+1:]...)
			return
		}
	}
}

// activateGlyph starts a glyph's landing path from the launcher cell.
func (o *orbitingVolley) activateGlyph(og *orbitingGlyph, from orbitingCoord) {
	og.path = orbitingPath{count: 1, speed: orbitingCharacterSpeed, ease: swarmOutSine}
	og.path.wps[0] = orbitingCoord{og.targetCol, og.targetRow}
	og.path.activate(float64(from.col), float64(from.row))
	og.layer = 1
}

// activate starts a path from an exact position.
func (p *orbitingPath) activate(fromX, fromY float64) {
	p.step = 0
	p.startX, p.startY = fromX, fromY
	p.segN = p.count
	for k := 0; k < p.count; k++ {
		if k == 0 {
			p.segStart[k] = [2]float64{fromX, fromY}
		} else {
			p.segStart[k] = [2]float64{float64(p.wps[k-1].col), float64(p.wps[k-1].row)}
		}
		p.segEnd[k] = [2]float64{float64(p.wps[k].col), float64(p.wps[k].row)}
		dx := p.segEnd[k][0] - p.segStart[k][0]
		dy := p.segEnd[k][1] - p.segStart[k][1]
		p.segDist[k] = tteHypot(dx, dy*orbitingRowScale)
	}
	total := 0.0
	for k := 0; k < p.segN; k++ {
		total += p.segDist[k]
	}
	p.total = total
	p.maxStep = int(math.RoundToEven(total / p.speed))
	p.active = true
}

// stepOnce advances one tick and reports whether the path completed.
func (p *orbitingPath) stepOnce() (x, y float64, completed bool) {
	if p.maxStep == 0 || p.step >= p.maxStep || p.total == 0 {
		last := p.wps[p.count-1]
		return float64(last.col), float64(last.row), p.step == p.maxStep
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
func (p *orbitingPath) point(k int, dist, d float64) (x, y float64, completed bool) {
	t := 0.0
	if d != 0 {
		t = dist / d
		if p.ease == nil && t > 1 {
			t = 1
		}
	}
	u := 1 - t
	return float64(u*p.segStart[k][0]) + float64(t*p.segEnd[k][0]),
		float64(u*p.segStart[k][1]) + float64(t*p.segEnd[k][1]),
		p.step == p.maxStep
}

// advanceTick runs one terminaltexteffects frame.
func (o *orbitingVolley) advanceTick() {
	o.tick++
	if o.totalTick > 0 && o.tick >= o.totalTick {
		o.done = true
	}

	active := o.ringAt < len(o.rings) || o.anyMagazine() || len(o.inflight) > 0
	if !active {
		if !o.complete {
			o.complete = true
			for i := range o.launchers {
				o.launchers[i].visible = false
			}
		}
		return
	}

	if o.ringAt < len(o.rings) && !o.anyMagazine() && len(o.inflight) < orbitingMaxRingsFlight {
		o.loadNextRing()
	}
	main := &o.launchers[0]
	if !main.path.active {
		main.col, main.row = 1, o.height
		main.exactX, main.exactY = float64(main.col), float64(main.row)
		main.path.activate(main.exactX, main.exactY)
	}
	main.color = o.launcherColorAt(main.col, main.row)
	o.positionLaunchers(main)

	if o.delay == 0 {
		count := max(int((orbitingVolleySize*float64(len(o.glyphs)))/orbitingLauncherCount), 1)
		for s := range o.launchers {
			for range count {
				gi, ok := o.fire(s)
				if !ok {
					break
				}
				og := &o.glyphs[gi]
				o.activateGlyph(og, orbitingCoord{o.launchers[s].col, o.launchers[s].row})
				og.visible = true
				if !og.active {
					og.active = true
				}
				ring := o.currentRing
				og.ringID = ring
				if o.ringActive[ring] == 0 {
					o.inflight = append(o.inflight, ring)
				}
				o.ringActive[ring]++
			}
		}
		o.delay = orbitingLaunchDelay
	} else {
		o.delay--
	}

	// Update: the main launcher and every in-flight glyph.
	if main.path.active {
		x, y, completed := main.path.stepOnce()
		main.col = int(math.RoundToEven(x))
		main.row = int(math.RoundToEven(y))
		main.exactX, main.exactY = x, y
		if completed {
			main.path.active = false
		}
	}
	for i := range o.glyphs {
		og := &o.glyphs[i]
		if !og.active {
			continue
		}
		x, y, completed := og.path.stepOnce()
		og.col = int(math.RoundToEven(x))
		og.row = int(math.RoundToEven(y))
		og.exactX, og.exactY = x, y
		if completed {
			og.path.active = false
			og.layer = 0
			ring := og.ringID
			if ring >= 0 && o.ringActive[ring] > 0 {
				o.ringActive[ring]--
				if o.ringActive[ring] == 0 {
					o.removeInflight(ring)
				}
			}
		}
		if !og.path.active {
			og.active = false
		}
	}
}

// fire pops the next glyph for one launcher side.
func (o *orbitingVolley) fire(side int) (int, bool) {
	if o.currentRing < 0 {
		return 0, false
	}
	ring := &o.rings[o.currentRing]
	if ring.head[side] >= len(ring.mag[side]) {
		return 0, false
	}
	gi := ring.mag[side][ring.head[side]]
	ring.head[side]++
	return gi, true
}

// positionLaunchers places the three follower launchers along the edges.
func (o *orbitingVolley) positionLaunchers(main *orbitingLauncher) {
	progress := float64(main.col) / float64(o.width)
	for i := 1; i < len(o.launchers); i++ {
		l := &o.launchers[i]
		switch i {
		case 1: // top-right
			row := o.height - int(float64(o.height)*progress)
			l.col, l.row = o.width, max(1, row)
		case 2: // bottom-right
			col := o.width - int(float64(o.width)*progress)
			l.col, l.row = max(1, col), 1
		case 3: // bottom-left
			row := 1 + int(float64(o.height)*progress)
			l.col, l.row = 1, min(o.height, row)
		}
		l.exactX, l.exactY = float64(l.col), float64(l.row)
		l.color = o.launcherColorAt(l.col, l.row)
	}
}

// Step advances the volley by dt and draws the current frame.
func (o *orbitingVolley) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(o.target.Glyphs) == 0 {
		if o.drawn {
			return false, true
		}
		dst.Clear(tarang.Style{})
		o.drawn = true
		o.complete = true
		o.done = true
		return true, true
	}
	if o.done && o.drawn {
		return false, true
	}
	if dt > 0 {
		o.elapsed += dt
	}
	targetTick := o.targetTick()

	if !o.drawn {
		if o.duration > 0 && o.totalTick <= 1 {
			if o.elapsed < o.duration {
				o.drawn = true
				o.render(dst)
				return true, false
			}
			o.advanceTick()
			o.drawn = true
			o.done = true
			o.render(dst)
			return true, true
		}
		o.advanceTick()
		o.drawn = true
		for o.tick < targetTick && !o.done {
			o.advanceTick()
		}
		o.render(dst)
		return true, o.done
	}
	if o.duration > 0 && o.totalTick <= 1 {
		if o.elapsed < o.duration {
			return false, false
		}
		o.done = true
		o.render(dst)
		return true, true
	}
	if targetTick <= o.tick {
		return false, false
	}
	for o.tick < targetTick && !o.done {
		o.advanceTick()
	}
	o.render(dst)
	return true, o.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (o *orbitingVolley) targetTick() int {
	if o.duration > 0 {
		return tteScaleTargetTick(o.elapsed, o.duration, o.totalTick) + 1
	}
	return tteScaleTargetTick(o.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints settled glyphs, moving glyphs, then the launchers.
func (o *orbitingVolley) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for layer := range 2 {
		for i := range o.glyphs {
			og := &o.glyphs[i]
			if !og.visible || og.layer != layer {
				continue
			}
			x, y := og.col-1, o.height-og.row
			if x < 0 || x >= o.width || y < 0 || y >= o.height {
				continue
			}
			dst.SetGlyph(x, y, o.target.Glyphs[i], tarang.Style{FG: og.final})
		}
	}
	for i := range o.launchers {
		l := &o.launchers[i]
		if !l.visible {
			continue
		}
		x, y := l.col-1, o.height-l.row
		if x < 0 || x >= o.width || y < 0 || y >= o.height {
			continue
		}
		dst.SetRune(x, y, orbitingLauncherSymbol, tarang.Style{FG: l.color})
	}
}
