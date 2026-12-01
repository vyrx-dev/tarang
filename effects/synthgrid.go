package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SynthGridOption configures a [SynthGrid] effect.
type SynthGridOption func(*synthGridConfig)

type synthGridConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	gridColor tarang.Color
	custom    bool
	gridSet   bool
}

// WithSynthGridDuration scales the wireframe build, fill, and dissolve to
// finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithSynthGridDuration(d time.Duration) SynthGridOption {
	return func(c *synthGridConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSynthGridGradient sets the color ramp revealed glyphs settle into.
//
// An empty gradient settles glyphs unstyled.
func WithSynthGridGradient(g tarang.Gradient) SynthGridOption {
	return func(c *synthGridConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithSynthGridGridColor sets the color of the wireframe grid.
func WithSynthGridGridColor(c tarang.Color) SynthGridOption {
	return func(cfg *synthGridConfig) {
		cfg.gridColor = c
		cfg.gridSet = true
	}
}

// TTE SynthGridConfig defaults.
const (
	synthGridSteps        = 12
	synthGridMaxActive    = 0.1
	synthGridFrameTicks   = 2
	synthGridExpandCols   = 3
	synthGridCollapseCols = 3
	synthGridMinFrames    = 15
	synthGridFrameSpread  = 16
)

var synthGridDefaultGridStops = [2]tarang.Color{
	tarang.MustHex("#cc00cc"),
	tarang.MustHex("#ffffff"),
}

var synthGridDefaultTextStops = [3]tarang.Color{
	tarang.MustHex("#8a008a"),
	tarang.MustHex("#00d1ff"),
	tarang.MustHex("#ffffff"),
}

var synthGridSymbols = [3]rune{'░', '▒', '▓'}

// Effect phases, mirroring terminaltexteffects' SynthGrid iterator.
const (
	synthGridExpand = iota
	synthGridAddChars
	synthGridCollapse
	synthGridComplete
)

// SynthGrid expands a synthwave wireframe grid over the canvas, dissolves text
// placeholders into each grid cell, then collapses the wireframe to reveal the
// finished text.
//
// Grid geometry, group order, generation symbols, colors, and scene timing
// replay terminaltexteffects' seeded Mersenne Twister stream, so a seeded
// Tarang run matches TTE tick for tick.
func SynthGrid(opts ...SynthGridOption) tarang.Effect {
	cfg := synthGridConfig{
		gradient: tarang.NewGradient(
			synthGridDefaultTextStops[0],
			synthGridDefaultTextStops[1],
			synthGridDefaultTextStops[2],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &synthGrid{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		gridColor:      cfg.gridColor,
		gridCustom:     cfg.gridSet,
	}
}

type synthGrid struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	gridColor      tarang.Color
	gridCustom     bool

	target        tarang.Target
	width, height int
	n             int

	col   []int32
	row   []int32
	group []int32
	count []int32
	final []tarang.Color
	scene []rune
	tint  []tarang.Color
	sBase []int32
	cBase []int32

	groupStart []int32
	groupChars []int32
	groupSize  []int32
	groupMax   []int32
	groupFrame []int32

	pending   []int32
	pendingAt int

	lineStart  []int32
	lineLen    []int32
	lineStep   []int32
	lineExtent []int32
	gridCol    []int32
	gridRow    []int32
	gridTint   []tarang.Color
	gridSym    []rune

	textSpectrum []tarang.Color
	scratch      []tarang.Color

	phase        int
	tick         int
	totalTick    int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init builds the grid, replays the seeded dissolve scenes, and dry-runs the
// phase timeline so an explicit duration can map its final frame.
func (s *synthGrid) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.width, s.height = target.Width, target.Height
	s.n = len(target.Glyphs)
	s.totalTick = 0
	if s.n == 0 || s.width <= 0 || s.height <= 0 {
		s.Reset()
		return
	}

	stops := s.gradient.Stops
	if !s.customGradient {
		stops = synthGridDefaultTextStops[:]
	}
	s.textSpectrum = s.textSpectrum[:0]
	if len(stops) > 0 {
		s.textSpectrum = tteBuildSpectrum(s.textSpectrum, stops, []int{synthGridSteps})
	} else {
		s.textSpectrum = append(s.textSpectrum, tarang.Color{})
	}

	s.buildGlyphs(stops)
	s.buildGrid()
	s.buildGroups(seed)
	s.simulate()
	s.Reset()
}

// buildGlyphs records each input glyph's cell and final text color.
func (s *synthGrid) buildGlyphs(stops []tarang.Color) {
	n := s.n
	s.col = resizeInt32s(s.col, n)
	s.row = resizeInt32s(s.row, n)
	s.final = resizeColors(s.final, n)

	textBottom, textTop := s.height, 1
	for i, g := range s.target.Glyphs {
		s.col[i] = int32(g.X + 1)
		s.row[i] = int32(s.height - g.Y)
		textBottom = min(textBottom, s.height-g.Y)
		textTop = max(textTop, s.height-g.Y)
	}
	span := textTop - textBottom
	for i := range n {
		if len(stops) == 0 {
			s.final[i] = tarang.Color{}
			continue
		}
		frac := 0.0
		if span > 0 {
			frac = (float64(s.row[i]) - float64(textBottom)) / float64(span)
		}
		s.final[i] = tteSpectrumAt(s.textSpectrum, frac)
	}
}

// buildGrid paints the wireframe lines over the full canvas.
func (s *synthGrid) buildGrid() {
	cols, rows := synthBalancedGrid(1, 1, s.width, s.height)

	gridStops := synthGridDefaultGridStops[:]
	if s.gridCustom {
		gridStops = []tarang.Color{s.gridColor}
	}
	gridSpectrum := tteBuildSpectrum(s.scratch[:0], gridStops, []int{synthGridSteps})
	s.scratch = gridSpectrum

	s.lineStart = s.lineStart[:0]
	s.lineLen = s.lineLen[:0]
	s.lineStep = s.lineStep[:0]
	s.lineExtent = s.lineExtent[:0]
	s.gridCol = s.gridCol[:0]
	s.gridRow = s.gridRow[:0]
	s.gridTint = s.gridTint[:0]
	s.gridSym = s.gridSym[:0]

	if len(cols) == 2 && len(rows) == 2 {
		return
	}
	minWidth := cols[1] - cols[0]
	for i := 1; i+1 < len(cols); i++ {
		minWidth = min(minWidth, cols[i+1]-cols[i])
	}
	minHeight := rows[1] - rows[0]
	for i := 1; i+1 < len(rows); i++ {
		minHeight = min(minHeight, rows[i+1]-rows[i])
	}

	occupied := make(map[int32]struct{}, s.width*s.height)
	addLine := func(horizontal bool, origin int32) {
		start := int32(len(s.gridCol))
		if horizontal {
			for col := int32(1); col <= int32(s.width); col++ {
				key := (origin-1)*int32(s.width) + (col - 1)
				if _, ok := occupied[key]; ok {
					continue
				}
				occupied[key] = struct{}{}
				s.appendGridChar(col, origin, gridSpectrum, true)
			}
		} else {
			for row := int32(1); row <= int32(s.height); row++ {
				key := (row-1)*int32(s.width) + (origin - 1)
				if _, ok := occupied[key]; ok {
					continue
				}
				occupied[key] = struct{}{}
				s.appendGridChar(origin, row, gridSpectrum, false)
			}
		}
		if int32(len(s.gridCol)) == start {
			return
		}
		s.lineStart = append(s.lineStart, start)
		s.lineLen = append(s.lineLen, int32(len(s.gridCol))-start)
		step := int32(1)
		if horizontal {
			step = synthGridExpandCols
		}
		s.lineStep = append(s.lineStep, step)
		s.lineExtent = append(s.lineExtent, 0)
	}

	rowOrigins := []int32{int32(rows[0])}
	for i := 1; i < len(rows)-1; i++ {
		rowOrigins = append(rowOrigins, int32(rows[i]))
	}
	rowOrigins = append(rowOrigins, int32(rows[len(rows)-1]-1))
	if s.height >= 3 && minHeight >= 2 {
		for _, row := range uniqueInt32(rowOrigins) {
			if row >= 1 && row <= int32(s.height) {
				addLine(true, row)
			}
		}
	}
	colOrigins := []int32{int32(cols[0])}
	for i := 1; i < len(cols)-1; i++ {
		colOrigins = append(colOrigins, int32(cols[i]))
	}
	colOrigins = append(colOrigins, int32(cols[len(cols)-1]-1))
	if s.width >= 3 && minWidth >= 2 {
		for _, col := range uniqueInt32(colOrigins) {
			if col >= 1 && col <= int32(s.width) {
				addLine(false, col)
			}
		}
	}
}

// appendGridChar records one wireframe cell.
func (s *synthGrid) appendGridChar(col, row int32, spectrum []tarang.Color, horizontal bool) {
	s.gridCol = append(s.gridCol, col)
	s.gridRow = append(s.gridRow, row)
	denom := (s.height-1)*2 + (s.width - 1)
	frac := 0.0
	if denom > 0 {
		frac = float64((row-1)*2+(col-1)) / float64(denom)
	}
	if len(spectrum) == 0 {
		s.gridTint = append(s.gridTint, tarang.Color{})
	} else {
		s.gridTint = append(s.gridTint, tteSpectrumAt(spectrum, frac))
	}
	if horizontal {
		s.gridSym = append(s.gridSym, '─')
	} else {
		s.gridSym = append(s.gridSym, '│')
	}
}

type synthGridKey struct{ row, col int }

// buildGroups groups glyphs into grid cells and replays the dissolve scenes.
func (s *synthGrid) buildGroups(seed uint64) {
	cols, rows := synthBalancedGrid(1, 1, s.width, s.height)

	keys := make([]synthGridKey, 0, 16)
	index := make(map[synthGridKey]int, 16)
	s.group = resizeInt32s(s.group, s.n)
	gid := make([]int32, s.n)
	for i := range s.n {
		key := synthGridKey{row: synthGridIndex(int(s.row[i]), rows), col: synthGridIndex(int(s.col[i]), cols)}
		id, ok := index[key]
		if !ok {
			id = len(keys)
			index[key] = id
			keys = append(keys, key)
		}
		gid[i] = int32(id)
	}
	sorted := append([]synthGridKey(nil), keys...)
	sortGroupKeys(sorted)
	remap := make([]int32, len(keys))
	for newID, key := range sorted {
		remap[index[key]] = int32(newID)
	}
	for i := range s.n {
		s.group[i] = remap[gid[i]]
	}

	groupCount := len(keys)
	s.groupSize = resizeInt32s(s.groupSize, groupCount)
	for i := range s.groupSize {
		s.groupSize[i] = 0
	}
	s.groupStart = resizeInt32s(s.groupStart, groupCount+1)
	s.groupStart[0] = 0
	for i := range s.n {
		s.groupSize[s.group[i]]++
	}
	for g := range groupCount {
		s.groupStart[g+1] = s.groupStart[g] + s.groupSize[g]
	}
	s.groupChars = resizeInt32s(s.groupChars, s.n)
	cursor := resizeInt32s(nil, groupCount)
	copy(cursor, s.groupStart[:groupCount])
	for i := range s.n {
		g := s.group[i]
		s.groupChars[cursor[g]] = int32(i)
		cursor[g]++
	}

	s.groupMax = resizeInt32s(s.groupMax, groupCount)
	s.groupFrame = resizeInt32s(s.groupFrame, groupCount)
	s.sBase = resizeInt32s(s.sBase, s.n)
	s.cBase = resizeInt32s(s.cBase, s.n)
	s.count = resizeInt32s(s.count, s.n)

	rng := newTTEPythonRand(seed)
	if cap(s.scene) < s.n*synthGridMinFrames+synthGridFrameSpread {
		s.scene = make([]rune, 0, s.n*(synthGridMinFrames+synthGridFrameSpread))
		s.tint = make([]tarang.Color, 0, s.n*(synthGridMinFrames+synthGridFrameSpread))
	} else {
		s.scene = s.scene[:0]
		s.tint = s.tint[:0]
	}
	for g := range groupCount {
		maxTicks := int32(0)
		for k := s.groupStart[g]; k < s.groupStart[g+1]; k++ {
			i := int(s.groupChars[k])
			count := synthGridMinFrames + rng.below(synthGridFrameSpread)
			s.count[i] = int32(count)
			s.sBase[i] = int32(len(s.scene))
			s.cBase[i] = int32(len(s.tint))
			for range count {
				s.scene = append(s.scene, synthGridSymbols[rng.below(len(synthGridSymbols))])
				s.tint = append(s.tint, s.textSpectrum[rng.below(len(s.textSpectrum))])
			}
			maxTicks = max(maxTicks, int32(2*count))
		}
		s.groupMax[g] = maxTicks
	}

	s.pending = resizeInt32s(s.pending, groupCount)
	for g := range groupCount {
		s.pending[g] = int32(g)
	}
	s.pendingAt = 0
	for i := len(s.pending) - 1; i > 0; i-- {
		j := rng.below(i + 1)
		s.pending[i], s.pending[j] = s.pending[j], s.pending[i]
	}
}

// synthGridIndex returns the boundary cell index containing value.
func synthGridIndex(value int, boundaries []int) int {
	for i := 0; i+1 < len(boundaries); i++ {
		if value >= boundaries[i] && value < boundaries[i+1] {
			return i
		}
	}
	return len(boundaries) - 2
}

// sortGroupKeys sorts keys by row then column ascending.
func sortGroupKeys(keys []synthGridKey) {
	for i := 1; i < len(keys); i++ {
		v := keys[i]
		j := i - 1
		for j >= 0 && (keys[j].row > v.row || (keys[j].row == v.row && keys[j].col > v.col)) {
			keys[j+1] = keys[j]
			j--
		}
		keys[j+1] = v
	}
}

// simulate dry-runs the phase timeline to count frames.
func (s *synthGrid) simulate() {
	s.resetRun()
	for !s.done {
		s.advanceTick()
	}
	s.totalTick = s.tick
	s.resetRun()
}

// resetRun restores the initial phase state.
func (s *synthGrid) resetRun() {
	s.phase = synthGridAddChars
	if len(s.lineLen) > 0 {
		s.phase = synthGridExpand
	}
	s.pendingAt = 0
	s.tick = 0
	s.done = false
	for i := range s.lineExtent {
		s.lineExtent[i] = 0
	}
	for i := range s.groupFrame {
		s.groupFrame[i] = 0
	}
}

// activeGroupsAt counts groups still animating at tick.
func (s *synthGrid) activeGroupsAt(tick int) int {
	count := 0
	for g := range s.groupFrame {
		if s.groupFrame[g] != 0 && s.groupFrame[g]+s.groupMax[g] >= int32(tick) {
			count++
		}
	}
	return count
}

// activeCharsAt counts glyphs still animating at tick.
func (s *synthGrid) activeCharsAt(tick int) int {
	count := 0
	for i := range s.n {
		launch := s.groupFrame[s.group[i]]
		if launch != 0 && launch+2*s.count[i] >= int32(tick) {
			count++
		}
	}
	return count
}

// advanceTick performs one terminaltexteffects frame.
func (s *synthGrid) advanceTick() {
	if s.done {
		return
	}
	s.tick++
	activeGroups := s.activeGroupsAt(s.tick)
	activeChars := s.activeCharsAt(s.tick)

	switch s.phase {
	case synthGridExpand:
		if !s.allExtended() {
			s.extendAll()
		} else {
			s.phase = synthGridAddChars
		}
	case synthGridAddChars:
		if s.pendingAt < len(s.pending) && float64(activeGroups) < float64(len(s.groupFrame))*synthGridMaxActive {
			g := s.pending[s.pendingAt]
			s.pendingAt++
			s.groupFrame[g] = int32(s.tick)
			activeChars += int(s.groupSize[g])
		}
		if s.pendingAt >= len(s.pending) && activeChars == 0 && activeGroups == 0 {
			s.phase = synthGridCollapse
		}
	case synthGridCollapse:
		if !s.allCollapsed() {
			s.collapseAll()
		} else {
			s.phase = synthGridComplete
		}
	}

	if s.phase == synthGridComplete {
		s.done = true
	}
}

// allExtended reports whether every grid line is fully extended.
func (s *synthGrid) allExtended() bool {
	for i := range s.lineLen {
		if s.lineExtent[i] < s.lineLen[i] {
			return false
		}
	}
	return true
}

// allCollapsed reports whether every grid line is fully collapsed.
func (s *synthGrid) allCollapsed() bool {
	for i := range s.lineLen {
		if s.lineExtent[i] > 0 {
			return false
		}
	}
	return true
}

// extendAll extends each unfinished line by its per-frame step.
func (s *synthGrid) extendAll() {
	for i := range s.lineLen {
		if s.lineExtent[i] >= s.lineLen[i] {
			continue
		}
		s.lineExtent[i] = min(s.lineLen[i], s.lineExtent[i]+s.lineStep[i])
	}
}

// collapseAll collapses each unfinished line by its per-frame step.
func (s *synthGrid) collapseAll() {
	for i := range s.lineLen {
		if s.lineExtent[i] <= 0 {
			continue
		}
		step := s.lineStep[i]
		if step == synthGridExpandCols {
			step = synthGridCollapseCols
		}
		s.lineExtent[i] = max(0, s.lineExtent[i]-step)
	}
}

// Reset rewinds the grid, keeping the precomputed timeline.
func (s *synthGrid) Reset() {
	s.resetRun()
	s.elapsed = 0
	s.drawnInitial = false
	s.done = s.n == 0
	s.tick = 0
}

// Step advances the grid by dt and draws the current frame.
func (s *synthGrid) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if s.n == 0 {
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
	if s.duration > 0 && s.totalTick <= 1 {
		if !s.drawnInitial {
			s.drawnInitial = true
			s.tick = 1
			s.render(dst)
			s.done = s.elapsed >= s.duration
			return true, s.done
		}
		if s.elapsed < s.duration {
			return false, false
		}
		s.done = true
		s.render(dst)
		return true, true
	}

	target := min(s.targetTick(), s.totalTick)
	target = max(target, 1)
	if s.drawnInitial && target <= s.tick {
		return false, false
	}
	s.drawnInitial = true
	for s.tick < target {
		s.advanceTick()
	}
	s.done = s.tick >= s.totalTick
	s.render(dst)
	return true, s.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (s *synthGrid) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints the text glyphs and then the wireframe overlay.
func (s *synthGrid) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range s.n {
		launch := s.groupFrame[s.group[i]]
		if launch == 0 {
			continue
		}
		t := s.tick - int(launch)
		if t < 0 {
			continue
		}
		x := int(s.col[i]) - 1
		y := s.height - int(s.row[i])
		if t >= 2*int(s.count[i]) {
			dst.SetGlyph(x, y, s.target.Glyphs[i], tarang.Style{FG: s.final[i]})
			continue
		}
		frame := t / synthGridFrameTicks
		dst.SetRune(x, y, s.scene[s.sBase[i]+int32(frame)], tarang.Style{FG: s.tint[s.cBase[i]+int32(frame)]})
	}
	for line := range s.lineLen {
		start := s.lineStart[line]
		for k := int32(0); k < s.lineExtent[line]; k++ {
			idx := start + k
			dst.SetRune(int(s.gridCol[idx])-1, s.height-int(s.gridRow[idx]), s.gridSym[idx], tarang.Style{FG: s.gridTint[idx]})
		}
	}
}

// synthBalancedGrid mirrors geometry.find_balanced_grid for a canvas.
func synthBalancedGrid(left, bottom, right, top int) ([]int, []int) {
	const (
		targetCells      = 5
		minCellWidth     = 4
		minCellHeight    = 2
		terminalRowScale = 2
	)
	width, height := right-left+1, top-bottom+1
	visualHeight := height * terminalRowScale
	targetSize := math.Max(
		math.Max(minCellWidth, minCellHeight*terminalRowScale),
		math.Min(math.Max(float64(width), float64(visualHeight))/targetCells, math.Min(float64(width), float64(visualHeight))),
	)

	candidates := func(length, visualLength, minimum int) []int {
		maximum := max(1, length/minimum)
		ideal := float64(visualLength) / targetSize
		found := make([]int, 0, 6)
		for count := int(math.Floor(ideal)) - 1; count <= int(math.Ceil(ideal))+1; count++ {
			v := max(1, min(maximum, count))
			if !slices.Contains(found, v) {
				found = append(found, v)
			}
		}
		sortInts(found)
		return found
	}

	columnsCandidates := candidates(width, width, minCellWidth)
	rowsCandidates := candidates(height, visualHeight, minCellHeight)
	bestCols, bestRows := columnsCandidates[0], rowsCandidates[0]
	bestScore, bestDistance, bestCells := math.Inf(1), 1<<30, 1<<30
	for _, columns := range columnsCandidates {
		for _, rows := range rowsCandidates {
			cellWidth := float64(width) / float64(columns)
			cellHeight := float64(visualHeight) / float64(rows)
			shapeError := math.Abs(math.Log(cellWidth / cellHeight))
			sizeError := math.Abs(math.Log(cellWidth/targetSize)) + math.Abs(math.Log(cellHeight/targetSize))
			score := shapeError + sizeError/4
			distance := absInt(max(columns, rows) - targetCells)
			cells := columns * rows
			if score < bestScore ||
				(score == bestScore && distance < bestDistance) ||
				(score == bestScore && distance == bestDistance && cells < bestCells) {
				bestCols, bestRows = columns, rows
				bestScore, bestDistance, bestCells = score, distance, cells
			}
		}
	}

	cols := make([]int, bestCols+1)
	for i := range cols {
		cols[i] = left + i*width/bestCols
	}
	rows := make([]int, bestRows+1)
	for i := range rows {
		rows[i] = bottom + i*height/bestRows
	}
	return cols, rows
}

func sortInts(s []int) {
	for i := 1; i < len(s); i++ {
		v := s[i]
		j := i - 1
		for j >= 0 && s[j] > v {
			s[j+1] = s[j]
			j--
		}
		s[j+1] = v
	}
}

func uniqueInt32(s []int32) []int32 {
	if len(s) < 2 {
		return s
	}
	sortInt32s(s)
	out := s[:1]
	for _, v := range s[1:] {
		if v != out[len(out)-1] {
			out = append(out, v)
		}
	}
	return out
}

func sortInt32s(s []int32) {
	for i := 1; i < len(s); i++ {
		v := s[i]
		j := i - 1
		for j >= 0 && s[j] > v {
			s[j+1] = s[j]
			j--
		}
		s[j+1] = v
	}
}
