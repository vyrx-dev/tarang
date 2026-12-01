package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BinaryPathOption configures a [BinaryPath] effect.
type BinaryPathOption func(*binaryPathConfig)

type binaryPathConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	bitColors []tarang.Color
	custom    bool
}

// WithBinaryPathDuration scales the bit streams to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithBinaryPathDuration(d time.Duration) BinaryPathOption {
	return func(c *binaryPathConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBinaryPathGradient sets the color ramp arrived glyphs settle into.
//
// An empty gradient renders arrived glyphs unstyled.
func WithBinaryPathGradient(g tarang.Gradient) BinaryPathOption {
	return func(c *binaryPathConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithBinaryPathBitColor sets the color of the traveling 0/1 bit streams.
//
// When unset, bits draw terminaltexteffects' four seeded binary colors.
func WithBinaryPathBitColor(c tarang.Color) BinaryPathOption {
	return func(cfg *binaryPathConfig) {
		cfg.bitColors = []tarang.Color{c}
	}
}

// TTE BinaryPathConfig defaults.
const (
	binaryGradientSteps   = 12
	binaryMovementSpeed   = 1.0
	binaryActiveFraction  = 0.08
	binaryCollapseSteps   = 7
	binaryBrightenSteps   = 10
	binaryCollapseTicks   = 3
	binaryBrightenTicks   = 2
	binaryCollapseFrameNo = 8
	binaryBrightenFrameNo = 11
	binaryCollapseDur     = binaryCollapseFrameNo * binaryCollapseTicks
	binaryBrightenDur     = binaryBrightenFrameNo * binaryBrightenTicks
	binaryMaxColumnStep   = 4
)

var binaryPathDefaultStops = [2]tarang.Color{
	tarang.MustHex("#00d500"),
	tarang.MustHex("#007500"),
}

var binaryPathDefaultColors = [4]tarang.Color{
	tarang.MustHex("#044E29"),
	tarang.MustHex("#157e38"),
	tarang.MustHex("#45bf55"),
	tarang.MustHex("#95ed87"),
}

var binaryPathWhite = tarang.MustHex("#ffffff")

// BinaryPath sends streams of 0/1 bits along right-angle Manhattan paths from
// outside the canvas into each glyph, which then collapses and brightens into
// its final gradient color.
//
// Paths, stream colors, activation order, and the diagonal brighten wipe
// replay terminaltexteffects' seeded Mersenne Twister stream, so a seeded
// Tarang run matches TTE tick for tick.
func BinaryPath(opts ...BinaryPathOption) tarang.Effect {
	cfg := binaryPathConfig{
		gradient:  tarang.NewGradient(binaryPathDefaultStops[0], binaryPathDefaultStops[1]),
		bitColors: binaryPathDefaultColors[:],
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	unstyled := cfg.custom && len(cfg.gradient.Stops) == 0
	return &binaryPath{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       unstyled,
		bitColors:      cfg.bitColors,
	}
}

type binaryPathCoord struct{ col, row int }

type binaryPathSeg struct {
	startCol, startRow int
	endCol, endRow     int
	dist               float64
}

type binaryPathPath struct {
	startCol, startRow int
	wps                []binaryPathCoord
	segs               []binaryPathSeg
	total              float64
	maxSteps           int
}

// Scene states for the source glyph.
const (
	binarySrcHidden = iota
	binarySrcCollapse
	binarySrcCollapsed
	binarySrcBrighten
	binarySrcFinal
)

type binaryPathBit struct {
	step    int
	col     int
	row     int
	popped  bool
	visible bool
	active  bool
}

type binaryPath struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool
	bitColors      []tarang.Color

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	finalColor    []tarang.Color
	dimColor      []tarang.Color

	paths     []binaryPathPath
	bits      []binaryPathBit
	bitStart  []int
	bitCount  []int
	bitColor  []tarang.Color
	bitSymbol []rune

	srcState   []uint8
	srcTick    []int
	srcVisible []bool
	srcActive  []bool

	pendingOrder []int
	pending      []int
	activeReps   []int
	repFinished  []bool
	poppedBits   []int

	wipeGroups [][]int
	wipeAt     int

	maxActive   int
	phase       int
	activeCount int

	rng      ttePythonRand
	rngStart ttePythonRand

	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

const (
	binaryPhaseTravel = iota
	binaryPhaseWipe
)

// Init replays terminaltexteffects' build stream to create every glyph's path
// and bit stream, then dry-runs the timeline so an explicit duration maps its
// last frame.
func (b *binaryPath) Init(target tarang.Target, seed uint64) {
	b.target = target
	b.width, b.height = target.Width, target.Height
	b.totalTick = 0
	n := len(target.Glyphs)
	if n == 0 || b.width <= 0 || b.height <= 0 {
		b.Reset()
		return
	}

	var stops []tarang.Color
	if b.customGradient {
		stops = b.gradient.Stops
	} else {
		stops = binaryPathDefaultStops[:]
	}
	b.spectrum = tteBuildSpectrum(b.spectrum[:0], stops, []int{binaryGradientSteps})

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minX = min(minX, g.X)
		maxX = max(maxX, g.X+int(g.Width))
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}

	b.finalColor = resizeColors(b.finalColor, n)
	b.dimColor = resizeColors(b.dimColor, n)
	for i, g := range target.Glyphs {
		if b.unstyled {
			b.finalColor[i] = tarang.Color{}
		} else {
			b.finalColor[i] = tteRadialColor(b.spectrum, g.X, g.Y, b.height, minX, maxX, minY, maxY)
		}
		b.dimColor[i] = tteAdjustBrightness(b.finalColor[i], 0.5)
	}
	b.buildWipeGroups()
	b.allocateStreams()

	rng := newTTEPythonRand(seed)
	for i, g := range target.Glyphs {
		b.buildPath(i, g, &rng)
		start := b.bitStart[i]
		count := b.bitCount[i]
		for j := range count {
			b.bitColor[start+j] = b.bitColors[rng.below(len(b.bitColors))]
			b.bitSymbol[start+j] = binaryPathBitSymbol(g, j)
		}
	}

	b.pendingOrder = b.pendingOrder[:0]
	for i := range n {
		b.pendingOrder = append(b.pendingOrder, i)
	}
	b.maxActive = max(1, int(binaryActiveFraction*float64(n)))
	b.rngStart = rng
	b.Reset()

	for b.phase != binaryPhaseWipe || b.wipeAt < len(b.wipeGroups) || b.activeCount != 0 {
		b.advanceTick()
	}
	b.totalTick = b.tick + 1
	b.Reset()
}

// allocateStreams sizes every per-glyph and per-bit slice for n glyphs.
func (b *binaryPath) allocateStreams() {
	n := len(b.target.Glyphs)
	if cap(b.paths) < n {
		b.paths = make([]binaryPathPath, n)
	} else {
		b.paths = b.paths[:n]
	}
	b.bitStart = resizeInts(b.bitStart, n)
	b.bitCount = resizeInts(b.bitCount, n)
	b.srcState = make([]uint8, n)
	b.srcTick = resizeInts(b.srcTick, n)
	b.srcVisible = resizeBools(b.srcVisible, n)
	b.srcActive = resizeBools(b.srcActive, n)
	b.repFinished = resizeBools(b.repFinished, n)
	b.poppedBits = resizeInts(b.poppedBits, n)

	total := 0
	for i, g := range b.target.Glyphs {
		b.bitStart[i] = total
		count := binaryPathBitCount(g)
		b.bitCount[i] = count
		total += count
	}
	if cap(b.bits) < total {
		b.bits = make([]binaryPathBit, total)
	} else {
		b.bits = b.bits[:total]
	}
	if cap(b.bitColor) < total {
		b.bitColor = make([]tarang.Color, total)
	} else {
		b.bitColor = b.bitColor[:total]
	}
	if cap(b.bitSymbol) < total {
		b.bitSymbol = make([]rune, total)
	} else {
		b.bitSymbol = b.bitSymbol[:total]
	}
	if cap(b.pending) < n {
		b.pending = make([]int, n)
	} else {
		b.pending = b.pending[:n]
	}
	if cap(b.activeReps) < n {
		b.activeReps = make([]int, 0, n)
	} else {
		b.activeReps = b.activeReps[:0]
	}
}

// buildPath draws one glyph's entry coordinate, right-angle waypoints, and
// path measurements from the seeded stream.
func (b *binaryPath) buildPath(i int, g tarang.Glyph, rng *ttePythonRand) {
	startCol, startRow := b.randomOutside(rng)
	lastCol, lastRow := startCol, startRow
	orientation := rng.below(2)
	targetCol, targetRow := g.X+1, b.height-g.Y

	p := &b.paths[i]
	p.startCol, p.startRow = startCol, startRow
	p.wps = p.wps[:0]
	for lastCol != targetCol || lastRow != targetRow {
		colDir := binarySign(targetCol - lastCol)
		rowDir := binarySign(targetRow - lastRow)
		maxCol := absInt(targetCol - lastCol)
		maxRow := absInt(targetRow - lastRow)
		switch {
		case orientation == 0 && maxRow > 0:
			limit := min(maxRow, max(10, b.width*2/10))
			step := 1 + rng.below(limit)
			lastRow += step * rowDir
			orientation = 1
		case orientation == 1 && maxCol > 0:
			limit := min(maxCol, binaryMaxColumnStep)
			step := 1 + rng.below(limit)
			lastCol += step * colDir
			orientation = 0
		default:
			lastCol, lastRow = targetCol, targetRow
		}
		p.wps = append(p.wps, binaryPathCoord{col: lastCol, row: lastRow})
	}

	p.segs = p.segs[:0]
	p.total = 0
	prevCol, prevRow := startCol, startRow
	for _, wp := range p.wps {
		dist := tteHypot(float64(wp.col-prevCol), float64((wp.row-prevRow)*2))
		p.segs = append(p.segs, binaryPathSeg{
			startCol: prevCol, startRow: prevRow,
			endCol: wp.col, endRow: wp.row,
			dist: dist,
		})
		p.total += dist
		prevCol, prevRow = wp.col, wp.row
	}
	p.maxSteps = int(math.RoundToEven(p.total / binaryMovementSpeed))
}

// randomOutside mirrors Canvas.random_coord(outside_scope=True).
func (b *binaryPath) randomOutside(rng *ttePythonRand) (int, int) {
	aboveCol := 1 + rng.below(b.width)
	belowCol := 1 + rng.below(b.width)
	leftRow := 1 + rng.below(b.height)
	rightRow := 1 + rng.below(b.height)
	switch rng.below(4) {
	case 0:
		return aboveCol, b.height + 1
	case 1:
		return belowCol, 0
	case 2:
		return 0, leftRow
	default:
		return b.width + 1, rightRow
	}
}

// buildWipeGroups mirrors get_characters_grouped(DIAGONAL_TOP_RIGHT_TO_BOTTOM_LEFT).
func (b *binaryPath) buildWipeGroups() {
	n := len(b.target.Glyphs)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	// TTE sorts by (row, column); row is bottom-up, so top rows sort first.
	stableSortBy(order, func(a, c int) bool {
		ga, gc := b.target.Glyphs[a], b.target.Glyphs[c]
		if ga.Y != gc.Y {
			return ga.Y > gc.Y
		}
		return ga.X < gc.X
	})
	b.wipeGroups = b.wipeGroups[:0]
	// Diagonal index is row+column, ordered from top-right to bottom-left.
	seen := make(map[int]int)
	for _, gi := range order {
		sum := (b.height - b.target.Glyphs[gi].Y) + b.target.Glyphs[gi].X + 1
		idx, ok := seen[sum]
		if !ok {
			idx = len(b.wipeGroups)
			seen[sum] = idx
			b.wipeGroups = append(b.wipeGroups, nil)
		}
		b.wipeGroups[idx] = append(b.wipeGroups[idx], gi)
	}
	// Groups are created in descending diagonal order thanks to the sort above
	// only when each diagonal's first cell appears in order; sort explicitly.
	for i := 1; i < len(b.wipeGroups); i++ {
		v := b.wipeGroups[i]
		key := binaryDiagonal(b, v[0])
		j := i - 1
		for j >= 0 && binaryDiagonal(b, b.wipeGroups[j][0]) < key {
			b.wipeGroups[j+1] = b.wipeGroups[j]
			j--
		}
		b.wipeGroups[j+1] = v
	}
}

func binaryDiagonal(b *binaryPath, gi int) int {
	g := b.target.Glyphs[gi]
	return (b.height - g.Y) + g.X + 1
}

// Reset rewinds the streams, keeping the target and precomputed paths.
func (b *binaryPath) Reset() {
	b.rng = b.rngStart
	b.phase = binaryPhaseTravel
	b.wipeAt = 0
	b.activeCount = 0
	b.tick = 0
	b.elapsed = 0
	b.drawnInitial = false
	b.done = len(b.target.Glyphs) == 0
	b.activeReps = b.activeReps[:0]
	b.pending = b.pending[:len(b.pendingOrder)]
	copy(b.pending, b.pendingOrder)
	for i := range b.bits {
		b.bits[i] = binaryPathBit{}
	}
	for i := range b.target.Glyphs {
		b.poppedBits[i] = 0
		b.repFinished[i] = false
		b.srcState[i] = binarySrcHidden
		b.srcTick[i] = 0
		b.srcVisible[i] = false
		b.srcActive[i] = false
	}
}

// Step advances the streams by dt and draws the current frame.
func (b *binaryPath) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.drawnInitial = true
		b.done = true
		return true, true
	}
	if b.done && b.drawnInitial {
		return false, true
	}
	if dt > 0 {
		b.elapsed += dt
	}
	if b.duration > 0 && b.totalTick <= 1 {
		changed := false
		if !b.drawnInitial {
			b.drawnInitial = true
			if b.totalTick == 1 {
				b.advanceTick()
			}
			changed = true
		}
		if b.elapsed >= b.duration {
			b.done = true
			b.render(dst)
			return changed, true
		}
		if changed {
			b.render(dst)
		}
		return changed, false
	}
	targetTick := b.targetTick()
	if targetTick <= b.tick && b.drawnInitial {
		return false, false
	}
	if !b.drawnInitial {
		b.drawnInitial = true
	}
	for b.tick < targetTick && b.tick < b.totalTick {
		b.advanceTick()
	}
	if b.tick >= b.totalTick {
		b.done = true
	}
	b.render(dst)
	return true, b.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (b *binaryPath) targetTick() int {
	if b.duration > 0 {
		return tteScaleTargetTick(b.elapsed, b.duration, b.totalTick) + 1
	}
	return tteScaleTargetTick(b.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick produces one terminaltexteffects frame.
func (b *binaryPath) advanceTick() {
	b.tick++
	if b.phase == binaryPhaseWipe && b.wipeAt >= len(b.wipeGroups) && b.activeCount == 0 {
		return
	}

	if b.phase == binaryPhaseTravel {
		for len(b.activeReps) < b.maxActive && len(b.pending) > 0 {
			j := b.rng.below(len(b.pending))
			rid := b.pending[j]
			copy(b.pending[j:], b.pending[j+1:])
			b.pending = b.pending[:len(b.pending)-1]
			b.activeReps = append(b.activeReps, rid)
		}
		if len(b.activeReps) > 0 {
			for _, rid := range b.activeReps {
				if b.poppedBits[rid] < b.bitCount[rid] {
					b.popBit(rid)
				} else if b.travelComplete(rid) {
					b.deactivateRep(rid)
				}
			}
			b.activeReps = compactReps(b.activeReps, b.repFinished)
		}
		if b.activeCount == 0 {
			b.phase = binaryPhaseWipe
		}
	}

	if b.phase == binaryPhaseWipe {
		for range 2 {
			if b.wipeAt < len(b.wipeGroups) {
				group := b.wipeGroups[b.wipeAt]
				b.wipeAt++
				for _, gi := range group {
					b.srcState[gi] = binarySrcBrighten
					b.srcTick[gi] = 0
					b.srcVisible[gi] = true
					b.addSourceActive(gi)
				}
			} else {
				b.wipeAt = len(b.wipeGroups)
			}
		}
	}

	b.update()
}

// popBit activates the next bit of a representation at the path start.
func (b *binaryPath) popBit(rid int) {
	j := b.poppedBits[rid]
	b.poppedBits[rid]++
	idx := b.bitStart[rid] + j
	bit := &b.bits[idx]
	bit.popped = true
	bit.visible = true
	bit.active = true
	bit.step = 0
	bit.col = b.paths[rid].startCol
	bit.row = b.paths[rid].startRow
	b.activeCount++
}

// travelComplete reports whether every popped bit has reached the glyph.
func (b *binaryPath) travelComplete(rid int) bool {
	targetCol, targetRow := b.target.Glyphs[rid].X+1, b.height-b.target.Glyphs[rid].Y
	start := b.bitStart[rid]
	for k := range b.bitCount[rid] {
		bit := &b.bits[start+k]
		if !bit.popped || bit.col != targetCol || bit.row != targetRow {
			return false
		}
	}
	return true
}

// deactivateRep hides the bits and starts the glyph's collapse scene.
func (b *binaryPath) deactivateRep(rid int) {
	start := b.bitStart[rid]
	for k := range b.bitCount[rid] {
		b.bits[start+k].visible = false
	}
	b.repFinished[rid] = true
	b.srcState[rid] = binarySrcCollapse
	b.srcTick[rid] = 0
	b.srcVisible[rid] = true
	b.addSourceActive(rid)
}

func (b *binaryPath) addSourceActive(gi int) {
	if !b.srcActive[gi] {
		b.srcActive[gi] = true
		b.activeCount++
	}
}

// update ticks every active stream and glyph scene, then prunes finished ones.
func (b *binaryPath) update() {
	for i := range b.bits {
		bit := &b.bits[i]
		if !bit.active {
			continue
		}
		rid := b.bitOwner(i)
		b.moveBit(rid, bit)
		if !bit.active {
			b.activeCount--
		}
	}
	for gi := range b.target.Glyphs {
		if !b.srcActive[gi] {
			continue
		}
		switch b.srcState[gi] {
		case binarySrcCollapse:
			b.srcTick[gi]++
			if b.srcTick[gi] >= binaryCollapseDur {
				b.srcState[gi] = binarySrcCollapsed
				b.srcActive[gi] = false
				b.activeCount--
			}
		case binarySrcBrighten:
			b.srcTick[gi]++
			if b.srcTick[gi] >= binaryBrightenDur {
				b.srcState[gi] = binarySrcFinal
				b.srcActive[gi] = false
				b.activeCount--
			}
		}
	}
}

// bitOwner returns the glyph index owning bit index i.
func (b *binaryPath) bitOwner(i int) int {
	// Bits are laid out per glyph in ascending order; a linear scan from the
	// cached position is cheap because consecutive ticks stay in one run.
	lo, hi := 0, len(b.bitStart)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if b.bitStart[mid] <= i {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// moveBit advances a bit one step along its glyph's path.
func (b *binaryPath) moveBit(rid int, bit *binaryPathBit) {
	p := &b.paths[rid]
	if p.maxSteps == 0 {
		last := p.wps[len(p.wps)-1]
		bit.col, bit.row = last.col, last.row
		bit.active = false
		return
	}
	bit.step++
	factor := float64(bit.step) / float64(p.maxSteps)
	dist := factor * p.total
	segIdx := len(p.segs) - 1
	for k := range p.segs {
		if dist <= p.segs[k].dist {
			segIdx = k
			break
		}
		dist -= p.segs[k].dist
	}
	if segIdx == len(p.segs)-1 && dist > p.segs[segIdx].dist {
		dist = p.segs[segIdx].dist
	}
	seg := &p.segs[segIdx]
	t := 0.0
	if seg.dist != 0 {
		t = dist / seg.dist
		if t > 1 {
			t = 1
		}
	}
	if t == 0 || t == 1 {
		bit.col = lerpRound(seg.startCol, seg.endCol, t)
		bit.row = lerpRound(seg.startRow, seg.endRow, t)
	} else {
		u := 1 - t
		x := float64(u*float64(seg.startCol)) + float64(t*float64(seg.endCol))
		y := float64(u*float64(seg.startRow)) + float64(t*float64(seg.endRow))
		bit.col = int(math.RoundToEven(x))
		bit.row = int(math.RoundToEven(y))
	}
	if bit.step >= p.maxSteps {
		bit.active = false
	}
}

// render paints source glyphs first, then their traveling bit streams.
func (b *binaryPath) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	white := binaryPathWhite
	for gi := range b.target.Glyphs {
		if !b.srcVisible[gi] {
			continue
		}
		g := b.target.Glyphs[gi]
		style := tarang.Style{}
		if !b.unstyled {
			style.FG = b.sourceColor(gi, white)
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	for i := range b.bits {
		bit := &b.bits[i]
		if !bit.visible {
			continue
		}
		x, y := bit.col-1, b.height-bit.row
		dst.SetRune(x, y, b.bitSymbol[i], tarang.Style{FG: b.bitColor[i]})
	}
}

// sourceColor returns the current color of a glyph's collapse or brighten
// scene frame.
func (b *binaryPath) sourceColor(gi int, white tarang.Color) tarang.Color {
	switch b.srcState[gi] {
	case binarySrcCollapse:
		// The collapse scene eases with in_quad across its 24 total ticks.
		step := min(max(b.srcTick[gi]-1, 0), binaryCollapseDur-1)
		ratio := float64(step) / float64(binaryCollapseDur-1)
		factor := float64(ratio * ratio)
		frame := int(math.RoundToEven(factor * float64(binaryCollapseDur-1)))
		index := min(frame/binaryCollapseTicks, binaryCollapseFrameNo-1)
		return tteLerpColor(white, b.dimColor[gi], float64(index)/float64(binaryCollapseSteps))
	case binarySrcCollapsed:
		return b.dimColor[gi]
	case binarySrcBrighten:
		index := min(max(b.srcTick[gi]-1, 0)/binaryBrightenTicks, binaryBrightenFrameNo-1)
		return tteLerpColor(b.dimColor[gi], b.finalColor[gi], float64(index)/float64(binaryBrightenSteps))
	default:
		return b.finalColor[gi]
	}
}

func binarySign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// binaryPathBitCount returns len(format(ord(symbol), "08b")).
func binaryPathBitCount(g tarang.Glyph) int {
	v := g.Rune
	if v == 0 {
		for _, r := range g.Extra {
			v = r
			break
		}
	}
	if v < 0 {
		v = 0
	}
	bitsNeeded := 1
	for x := uint64(v); x > 1; x >>= 1 {
		bitsNeeded++
	}
	return max(8, bitsNeeded)
}

// binaryPathBitSymbol returns the bit at position j of the glyph's binary
// string, most significant bit first.
func binaryPathBitSymbol(g tarang.Glyph, j int) rune {
	v := g.Rune
	if v == 0 {
		for _, r := range g.Extra {
			v = r
			break
		}
	}
	if v < 0 {
		v = 0
	}
	count := binaryPathBitCount(g)
	shift := count - 1 - j
	if uint64(v)>>shift&1 == 1 {
		return '1'
	}
	return '0'
}

// tteRadialColor returns the radial gradient color for a glyph cell.
func tteRadialColor(spectrum []tarang.Color, x, y, height, minX, maxX, minY, maxY int) tarang.Color {
	left := float64(minX + 1)
	right := float64(maxX)
	bottom := float64(height - maxY)
	top := float64(height - minY)
	centerCol := (left + right) / 2
	centerRow := (bottom + top) / 2
	maxDist := tteHypot((right-left)/2, ((top-bottom)/2)*2)
	if maxDist == 0 {
		return tteSpectrumAt(spectrum, 0)
	}
	dist := tteHypot(float64(x+1)-centerCol, (float64(height-y)-centerRow)*2)
	return tteSpectrumAt(spectrum, dist/maxDist)
}

// stableSortBy sorts a small int slice with a stable insertion sort so the
// effect's ordering does not depend on the sort package's internals.
func stableSortBy(s []int, less func(a, b int) bool) {
	for i := 1; i < len(s); i++ {
		v := s[i]
		j := i - 1
		for j >= 0 && less(v, s[j]) {
			s[j+1] = s[j]
			j--
		}
		s[j+1] = v
	}
}

// compactReps removes finished representations while preserving order.
func compactReps(reps []int, finished []bool) []int {
	out := reps[:0]
	for _, rid := range reps {
		if !finished[rid] {
			out = append(out, rid)
		}
	}
	return out
}
