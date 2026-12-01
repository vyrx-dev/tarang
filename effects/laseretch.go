package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// LaserEtchOption configures a [LaserEtch] effect.
type LaserEtchOption func(*laserEtchConfig)

type laserEtchConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	beamStops []tarang.Color
	custom    bool
}

// WithLaserEtchDuration scales the etch to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithLaserEtchDuration(d time.Duration) LaserEtchOption {
	return func(c *laserEtchConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithLaserEtchGradient sets the color ramp etched glyphs cool into.
//
// An empty gradient renders cooled glyphs unstyled.
func WithLaserEtchGradient(g tarang.Gradient) LaserEtchOption {
	return func(c *laserEtchConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithLaserEtchBeamColor sets the color of the emitter beam.
//
// When unset, the beam cycles through terminaltexteffects' white-to-blue
// laser gradient.
func WithLaserEtchBeamColor(c tarang.Color) LaserEtchOption {
	return func(cfg *laserEtchConfig) {
		cfg.beamStops = []tarang.Color{c}
	}
}

// TTE LaserEtchConfig defaults.
const (
	laserFinalSteps       = 8
	laserCoolSteps        = 8
	laserBeamSteps        = 6
	laserSparkFrames      = 7
	laserSpawnTicks       = 3
	laserSpawnFrames      = 18
	laserSpawnDur         = laserSpawnFrames * laserSpawnTicks
	laserSparkFramesNo    = 20
	laserSparkDur         = laserSparkFramesNo * laserSparkFrames
	laserEtchSpeed        = 1
	laserEtchDelay        = 1
	laserMountRowsAbove   = 4
	laserParticleCount    = 2000
	laserSparkSpeed       = 0.3
	laserSparkColumnRange = 20
	laserSparkRowMin      = -10
	laserSparkRowMax      = 20
)

var laserDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#ffffff"),
}

var laserDefaultBeamStops = [2]tarang.Color{
	tarang.MustHex("#ffffff"),
	tarang.MustHex("#376cff"),
}

var laserCoolStops = [2]tarang.Color{
	tarang.MustHex("#ffe680"),
	tarang.MustHex("#ff7b00"),
}

var laserSparkStops = [4]tarang.Color{
	tarang.MustHex("#ffffff"),
	tarang.MustHex("#ffe680"),
	tarang.MustHex("#ff7b00"),
	tarang.MustHex("#1a0900"),
}

var laserSpawnColor = tarang.MustHex("#ffe680")

// LaserEtch etches glyphs in a recursive-backtracker order with a laser beam.
//
// The beam mount, backtracker order, sparks, and cooling choreography replay
// terminaltexteffects' seeded Mersenne Twister stream, so a seeded Tarang run
// matches TTE tick for tick.
func LaserEtch(opts ...LaserEtchOption) tarang.Effect {
	cfg := laserEtchConfig{
		gradient:  tarang.NewGradient(laserDefaultStops[0], laserDefaultStops[1], laserDefaultStops[2]),
		beamStops: laserDefaultBeamStops[:],
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	unstyled := cfg.custom && len(cfg.gradient.Stops) == 0
	return &laserEtch{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       unstyled,
		beamStops:      cfg.beamStops,
	}
}

type laserCoord struct{ col, row int }

type laserEtchCell struct {
	glyph int // -1 for a trailing fill cell
	col   int
	row   int
}

type laserSpark struct {
	active    bool
	visible   bool
	symbol    rune
	startCol  int
	startRow  int
	ctrlCol   int
	ctrlRow   int
	endCol    int
	endRow    int
	total     float64
	maxSteps  int
	step      int
	sceneTick int
	col       int
	row       int
}

type laserBeamCell struct {
	col    int
	row    int
	symbol rune
	index  int
}

type laserEtch struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool
	beamStops      []tarang.Color

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	finalColor    []tarang.Color
	sparkSpectrum []tarang.Color
	beamSpectrum  []tarang.Color

	etchCells []laserEtchCell
	etchAt    int
	charDelay int

	glyphVisible []bool
	glyphActive  []bool
	spawnTick    []int

	particleSymbol []rune
	sparks         []laserSpark
	avail          []int

	beamCells   []laserBeamCell
	rasterBuf   []laserCoord
	beamVisible bool
	beamFrame   int

	centerCol int
	mountRow  int

	activeCount int

	rng      ttePythonRand
	rngStart ttePythonRand

	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' build stream: it lays out the spawn scenes,
// walks the seeded recursive-backtracker etch order, and draws the 2000 spark
// symbols. It then dry-runs the timeline so an explicit duration maps its last
// frame.
func (l *laserEtch) Init(target tarang.Target, seed uint64) {
	l.target = target
	l.width, l.height = target.Width, target.Height
	l.totalTick = 0
	n := len(target.Glyphs)
	if n == 0 || l.width <= 0 || l.height <= 0 {
		l.Reset()
		return
	}

	var stops []tarang.Color
	if l.customGradient {
		stops = l.gradient.Stops
	} else {
		stops = laserDefaultStops[:]
	}
	l.spectrum = tteBuildSpectrum(l.spectrum[:0], stops, []int{laserFinalSteps})

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minX = min(minX, g.X)
		maxX = max(maxX, g.X+int(g.Width))
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}

	l.finalColor = resizeColors(l.finalColor, n)
	for i, g := range target.Glyphs {
		if l.unstyled {
			l.finalColor[i] = tarang.Color{}
		} else {
			l.finalColor[i] = tteVerticalColor(l.spectrum, g.Y, minY, maxY)
		}
	}

	l.sparkSpectrum = tteBuildSpectrum(l.sparkSpectrum[:0], laserSparkStops[:], []int{3, 8, 8})
	l.beamSpectrum = tteBuildLoopSpectrum(l.beamSpectrum[:0], l.beamStops, laserBeamSteps)

	l.centerCol = 1 + (l.width-1)/2
	l.mountRow = l.height + laserMountRowsAbove

	rng := newTTEPythonRand(seed)
	l.etchCells = l.buildEtchOrder(&rng)

	l.particleSymbol = resizeRunes(l.particleSymbol, laserParticleCount)
	for i := range laserParticleCount {
		l.particleSymbol[i] = laserSparkSymbols[rng.below(len(laserSparkSymbols))]
	}
	l.sparks = resizeSparks(l.sparks, laserParticleCount)
	if cap(l.avail) < laserParticleCount {
		l.avail = make([]int, 0, laserParticleCount)
	}
	l.glyphVisible = resizeBools(l.glyphVisible, n)
	l.glyphActive = resizeBools(l.glyphActive, n)
	l.spawnTick = resizeInts(l.spawnTick, n)
	if cap(l.beamCells) < l.width+l.height+laserMountRowsAbove+2 {
		l.beamCells = make([]laserBeamCell, 0, l.width+l.height+laserMountRowsAbove+2)
	} else {
		l.beamCells = l.beamCells[:0]
	}
	if cap(l.rasterBuf) < l.width+l.height+laserMountRowsAbove+2 {
		l.rasterBuf = make([]laserCoord, 0, l.width+l.height+laserMountRowsAbove+2)
	} else {
		l.rasterBuf = l.rasterBuf[:0]
	}

	l.rngStart = rng
	l.Reset()

	for l.pendingRemaining() || l.activeCount > 0 {
		l.advanceTick()
	}
	l.totalTick = l.tick
	l.Reset()
}

var laserSparkSymbols = [3]rune{'.', ',', '*'}

// pendingRemaining reports whether any etch slot is left.
func (l *laserEtch) pendingRemaining() bool {
	return l.etchAt < len(l.etchCells)
}

// buildEtchOrder runs the seeded recursive backtracker over the text rectangle
// and returns the cells the etch loop processes.
func (l *laserEtch) buildEtchOrder(rng *ttePythonRand) []laserEtchCell {
	n := len(l.target.Glyphs)
	minX, maxX := l.target.Glyphs[0].X, l.target.Glyphs[0].X+int(l.target.Glyphs[0].Width)
	minY, maxY := l.target.Glyphs[0].Y, l.target.Glyphs[0].Y
	for _, g := range l.target.Glyphs[1:] {
		minX = min(minX, g.X)
		maxX = max(maxX, g.X+int(g.Width))
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}
	left, right := minX+1, maxX
	bottom, top := l.height-maxY, l.height-minY
	w := right - left + 1
	h := top - bottom + 1

	cellGlyph := make([]int, w*h)
	for i := range cellGlyph {
		cellGlyph[i] = -1
	}
	for i, g := range l.target.Glyphs {
		for k := range int(g.Width) {
			cellGlyph[(l.height-g.Y-bottom)*w+g.X-minX+k] = i
		}
	}

	// Character inventory: leads and fills. Continuations resolve to their lead.
	idGlyph := func(id int) int {
		if id < n {
			return id
		}
		cell := id - n
		return cellGlyph[cell]
	}
	cellChar := func(col, row int) int {
		cx, cy := col-left, row-bottom
		if cx < 0 || cx >= w || cy < 0 || cy >= h {
			return -1
		}
		cell := cy*w + cx
		if gi := cellGlyph[cell]; gi >= 0 {
			return gi
		}
		return n + cell
	}
	charCoord := func(id int) (int, int, int) {
		if gi := idGlyph(id); gi >= 0 {
			g := l.target.Glyphs[gi]
			return g.X + 1, l.height - g.Y, int(g.Width)
		}
		cell := id - n
		return left + cell%w, bottom + cell/w, 1
	}
	inText := func(col, row int) bool {
		return col >= left && col <= right && row >= bottom && row <= top
	}

	var visited = make([]bool, n+w*h)
	neighbors := [4]int{}
	nextNeighbor := func(id int) int {
		col, row, width := charCoord(id)
		neighbors[0] = cellChar(col, row+1)
		neighbors[1] = cellChar(col, row-1)
		if col > left {
			neighbors[2] = cellChar(col-1, row)
		} else {
			neighbors[2] = -1
		}
		if col+width-1 < right {
			neighbors[3] = cellChar(col+width, row)
		} else {
			neighbors[3] = -1
		}
		options := [4]int{}
		count := 0
		for _, nb := range neighbors {
			if nb < 0 || visited[nb] {
				continue
			}
			ncol, nrow, _ := charCoord(nb)
			if !inText(ncol, nrow) {
				continue
			}
			options[count] = nb
			count++
		}
		if count == 0 {
			return -1
		}
		return options[rng.below(count)]
	}

	startCol := left + rng.below(w)
	startRow := bottom + rng.below(h)
	start := cellChar(startCol, startRow)
	visited[start] = true
	order := []int{start}
	stack := []int{start}
	current := start
	for len(stack) > 0 {
		next := nextNeighbor(current)
		if next >= 0 {
			visited[next] = true
			order = append(order, next)
			stack = append(stack, next)
			current = next
			continue
		}
		current = stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if len(stack) > 0 {
			current = stack[len(stack)-1]
		}
	}

	cells := make([]laserEtchCell, 0, len(order)/2+1)
	for _, id := range order {
		if gi := idGlyph(id); gi >= 0 {
			col, row, _ := charCoord(id)
			cells = append(cells, laserEtchCell{glyph: gi, col: col, row: row})
		}
	}
	if last := order[len(order)-1]; idGlyph(last) < 0 {
		col, row, _ := charCoord(last)
		cells = append(cells, laserEtchCell{glyph: -1, col: col, row: row})
	}
	return cells
}

// Reset rewinds the etch, keeping the target, scenes, and etch order.
func (l *laserEtch) Reset() {
	l.rng = l.rngStart
	l.etchAt = 0
	l.charDelay = 0
	l.activeCount = 0
	l.tick = 0
	l.elapsed = 0
	l.drawnInitial = false
	l.done = len(l.target.Glyphs) == 0
	l.beamVisible = false
	l.beamFrame = 0
	l.beamCells = l.beamCells[:0]
	for i := range l.glyphVisible {
		l.glyphVisible[i] = false
		l.glyphActive[i] = false
		l.spawnTick[i] = 0
	}
	for i := range l.sparks {
		l.sparks[i] = laserSpark{}
	}
	l.avail = l.avail[:0]
	for i := range laserParticleCount {
		l.avail = append(l.avail, i)
	}
}

// Step advances the etch by dt and draws the current frame.
func (l *laserEtch) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(l.target.Glyphs) == 0 {
		if l.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		l.drawnInitial = true
		l.done = true
		return true, true
	}
	if l.done && l.drawnInitial {
		return false, true
	}
	if dt > 0 {
		l.elapsed += dt
	}
	if l.duration > 0 && l.totalTick <= 1 {
		changed := false
		if !l.drawnInitial {
			l.drawnInitial = true
			if l.totalTick == 1 {
				l.advanceTick()
			}
			changed = true
		}
		if l.elapsed >= l.duration {
			l.done = true
			l.render(dst)
			return changed, true
		}
		if changed {
			l.render(dst)
		}
		return changed, false
	}
	targetTick := l.targetTick()
	if targetTick <= l.tick && l.drawnInitial {
		return false, false
	}
	if !l.drawnInitial {
		l.drawnInitial = true
	}
	for l.tick < targetTick && l.tick < l.totalTick {
		l.advanceTick()
	}
	if l.tick >= l.totalTick {
		l.done = true
	}
	l.render(dst)
	return true, l.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (l *laserEtch) targetTick() int {
	if l.duration > 0 {
		return tteScaleTargetTick(l.elapsed, l.duration, l.totalTick) + 1
	}
	return tteScaleTargetTick(l.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick produces one terminaltexteffects frame.
func (l *laserEtch) advanceTick() {
	l.tick++
	if l.charDelay == 0 {
		if l.pendingRemaining() {
			l.etchNext()
		}
		l.charDelay = laserEtchDelay
	} else {
		l.charDelay--
	}
	if l.pendingRemaining() {
		l.beamFrame++
		l.beamVisible = true
	} else {
		l.beamVisible = false
	}
	l.update()
}

// etchNext processes one etch slot, skipping blank fill cells.
func (l *laserEtch) etchNext() {
	cell := l.etchCells[l.etchAt]
	l.etchAt++
	if cell.glyph >= 0 {
		l.glyphVisible[cell.glyph] = true
		l.glyphActive[cell.glyph] = true
		l.spawnTick[cell.glyph] = 0
		l.activeCount++
	}
	l.reposition(cell.col, cell.row)
}

// reposition aims the beam at the etched cell and emits one spark.
func (l *laserEtch) reposition(col, row int) {
	l.buildBeam(col, row)
	l.emitSpark(col, row)
}

// buildBeam rasterizes the emitter-to-target line and caches its lit cells.
func (l *laserEtch) buildBeam(col, row int) {
	cells := laserRasterLine(l.rasterBuf[:0], col, row, l.centerCol, l.mountRow)
	l.rasterBuf = cells
	symbol := laserLineSymbol(l.centerCol-col, l.mountRow-row)
	lit := 0
	l.beamCells = l.beamCells[:0]
	for i := range cells {
		c := cells[i]
		if c.col < 1 || c.col > l.width || c.row < 1 || c.row > l.height {
			continue
		}
		litCell := laserBeamCell{col: c.col, row: c.row, symbol: symbol, index: lit}
		if lit == 0 {
			litCell.symbol = '*'
		}
		l.beamCells = append(l.beamCells, litCell)
		lit++
	}
}

// emitSpark acquires a pooled particle and launches it from the etch point.
func (l *laserEtch) emitSpark(col, row int) {
	if len(l.avail) == 0 {
		return
	}
	id := l.avail[len(l.avail)-1]
	l.avail = l.avail[:len(l.avail)-1]
	fallCol := col - laserSparkColumnRange + l.rng.below(2*laserSparkColumnRange+1)
	ctrlRow := row + laserSparkRowMin + l.rng.below(laserSparkRowMax-laserSparkRowMin+1)

	s := &l.sparks[id]
	s.active = true
	s.visible = true
	s.symbol = l.particleSymbol[id]
	s.startCol, s.startRow = col, row
	s.endCol, s.endRow = fallCol, 1
	s.ctrlCol, s.ctrlRow = fallCol, ctrlRow
	s.total = spotCurveLength(
		spotPt{x: float64(col), y: float64(row)},
		spotPt{x: float64(fallCol), y: float64(ctrlRow)},
		spotPt{x: float64(fallCol), y: 1},
	)
	s.maxSteps = int(math.RoundToEven(s.total / laserSparkSpeed))
	s.step = 0
	s.sceneTick = 0
	s.col, s.row = col, row
	l.activeCount++
}

// update advances spark particles and spawn scenes by one tick.
func (l *laserEtch) update() {
	for i := range l.sparks {
		s := &l.sparks[i]
		if !s.active {
			continue
		}
		l.moveSpark(s)
		s.sceneTick++
		if s.sceneTick >= laserSparkDur {
			s.active = false
			s.visible = false
			l.avail = append(l.avail, i)
			l.activeCount--
		}
	}
	for gi := range l.glyphActive {
		if !l.glyphActive[gi] {
			continue
		}
		l.spawnTick[gi]++
		if l.spawnTick[gi] >= laserSpawnDur {
			l.glyphActive[gi] = false
			l.activeCount--
		}
	}
}

// moveSpark advances one particle along its eased bezier fall.
func (l *laserEtch) moveSpark(s *laserSpark) {
	if s.maxSteps == 0 {
		s.col, s.row = s.endCol, s.endRow
		return
	}
	if s.step < s.maxSteps {
		s.step++
	}
	factor := math.Sin((float64(s.step) / float64(s.maxSteps)) * math.Pi / 2)
	t := float64(factor*s.total) / s.total
	x, y := crumbleBezierPoint(
		float64(s.startCol), float64(s.startRow),
		float64(s.ctrlCol), float64(s.ctrlRow),
		float64(s.endCol), float64(s.endRow),
		t,
	)
	s.col = int(math.RoundToEven(x))
	s.row = int(math.RoundToEven(y))
}

// render paints glyphs first, then sparks and the beam above them.
func (l *laserEtch) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for gi := range l.target.Glyphs {
		if !l.glyphVisible[gi] {
			continue
		}
		g := l.target.Glyphs[gi]
		style := tarang.Style{}
		if l.glyphActive[gi] {
			step := max(l.spawnTick[gi]-1, 0)
			index := min(step/laserSpawnTicks, laserSpawnFrames-1)
			if index == 0 {
				dst.SetRune(g.X, g.Y, '^', tarang.Style{FG: laserSpawnColor})
				continue
			}
			if !l.unstyled {
				style.FG = l.coolColor(gi, index-1)
			}
		} else if !l.unstyled {
			style.FG = l.finalColor[gi]
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	for i := range l.sparks {
		s := &l.sparks[i]
		if !s.visible {
			continue
		}
		index := min(max(s.sceneTick-1, 0)/laserSparkFrames, laserSparkFramesNo-1)
		x, y := s.col-1, l.height-s.row
		dst.SetRune(x, y, s.symbol, tarang.Style{FG: l.sparkSpectrum[index]})
	}
	if !l.beamVisible {
		return
	}
	offset := l.beamFrame / 3
	n := len(l.beamSpectrum)
	for i := range l.beamCells {
		c := &l.beamCells[i]
		color := l.beamSpectrum[(c.index+offset)%n]
		x, y := c.col-1, l.height-c.row
		dst.SetRune(x, y, c.symbol, tarang.Style{FG: color})
	}
}

// coolColor returns one color from a glyph's cooling gradient, which runs
// from the cool stops into the glyph's final color over 17 spectrum entries.
func (l *laserEtch) coolColor(gi, index int) tarang.Color {
	switch {
	case index <= laserCoolSteps:
		return tteLerpColor(laserCoolStops[0], laserCoolStops[1], float64(index)/float64(laserCoolSteps))
	default:
		f := float64(index-laserCoolSteps) / float64(laserCoolSteps)
		return tteLerpColor(laserCoolStops[1], l.finalColor[gi], f)
	}
}

// laserLineSymbol mirrors geometry3d.line_symbol with the terminal row scale.
func laserLineSymbol(dx, dy int) rune {
	angle := math.Atan2(float64(dy)*2, float64(dx)) * 180 / math.Pi
	angle = math.Mod(angle, 180)
	if angle < 0 {
		angle += 180
	}
	switch {
	case angle < 22.5 || angle >= 157.5:
		return '-'
	case angle < 67.5:
		return '/'
	case angle < 112.5:
		return '|'
	default:
		return '\\'
	}
}

// laserRasterLine appends terminaltexteffects' Bresenham cells from start to
// end, preserving endpoint order.
func laserRasterLine(dst []laserCoord, startCol, startRow, endCol, endRow int) []laserCoord {
	first := len(dst)
	reverse := startCol > endCol || (startCol == endCol && startRow > endRow)
	if reverse {
		dst = laserRasterCanonical(dst, endCol, endRow, startCol, startRow)
		for i, j := first, len(dst)-1; i < j; i, j = i+1, j-1 {
			dst[i], dst[j] = dst[j], dst[i]
		}
		return dst
	}
	return laserRasterCanonical(dst, startCol, startRow, endCol, endRow)
}

func laserRasterCanonical(dst []laserCoord, col, row, endCol, endRow int) []laserCoord {
	columnDelta := absInt(endCol - col)
	rowDelta := -absInt(endRow - row)
	columnStep := 1
	if col > endCol {
		columnStep = -1
	}
	rowStep := 1
	if row > endRow {
		rowStep = -1
	}
	err := columnDelta + rowDelta
	for {
		dst = append(dst, laserCoord{col: col, row: row})
		if col == endCol && row == endRow {
			return dst
		}
		doubled := 2 * err
		if doubled >= rowDelta {
			err += rowDelta
			col += columnStep
		}
		if doubled <= columnDelta {
			err += columnDelta
			row += rowStep
		}
	}
}

// tteBuildLoopSpectrum mirrors a looping TTE gradient: the closing transition
// from the last stop back to the first repeats the first stop at the end.
func tteBuildLoopSpectrum(dst, stops []tarang.Color, steps int) []tarang.Color {
	dst = dst[:0]
	if len(stops) == 0 {
		return dst
	}
	if len(stops) == 1 {
		return append(dst, stops[0])
	}
	if steps < 1 {
		steps = 1
	}
	dst = append(dst, stops[0])
	for pair := range len(stops) {
		a := stops[pair]
		b := stops[(pair+1)%len(stops)]
		for i := 1; i < steps; i++ {
			f := float64(i) / float64(steps)
			dst = append(dst, tarang.RGB(
				tteLerpChannel(a.R, b.R, f),
				tteLerpChannel(a.G, b.G, f),
				tteLerpChannel(a.B, b.B, f),
			))
		}
		dst = append(dst, b)
	}
	return dst
}

func resizeSparks(s []laserSpark, n int) []laserSpark {
	if cap(s) < n {
		return make([]laserSpark, n)
	}
	return s[:n]
}
