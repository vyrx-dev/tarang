package effects

import (
	"math"
	"slices"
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
	custom   bool
}

// WithPourDuration scales the pour animation to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithPourDuration(d time.Duration) PourOption {
	return func(c *pourConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithPourDirection sets the edge glyphs pour from and the sweep order.
//
// TopToBottom pours down from the top edge, BottomToTop pours up from the
// bottom edge, RightToLeft pours left from the right edge, and LeftToRight
// pours right from the left edge. Diagonal is a Tarang-only direction that
// pours in from the top-left corner.
func WithPourDirection(dir Direction) PourOption {
	return func(c *pourConfig) {
		c.dir = dir
	}
}

// WithPourEase sets the easing curve applied to each glyph's travel.
//
// A nil function is ignored, keeping terminaltexteffects' in_quad default.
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
		c.custom = true
	}
}

// TTE PourConfig defaults.
const (
	pourGradientSteps   = 12
	pourTransitionSteps = 12
	pourFramesPerStep   = 6
	pourSceneTicks      = (pourTransitionSteps + 1) * pourFramesPerStep
	pourSpeed           = 2
	pourGap             = 1
	pourSpeedMin        = 0.4
	pourSpeedMax        = 0.6
)

var pourDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

var pourStartColor = tarang.MustHex("#ffffff")

// Pour sends glyphs from one edge of the canvas in terminaltexteffects'
// back-and-forth sweep, tinting each from white into its final gradient color.
//
// Group order, per-glyph speeds, and the seeded Mersenne Twister stream replay
// terminaltexteffects' Pour effect, so a seeded Tarang run matches TTE tick
// for tick.
func Pour(opts ...PourOption) tarang.Effect {
	cfg := pourConfig{
		dir:      TopToBottom,
		easeFn:   ease.InQuad,
		gradient: tarang.NewGradient(pourDefaultStops[0], pourDefaultStops[1], pourDefaultStops[2]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &pour{
		duration:       cfg.duration,
		dir:            cfg.dir,
		easeFn:         cfg.easeFn,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
	}
}

type pour struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool

	target             tarang.Target
	width, height      int
	spectrum           []tarang.Color
	final              []tarang.Color
	startCol, startRow []float64
	targetCol          []int
	targetRow          []int
	dist               []float64
	maxSteps           []int
	releaseOrder       []int
	releaseTick        []int
	groups             [][]int

	released    []bool
	active      []bool
	pathDone    []bool
	step        []int
	sceneTick   []int
	posCol      []int
	posRow      []int
	releaseAt   int
	activeCount int

	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' build RNG for every glyph speed and start
// cell, then dry-runs the timeline so an explicit duration maps its last tick.
func (p *pour) Init(target tarang.Target, seed uint64) {
	p.target = target
	p.width, p.height = target.Width, target.Height
	p.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || p.width <= 0 || p.height <= 0 {
		p.Reset()
		return
	}

	var stops []tarang.Color
	if p.customGradient {
		stops = p.gradient.Stops
	} else {
		stops = pourDefaultStops[:]
	}
	p.spectrum = tteBuildSpectrum(p.spectrum[:0], stops, []int{pourGradientSteps})

	minY := target.Glyphs[0].Y
	maxY := target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}

	p.final = resizeColors(p.final, n)
	p.startCol = resizeFloats(p.startCol, n)
	p.startRow = resizeFloats(p.startRow, n)
	p.targetCol = resizeInts(p.targetCol, n)
	p.targetRow = resizeInts(p.targetRow, n)
	p.dist = resizeFloats(p.dist, n)
	p.maxSteps = resizeInts(p.maxSteps, n)
	p.released = resizeBools(p.released, n)
	p.active = resizeBools(p.active, n)
	p.pathDone = resizeBools(p.pathDone, n)
	p.step = resizeInts(p.step, n)
	p.sceneTick = resizeInts(p.sceneTick, n)
	p.posCol = resizeInts(p.posCol, n)
	p.posRow = resizeInts(p.posRow, n)

	for i, g := range target.Glyphs {
		p.targetCol[i] = g.X + 1
		p.targetRow[i] = p.height - g.Y
		if p.unstyled {
			// An empty gradient has no color in any direction; the shared helper
			// keeps its generic direction parameter exercised without affecting
			// the zero value.
			p.final[i] = finalColor(p.gradient, g.X, g.Y, p.width, p.height, p.dir)
		} else {
			p.final[i] = tteVerticalColor(p.spectrum, g.Y, minY, maxY)
		}
	}

	p.buildGroups()

	rng := newTTEPythonRand(seed)
	minSpeed, maxSpeed := float64(pourSpeedMin), float64(pourSpeedMax)
	for _, group := range p.groups {
		for _, gi := range group {
			speed := minSpeed + float64((maxSpeed-minSpeed)*rng.float64())
			p.startCol[gi], p.startRow[gi] = p.pourStart(gi)
			dist := tteHypot(
				float64(p.targetCol[gi]-int(p.startCol[gi])),
				float64((p.targetRow[gi]-int(p.startRow[gi]))*2),
			)
			p.dist[gi] = dist
			p.maxSteps[gi] = int(math.RoundToEven(dist / speed))
		}
	}

	// terminaltexteffects reverses odd groups when queuing them for release;
	// the RNG above was consumed in the original group order.
	for i := 1; i < len(p.groups); i += 2 {
		slices.Reverse(p.groups[i])
	}
	p.buildSchedule()

	p.Reset()
	for {
		p.advanceTick()
		if p.releaseAt >= n && p.activeCount == 0 {
			break
		}
	}
	p.totalTick = p.tick
	p.Reset()
}

// buildGroups collects glyph indices into terminaltexteffects' rows (bottom to
// top for a downward pour) or columns, each in reading order inside the group.
func (p *pour) buildGroups() {
	n := len(p.target.Glyphs)
	p.groups = p.groups[:0]
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	// terminaltexteffects sorts characters by (row, column): a row is bottom-up,
	// so descending frame Y is ascending TTE row.
	slices.SortStableFunc(order, func(a, b int) int {
		ga, gb := p.target.Glyphs[a], p.target.Glyphs[b]
		switch {
		case ga.Y != gb.Y:
			if ga.Y > gb.Y {
				return -1
			}
			return 1
		case ga.X < gb.X:
			return -1
		case ga.X > gb.X:
			return 1
		default:
			return 0
		}
	})

	if p.dir == LeftToRight || p.dir == RightToLeft {
		byColumn := make(map[int][]int, p.width)
		columns := make([]int, 0, p.width)
		for _, gi := range order {
			x := p.target.Glyphs[gi].X
			if _, ok := byColumn[x]; !ok {
				columns = append(columns, x)
			}
			byColumn[x] = append(byColumn[x], gi)
		}
		slices.Sort(columns)
		if p.dir == LeftToRight {
			slices.Reverse(columns)
		}
		for _, x := range columns {
			p.groups = append(p.groups, byColumn[x])
		}
		return
	}

	for start := 0; start < n; {
		y := p.target.Glyphs[order[start]].Y
		end := start + 1
		for end < n && p.target.Glyphs[order[end]].Y == y {
			end++
		}
		p.groups = append(p.groups, order[start:end])
		start = end
	}
	if p.dir == BottomToTop {
		slices.Reverse(p.groups)
	}
}

// pourStart returns the canvas-edge coordinate a glyph pours from.
func (p *pour) pourStart(gi int) (float64, float64) {
	g := p.target.Glyphs[gi]
	switch p.dir {
	case BottomToTop:
		return float64(g.X + 1), 1
	case RightToLeft:
		return float64(p.width), float64(p.height - g.Y)
	case LeftToRight:
		return 1, float64(p.height - g.Y)
	case Diagonal:
		return float64(g.X + 1 - p.width), float64(p.height - g.Y + p.height)
	default:
		return float64(g.X + 1), float64(p.height)
	}
}

// buildSchedule replays the pour_speed/gap release cadence, recording the tick
// each character appears so Step can release them without per-frame bookkeeping.
func (p *pour) buildSchedule() {
	p.releaseOrder = p.releaseOrder[:0]
	p.releaseTick = p.releaseTick[:0]
	tick := 0
	gap := 0
	for _, group := range p.groups {
		pos := 0
		for pos < len(group) {
			tick++
			if gap == 0 {
				for range pourSpeed {
					if pos >= len(group) {
						break
					}
					p.releaseOrder = append(p.releaseOrder, group[pos])
					p.releaseTick = append(p.releaseTick, tick)
					pos++
				}
				gap = pourGap
			} else {
				gap--
			}
		}
	}
}

// Reset rewinds the pour, keeping the built target and timing.
func (p *pour) Reset() {
	p.releaseAt = 0
	p.activeCount = 0
	p.tick = 0
	p.elapsed = 0
	p.drawnInitial = false
	p.done = len(p.target.Glyphs) == 0
	for i := range p.released {
		p.released[i] = false
		p.active[i] = false
		p.pathDone[i] = false
		p.step[i] = 0
		p.sceneTick[i] = 0
		p.posCol[i] = int(p.startCol[i])
		p.posRow[i] = int(p.startRow[i])
	}
}

// advanceTick runs one terminaltexteffects frame: release the scheduled glyphs,
// then step motion and the color scene for every active glyph.
func (p *pour) advanceTick() {
	p.tick++
	if p.totalTick > 0 && p.tick >= p.totalTick {
		p.done = true
	}

	n := len(p.releaseOrder)
	for p.releaseAt < n && p.releaseTick[p.releaseAt] == p.tick {
		gi := p.releaseOrder[p.releaseAt]
		p.releaseAt++
		p.released[gi] = true
		p.active[gi] = true
		p.activeCount++
		p.pathDone[gi] = false
		p.step[gi] = 0
		p.sceneTick[gi] = 0
	}

	for i := range p.target.Glyphs {
		if !p.active[i] {
			continue
		}
		if !p.pathDone[i] {
			ms := p.maxSteps[i]
			if ms == 0 {
				p.pathDone[i] = true
				p.posCol[i] = p.targetCol[i]
				p.posRow[i] = p.targetRow[i]
			} else {
				p.step[i]++
				p.posCol[i], p.posRow[i] = p.pourPosition(i, p.step[i], ms)
				if p.step[i] >= ms {
					p.pathDone[i] = true
				}
			}
		}
		if p.sceneTick[i] < pourSceneTicks {
			p.sceneTick[i]++
		}
		if p.pathDone[i] && p.sceneTick[i] >= pourSceneTicks {
			p.active[i] = false
			p.activeCount--
		}
	}
}

// pourPosition returns the rounded cell at one eased step of a glyph's path.
//
// Every multiply that feeds rounding is wrapped in a float64 conversion so the
// arm64 compiler cannot contract it into an FMA and diverge from amd64/CPython.
func (p *pour) pourPosition(gi, step, maxSteps int) (int, int) {
	dist := p.dist[gi]
	factor := p.easeFn(float64(step) / float64(maxSteps))
	travel := float64(factor * dist)
	f := travel / dist
	u := 1 - f
	targetCol := float64(p.targetCol[gi])
	targetRow := float64(p.targetRow[gi])
	col := int(math.RoundToEven(float64(u*p.startCol[gi]) + float64(f*targetCol)))
	row := int(math.RoundToEven(float64(u*p.startRow[gi]) + float64(f*targetRow)))
	return col, row
}

// Step advances the pour by dt and draws the current frame.
func (p *pour) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(p.target.Glyphs) == 0 {
		if p.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		p.drawnInitial = true
		p.done = true
		return true, true
	}

	if p.done && p.drawnInitial {
		return false, true
	}

	if dt > 0 {
		p.elapsed += dt
	}
	targetTick := p.targetTick()

	if !p.drawnInitial {
		p.advanceTick()
		p.drawnInitial = true
		for p.tick < targetTick && !p.done {
			p.advanceTick()
		}
		p.render(dst)
		return true, p.done
	}

	if targetTick <= p.tick {
		return false, false
	}
	for p.tick < targetTick && !p.done {
		p.advanceTick()
	}
	p.render(dst)
	return true, p.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (p *pour) targetTick() int {
	if p.duration > 0 {
		return tteScaleTargetTick(p.elapsed, p.duration, p.totalTick) + 1
	}
	return tteScaleTargetTick(p.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints released glyphs in terminaltexteffects' character-id order.
func (p *pour) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range p.target.Glyphs {
		if !p.released[i] {
			continue
		}
		x := p.posCol[i] - 1
		y := p.height - p.posRow[i]
		if x < 0 || x >= p.width || y < 0 || y >= p.height {
			continue
		}
		style := tarang.Style{}
		if !p.unstyled {
			index := 0
			if p.sceneTick[i] > 0 {
				index = (p.sceneTick[i] - 1) / pourFramesPerStep
			}
			index = min(max(index, 0), pourTransitionSteps)
			style.FG = tteLerpColor(pourStartColor, p.final[i], float64(index)/float64(pourTransitionSteps))
		}
		dst.SetGlyph(x, y, p.target.Glyphs[i], style)
	}
}

// tteVerticalColor returns the spectrum color for a glyph at frame row y using
// terminaltexteffects' vertical (row-only) coordinate mapping.
func tteVerticalColor(spectrum []tarang.Color, y, minY, maxY int) tarang.Color {
	frac := 0.0
	if maxY > minY {
		frac = float64(maxY-y) / float64(maxY-minY)
	}
	return tteSpectrumAt(spectrum, frac)
}
