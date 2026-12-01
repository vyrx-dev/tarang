package effects

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/vyrx-dev/tarang"
)

// MatrixOption configures a [Matrix] effect.
type MatrixOption func(*matrixConfig)

type matrixConfig struct {
	duration        time.Duration
	gradient        tarang.Gradient
	customGradient  bool
	rainColor       tarang.Color
	customRainColor bool
	headColor       tarang.Color
	customHeadColor bool
}

// WithMatrixDuration scales the Matrix rain, fill, and resolve animation to
// finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithMatrixDuration(d time.Duration) MatrixOption {
	return func(c *matrixConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithMatrixGradient sets the radial color ramp resolved glyphs settle into.
//
// An empty gradient renders resolved glyphs unstyled.
func WithMatrixGradient(g tarang.Gradient) MatrixOption {
	return func(c *matrixConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithMatrixRainColor sets the color of the falling rain streams.
func WithMatrixRainColor(c tarang.Color) MatrixOption {
	return func(cfg *matrixConfig) {
		cfg.rainColor = c
		cfg.customRainColor = true
	}
}

// WithMatrixHeadColor sets the highlight color of each rain stream's leading
// head.
func WithMatrixHeadColor(c tarang.Color) MatrixOption {
	return func(cfg *matrixConfig) {
		cfg.headColor = c
		cfg.customHeadColor = true
	}
}

// TTE MatrixConfig defaults.
const (
	matrixRainTimeSec      = 15
	matrixRainTimeTicks    = matrixRainTimeSec * tteTickRate
	matrixFallDelayMin     = 2
	matrixFallDelayMax     = 15
	matrixFillFallDelayMin = 1 // max(2/3, 1)
	matrixFillFallDelayMax = 5 // max(15/3, 1)
	matrixColDelayMin      = 3
	matrixColDelayMax      = 9
	matrixSymbolSwapChance = 0.005
	matrixColorSwapChance  = 0.001
	matrixColDropChance    = 0.08
	matrixResolveDelay     = 3
	matrixRainGradSteps    = 6
	matrixRainGradCount    = matrixRainGradSteps + 1 // 7 colors
	matrixFinalGradSteps   = 12
	matrixResolveGradSteps = 8
	matrixResolveFrames    = matrixResolveGradSteps + 1 // 9 colors
	matrixResolveFrameDur  = 3
	matrixRowScale         = 2.0
	matrixTailBrightness   = 0.65
	matrixFullHoldMin      = 20
	matrixFullHoldMax      = 45
)

var (
	// MATRIX_SYMBOLS_COMMON (16) + MATRIX_SYMBOLS_KATA (34) from TTE effect_matrix.py.
	matrixSymbols = [50]rune{
		'2', '5', '9', '8', 'Z', '*', ')', ':', '.', '"', '=', '+', '-', '¦', '|', '_',
		'ｦ', 'ｱ', 'ｳ', 'ｴ', 'ｵ', 'ｶ', 'ｷ', 'ｹ', 'ｺ', 'ｻ', 'ｼ', 'ｽ', 'ｾ', 'ｿ', 'ﾀ', 'ﾂ',
		'ﾃ', 'ﾅ', 'ﾆ', 'ﾇ', 'ﾈ', 'ﾊ', 'ﾋ', 'ﾎ', 'ﾏ', 'ﾐ', 'ﾑ', 'ﾒ', 'ﾓ', 'ﾔ', 'ﾕ', 'ﾗ',
		'ﾘ', 'ﾜ',
	}
	matrixDefaultHead  = tarang.MustHex("#dbffdb")
	matrixDefaultRain  = [2]tarang.Color{tarang.MustHex("#92be92"), tarang.MustHex("#185318")}
	matrixDefaultFinal = [2]tarang.Color{tarang.MustHex("#92be92"), tarang.MustHex("#336b33")}
)

type matrixPhase uint8

const (
	matrixPhaseRain matrixPhase = iota
	matrixPhaseFill
	matrixPhaseResolve
)

type matrixCell struct {
	col      int
	homeY    int
	glyphIdx int // -1 for fill cells, >= 0 for input glyphs

	finalColor    tarang.Color
	resolveColors [matrixResolveFrames]tarang.Color

	// Mutable simulation state rewound in Reset.
	visible          bool
	curY             int
	sym              rune
	color            tarang.Color
	isHighlight      bool
	resolving        bool
	resolved         bool
	resolveFrame     int
	resolveTicks     int
	drawResolveFrame int
}

type matrixColumn struct {
	cells []int // top (y=0) to bottom (y=H-1), excluding wide-glyph continuations

	// Mutable simulation state rewound in Reset.
	phase           matrixPhase
	isFull          bool
	dropChance      float64
	pendingStart    int
	vis             []int // visible cell indices: vis[0] is tail/top, vis[len-1] is head/bottom
	baseFallDelay   int
	activeFallDelay int
	length          int
	holdTime        int
}

// Matrix renders falling Matrix digital rain across the canvas, then fills the
// screen and resolves each character into the target text with a radial final
// gradient.
func Matrix(opts ...MatrixOption) tarang.Effect {
	cfg := matrixConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &matrix{
		duration:        cfg.duration,
		gradient:        cfg.gradient,
		customGradient:  cfg.customGradient,
		rainColor:       cfg.rainColor,
		customRainColor: cfg.customRainColor,
		headColor:       cfg.headColor,
		customHeadColor: cfg.customHeadColor,
	}
}

type matrix struct {
	duration        time.Duration
	gradient        tarang.Gradient
	customGradient  bool
	rainColor       tarang.Color
	customRainColor bool
	headColor       tarang.Color
	customHeadColor bool

	target     tarang.Target
	seed       uint64
	unstyled   bool
	totalTicks int

	activeHeadColor tarang.Color
	rainColors      [matrixRainGradCount]tarang.Color
	rainColorCount  int
	darkTailColors  [3]tarang.Color
	darkTailCount   int

	cells           []matrixCell
	cols            []matrixColumn
	colCellBuf      []int // flat backing store for matrixColumn.cells
	colVisBuf       []int // flat backing store for matrixColumn.vis
	gridGlyph       []int // -1 empty, -2 continuation, >=0 glyph index
	pendingCols     []int
	activeCols      []int
	fullCols        []int
	resolvingCells  []int
	spectrumScratch []tarang.Color

	rngPCG *rand.PCG
	rng    *rand.Rand

	// Mutable simulation state rewound in Reset.
	phase        matrixPhase
	columnDelay  int
	resolveDelay int
	rainTicks    int
	rainComplete bool
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init prepares the canvas-wide rain columns, radial final gradient, and
// per-glyph resolve ramps.
func (m *matrix) Init(target tarang.Target, seed uint64) {
	m.target = target
	m.seed = seed
	n := len(target.Glyphs)
	w, h := target.Width, target.Height
	if n == 0 || w <= 0 || h <= 0 {
		m.cells = m.cells[:0]
		m.cols = m.cols[:0]
		m.pendingCols = m.pendingCols[:0]
		m.activeCols = m.activeCols[:0]
		m.fullCols = m.fullCols[:0]
		m.resolvingCells = m.resolvingCells[:0]
		m.totalTicks = 0
		m.Reset()
		return
	}

	m.unstyled = m.customGradient && len(m.gradient.Stops) == 0

	// Resolve head (highlight) color and rain color gradient.
	if m.customHeadColor {
		m.activeHeadColor = m.headColor
	} else {
		m.activeHeadColor = matrixDefaultHead
	}

	rainSteps := [1]int{matrixRainGradSteps}
	var rainTmp [matrixRainGradCount]tarang.Color
	if m.customRainColor {
		if m.rainColor.Set {
			stops := [2]tarang.Color{m.rainColor, tteAdjustBrightness(m.rainColor, 0.45)}
			ramp := tteBuildSpectrum(rainTmp[:0], stops[:], rainSteps[:])
			m.rainColorCount = copy(m.rainColors[:], ramp)
		} else {
			m.rainColorCount = 0
		}
	} else {
		ramp := tteBuildSpectrum(rainTmp[:0], matrixDefaultRain[:], rainSteps[:])
		m.rainColorCount = copy(m.rainColors[:], ramp)
	}

	m.darkTailCount = 0
	if m.rainColorCount > 0 {
		start := max(0, m.rainColorCount-3)
		for i := start; i < m.rainColorCount; i++ {
			m.darkTailColors[m.darkTailCount] = tteAdjustBrightness(m.rainColors[i], matrixTailBrightness)
			m.darkTailCount++
		}
	}

	// Build radial final gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if m.customGradient {
		finalStops = m.gradient.Stops
	} else {
		finalStops = matrixDefaultFinal[:]
	}
	finalSteps := [1]int{matrixFinalGradSteps}
	m.spectrumScratch = tteBuildSpectrum(m.spectrumScratch, finalStops, finalSteps[:])

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if ex := g.X + int(g.Width) - 1; ex > maxX {
			maxX = ex
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	centerX := float64(minX+maxX) / 2.0
	centerY := float64(minY+maxY) / 2.0
	maxDist := math.Hypot(float64(maxX-minX)/2.0, (float64(maxY-minY)/2.0)*matrixRowScale)

	// Map canvas cells to glyph indices, skipping wide-glyph continuations.
	gridSize := w * h
	m.gridGlyph = resizeInts(m.gridGlyph, gridSize)
	for i := range m.gridGlyph {
		m.gridGlyph[i] = -1
	}
	for i, g := range target.Glyphs {
		if g.X < 0 || g.X >= w || g.Y < 0 || g.Y >= h {
			continue
		}
		m.gridGlyph[g.Y*w+g.X] = i
		if g.Width == 2 && g.X+1 < w {
			m.gridGlyph[g.Y*w+g.X+1] = -2
		}
	}

	// Materialize cells and per-column index slices into flat reusable buffers.
	if cap(m.cells) < gridSize {
		m.cells = make([]matrixCell, 0, gridSize)
	} else {
		m.cells = m.cells[:0]
	}
	if cap(m.colCellBuf) < gridSize {
		m.colCellBuf = make([]int, 0, gridSize)
	} else {
		m.colCellBuf = m.colCellBuf[:0]
	}
	if cap(m.colVisBuf) < gridSize {
		m.colVisBuf = make([]int, gridSize)
	} else {
		m.colVisBuf = m.colVisBuf[:gridSize]
	}
	if cap(m.cols) < w {
		m.cols = make([]matrixColumn, 0, w)
	} else {
		m.cols = m.cols[:0]
	}

	var resTmp [matrixResolveFrames]tarang.Color
	resSteps := [1]int{matrixResolveGradSteps}

	visOffset := 0
	for x := range w {
		colStart := len(m.colCellBuf)
		for y := range h {
			gIdx := m.gridGlyph[y*w+x]
			if gIdx == -2 {
				continue
			}
			cellIdx := len(m.cells)
			c := matrixCell{
				col:      x,
				homeY:    y,
				glyphIdx: gIdx,
			}
			if gIdx >= 0 && !m.unstyled {
				g := target.Glyphs[gIdx]
				frac := 0.0
				if maxDist > 0 {
					dist := math.Hypot(float64(g.X)-centerX, (float64(g.Y)-centerY)*matrixRowScale)
					frac = dist / maxDist
				}
				fc := tteSpectrumAt(m.spectrumScratch, frac)
				c.finalColor = fc
				if m.activeHeadColor.Set {
					pair := [2]tarang.Color{m.activeHeadColor, fc}
					ramp := tteBuildSpectrum(resTmp[:0], pair[:], resSteps[:])
					copy(c.resolveColors[:], ramp)
				} else {
					for k := range c.resolveColors {
						c.resolveColors[k] = fc
					}
				}
			}
			m.cells = append(m.cells, c)
			m.colCellBuf = append(m.colCellBuf, cellIdx)
		}
		colLen := len(m.colCellBuf) - colStart
		if colLen == 0 {
			continue
		}
		m.cols = append(m.cols, matrixColumn{
			cells: m.colCellBuf[colStart : colStart+colLen],
			vis:   m.colVisBuf[visOffset : visOffset : visOffset+colLen],
		})
		visOffset += colLen
	}

	numCols := len(m.cols)
	if cap(m.pendingCols) < numCols {
		m.pendingCols = make([]int, 0, numCols)
	} else {
		m.pendingCols = m.pendingCols[:0]
	}
	if cap(m.activeCols) < numCols {
		m.activeCols = make([]int, 0, numCols)
	} else {
		m.activeCols = m.activeCols[:0]
	}
	if cap(m.fullCols) < numCols {
		m.fullCols = make([]int, 0, numCols)
	} else {
		m.fullCols = m.fullCols[:0]
	}
	if cap(m.resolvingCells) < n {
		m.resolvingCells = make([]int, 0, n)
	} else {
		m.resolvingCells = m.resolvingCells[:0]
	}

	if m.rng == nil {
		m.rngPCG = rand.NewPCG(0, 0)
		m.rng = rand.New(m.rngPCG)
	}

	m.totalTicks = 0
	if m.duration > 0 {
		m.Reset()
		const maxDryTicks = 30000
		for !m.done && m.tick < maxDryTicks {
			m.advanceTick()
		}
		m.totalTicks = m.tick
	}
	m.Reset()
}

// Reset rewinds the Matrix simulation to tick 0 without reallocating.
func (m *matrix) Reset() {
	if m.rngPCG != nil {
		m.rngPCG.Seed(m.seed^0x6a09e667f3bcc908, m.seed^0xbb67ae8584caa73b)
	}
	m.phase = matrixPhaseRain
	m.columnDelay = 0
	m.resolveDelay = matrixResolveDelay
	m.rainTicks = 0
	m.rainComplete = false
	m.tick = 0
	m.elapsed = 0
	m.drawnInitial = false
	m.done = len(m.target.Glyphs) == 0 || len(m.cols) == 0

	m.pendingCols = m.pendingCols[:0]
	m.activeCols = m.activeCols[:0]
	m.fullCols = m.fullCols[:0]
	m.resolvingCells = m.resolvingCells[:0]

	for i := range m.cells {
		c := &m.cells[i]
		c.visible = false
		c.curY = c.homeY
		c.sym = 0
		c.color = tarang.Color{}
		c.isHighlight = false
		c.resolving = false
		c.resolved = false
		c.resolveFrame = 0
		c.resolveTicks = 0
		c.drawResolveFrame = 0
	}

	for i := range m.cols {
		m.cols[i].dropChance = matrixColDropChance
		m.setupColumn(i, matrixPhaseRain)
		m.pendingCols = append(m.pendingCols, i)
	}

	// Shuffle pending columns identically to TTE's random.shuffle(self.pending_columns).
	if m.rng != nil {
		for i := len(m.pendingCols) - 1; i > 0; i-- {
			j := m.rng.IntN(i + 1)
			m.pendingCols[i], m.pendingCols[j] = m.pendingCols[j], m.pendingCols[i]
		}
	}
}

func (m *matrix) setupColumn(colIdx int, phase matrixPhase) {
	col := &m.cols[colIdx]
	col.phase = phase
	col.isFull = false
	col.pendingStart = 0
	col.vis = col.vis[:0]
	for _, cellIdx := range col.cells {
		c := &m.cells[cellIdx]
		c.visible = false
		c.curY = c.homeY
	}
	if phase == matrixPhaseFill {
		col.baseFallDelay = matrixFillFallDelayMin + m.rng.IntN(matrixFillFallDelayMax-matrixFillFallDelayMin+1)
	} else {
		col.baseFallDelay = matrixFallDelayMin + m.rng.IntN(matrixFallDelayMax-matrixFallDelayMin+1)
	}
	col.activeFallDelay = 0
	n := len(col.cells)
	if phase == matrixPhaseRain {
		minLen := max(1, int(float64(n)*0.1))
		col.length = minLen + m.rng.IntN(n-minLen+1)
	} else {
		col.length = n
	}
	col.holdTime = 0
	if col.length == n {
		col.holdTime = matrixFullHoldMin + m.rng.IntN(matrixFullHoldMax-matrixFullHoldMin+1)
	}
}

func (m *matrix) randomRainColor() tarang.Color {
	if m.rainColorCount == 0 {
		return tarang.Color{}
	}
	return m.rainColors[m.rng.IntN(m.rainColorCount)]
}

func (m *matrix) randomSymbol() rune {
	return matrixSymbols[m.rng.IntN(len(matrixSymbols))]
}

func (m *matrix) fadeLastCharacter(col *matrixColumn) {
	if len(col.vis) == 0 {
		return
	}
	tail := &m.cells[col.vis[0]]
	if m.darkTailCount > 0 {
		tail.color = m.darkTailColors[m.rng.IntN(m.darkTailCount)]
	} else {
		tail.color = tarang.Color{}
	}
	tail.isHighlight = false
}

func (m *matrix) trimColumn(col *matrixColumn) {
	if len(col.vis) == 0 {
		return
	}
	popped := &m.cells[col.vis[0]]
	popped.visible = false
	copy(col.vis, col.vis[1:])
	col.vis = col.vis[:len(col.vis)-1]
	if len(col.vis) > 1 {
		m.fadeLastCharacter(col)
	}
}

func (m *matrix) dropColumn(col *matrixColumn) {
	h := m.target.Height
	kept := 0
	for _, cellIdx := range col.vis {
		c := &m.cells[cellIdx]
		c.curY++
		if c.curY >= h {
			c.visible = false
		} else {
			col.vis[kept] = cellIdx
			kept++
		}
	}
	col.vis = col.vis[:kept]
}

func (m *matrix) tickColumn(colIdx int) {
	col := &m.cols[colIdx]
	if col.activeFallDelay == 0 {
		if col.pendingStart < len(col.cells) {
			nextIdx := col.cells[col.pendingStart]
			col.pendingStart++
			nextCell := &m.cells[nextIdx]
			nextCell.sym = m.randomSymbol()
			nextCell.color = m.activeHeadColor
			nextCell.isHighlight = true
			if len(col.vis) > 0 {
				prev := &m.cells[col.vis[len(col.vis)-1]]
				prev.color = m.randomRainColor()
				prev.isHighlight = false
			}
			nextCell.visible = true
			col.vis = append(col.vis, nextIdx)
		} else if len(col.vis) > 0 {
			last := &m.cells[col.vis[len(col.vis)-1]]
			if last.isHighlight {
				last.color = m.randomRainColor()
				last.isHighlight = false
			}
			if col.holdTime > 0 {
				col.holdTime--
			} else if col.phase == matrixPhaseRain {
				if m.rng.Float64() < col.dropChance {
					m.dropColumn(col)
				}
				m.trimColumn(col)
			}
		}

		if len(col.vis) > col.length {
			m.trimColumn(col)
		}
		col.activeFallDelay = col.baseFallDelay
	} else {
		col.activeFallDelay--
	}

	// Randomly swap symbol and/or color of visible cells in the column.
	for _, cellIdx := range col.vis {
		c := &m.cells[cellIdx]
		if m.rng.Float64() < matrixSymbolSwapChance {
			c.sym = m.randomSymbol()
		}
		if m.rng.Float64() < matrixColorSwapChance {
			c.color = m.randomRainColor()
			c.isHighlight = false
		}
	}
}

// Step advances the Matrix simulation by dt and draws the current frame.
func (m *matrix) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(m.target.Glyphs) == 0 || len(m.cols) == 0 {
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

	targetTick := tteScaleTargetTick(m.elapsed, m.duration, m.totalTicks)

	if !m.drawnInitial {
		m.advanceTick()
		m.drawnInitial = true
		for m.tick <= targetTick && !m.done {
			m.advanceTick()
		}
		m.render(dst)
		return true, m.done
	}

	if targetTick < m.tick {
		return false, false
	}

	for m.tick <= targetTick && !m.done {
		m.advanceTick()
	}
	m.render(dst)
	return true, m.done
}

func (m *matrix) advanceTick() {
	m.tick++

	switch m.phase {
	case matrixPhaseRain, matrixPhaseFill:
		if m.columnDelay == 0 {
			if m.phase == matrixPhaseRain {
				addCount := 1 + m.rng.IntN(3)
				for range addCount {
					if len(m.pendingCols) == 0 {
						break
					}
					colIdx := m.pendingCols[0]
					copy(m.pendingCols, m.pendingCols[1:])
					m.pendingCols = m.pendingCols[:len(m.pendingCols)-1]
					m.activeCols = append(m.activeCols, colIdx)
				}
				m.columnDelay = matrixColDelayMin + m.rng.IntN(matrixColDelayMax-matrixColDelayMin+1)
			} else {
				m.activeCols = append(m.activeCols, m.pendingCols...)
				m.pendingCols = m.pendingCols[:0]
				m.columnDelay = 1
			}
		} else {
			m.columnDelay--
		}

		for _, colIdx := range m.activeCols {
			m.tickColumn(colIdx)
			col := &m.cols[colIdx]
			if col.pendingStart >= len(col.cells) {
				if col.phase == matrixPhaseFill && !col.isFull {
					m.fullCols = append(m.fullCols, colIdx)
					col.isFull = true
				} else if len(col.vis) == 0 {
					m.setupColumn(colIdx, m.phase)
					m.pendingCols = append(m.pendingCols, colIdx)
				}
			}
		}

		keptCols := 0
		for _, colIdx := range m.activeCols {
			if len(m.cols[colIdx].vis) > 0 {
				m.activeCols[keptCols] = colIdx
				keptCols++
			}
		}
		m.activeCols = m.activeCols[:keptCols]

		if m.phase == matrixPhaseFill && len(m.pendingCols) == 0 {
			allFillReady := true
			for _, colIdx := range m.activeCols {
				col := &m.cols[colIdx]
				if col.pendingStart < len(col.cells) || col.phase != matrixPhaseFill {
					allFillReady = false
					break
				}
			}
			if allFillReady {
				m.phase = matrixPhaseResolve
				m.activeCols = m.activeCols[:0]
			}
		}

		if m.phase == matrixPhaseRain && m.rainTicks > matrixRainTimeTicks {
			m.rainComplete = true
			m.phase = matrixPhaseFill
			for _, colIdx := range m.activeCols {
				m.cols[colIdx].holdTime = 0
				m.cols[colIdx].dropChance = 1.0
			}
			for _, colIdx := range m.pendingCols {
				m.setupColumn(colIdx, matrixPhaseFill)
			}
		}
		m.rainTicks++

	case matrixPhaseResolve:
		for _, colIdx := range m.fullCols {
			m.tickColumn(colIdx)
			col := &m.cols[colIdx]
			if len(col.vis) > 0 {
				if m.resolveDelay == 0 {
					popCount := 1 + m.rng.IntN(4)
					for range popCount {
						if len(col.vis) == 0 {
							break
						}
						k := m.rng.IntN(len(col.vis))
						cellIdx := col.vis[k]
						copy(col.vis[k:], col.vis[k+1:])
						col.vis = col.vis[:len(col.vis)-1]

						c := &m.cells[cellIdx]
						if c.glyphIdx >= 0 {
							c.resolving = true
							c.resolveFrame = 0
							c.resolveTicks = 0
							c.drawResolveFrame = 0
							m.resolvingCells = append(m.resolvingCells, cellIdx)
						} else {
							c.visible = false
						}
					}
					m.resolveDelay = matrixResolveDelay
				} else {
					m.resolveDelay--
				}
			}
		}

		keptFull := 0
		for _, colIdx := range m.fullCols {
			if len(m.cols[colIdx].vis) > 0 {
				m.fullCols[keptFull] = colIdx
				keptFull++
			}
		}
		m.fullCols = m.fullCols[:keptFull]
	}

	// Step resolving glyph scenes (9 frames x 3 ticks = 27 ticks).
	keptRes := 0
	for _, cellIdx := range m.resolvingCells {
		c := &m.cells[cellIdx]
		c.drawResolveFrame = c.resolveFrame
		c.resolveTicks++
		if c.resolveTicks >= matrixResolveFrameDur {
			c.resolveTicks = 0
			c.resolveFrame++
			if c.resolveFrame >= matrixResolveFrames {
				c.resolving = false
				c.resolved = true
				c.resolveFrame = 0
				continue
			}
		}
		m.resolvingCells[keptRes] = cellIdx
		keptRes++
	}
	m.resolvingCells = m.resolvingCells[:keptRes]

	if len(m.fullCols) == 0 &&
		len(m.activeCols) == 0 &&
		len(m.resolvingCells) == 0 &&
		len(m.pendingCols) == 0 &&
		m.rainComplete {
		m.done = true
	}
}

func (m *matrix) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	// First pass: falling rain symbols.
	for i := range m.cells {
		c := &m.cells[i]
		if !c.visible || c.resolving || c.resolved {
			continue
		}
		dst.SetRune(c.col, c.curY, c.sym, tarang.Style{FG: c.color})
	}
	// Second pass: resolving and settled input glyphs.
	for i := range m.cells {
		c := &m.cells[i]
		if !c.visible || c.glyphIdx < 0 {
			continue
		}
		if c.resolving {
			var st tarang.Style
			if !m.unstyled {
				st.FG = c.resolveColors[c.drawResolveFrame]
			}
			dst.SetGlyph(c.col, c.homeY, m.target.Glyphs[c.glyphIdx], st)
		} else if c.resolved {
			var st tarang.Style
			if !m.unstyled {
				st.FG = c.finalColor
			}
			dst.SetGlyph(c.col, c.homeY, m.target.Glyphs[c.glyphIdx], st)
		}
	}
}
