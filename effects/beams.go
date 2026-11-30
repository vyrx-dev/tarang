package effects

import (
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BeamsOption configures a [Beams] effect.
type BeamsOption func(*beamsConfig)

type beamsConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	color          tarang.Color
	customColor    bool
}

// WithBeamsDuration scales the beams and final diagonal wipe to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithBeamsDuration(d time.Duration) BeamsOption {
	return func(c *beamsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBeamsGradient sets the vertical color ramp settled glyphs brighten into.
//
// An empty gradient renders settled glyphs unstyled.
func WithBeamsGradient(g tarang.Gradient) BeamsOption {
	return func(c *beamsConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithBeamsColor sets the leading color of the beam gradient flash.
func WithBeamsColor(c tarang.Color) BeamsOption {
	return func(cfg *beamsConfig) {
		cfg.color = c
		cfg.customColor = true
	}
}

// TTE BeamsConfig defaults.
const (
	beamDelayFrames     = 6
	beamRowSpeedMin     = 15 // tenths of a cell per tick (1.5)
	beamRowSpeedMax     = 60 // tenths of a cell per tick (6.0)
	beamColSpeedMin     = 9  // tenths of a cell per tick (0.9)
	beamColSpeedMax     = 15 // tenths of a cell per tick (1.5)
	beamGradFrames      = 2
	beamFadeSteps       = 10
	beamFadeFrames      = 2
	beamFinalGradSteps  = 12
	beamFinalGradFrames = 4
	beamFinalWipeSpeed  = 3
	beamBrightFactor    = 0.3
	beamSceneLen        = 9 + beamFadeSteps + 1 // 9 beam frames + 11 fade frames
	beamBrightenLen     = beamFadeSteps + 1     // 11 brighten frames
)

var (
	beamDefaultFinalStops = [3]tarang.Color{
		tarang.MustHex("#8A008A"),
		tarang.MustHex("#00D1FF"),
		tarang.MustHex("#FFFFFF"),
	}
	beamDefaultBeamStops = [3]tarang.Color{
		tarang.MustHex("#FFFFFF"),
		tarang.MustHex("#00D1FF"),
		tarang.MustHex("#8A008A"),
	}
	beamGradSteps = [2]int{2, 6}

	// cyclic_distribution(9 beam colors, 3 row symbols) -> 3 each.
	beamRowSymbols = [9]rune{'▂', '▂', '▂', '▁', '▁', '▁', '_', '_', '_'}
	// cyclic_distribution(9 beam colors, 4 col symbols) -> 3, 2, 2, 2.
	beamColSymbols = [9]rune{'▌', '▌', '▌', '▍', '▍', '▎', '▎', '▏', '▏'}
)

type beamPhase uint8

const (
	beamPhaseBeams beamPhase = iota
	beamPhaseFinalWipe
	beamPhaseComplete
)

type beamScene uint8

const (
	beamSceneNone beamScene = iota
	beamSceneRow
	beamSceneCol
	beamSceneBrighten
)

type beamCell struct {
	x, y           int
	glyphIdx       int // -1 = fill cell, -2 = wide continuation (skipped), >= 0 = target.Glyphs index
	finalColor     tarang.Color
	fadeColors     [beamFadeSteps + 1]tarang.Color
	brightenColors [beamFadeSteps + 1]tarang.Color

	// Mutable simulation state (rewound in Reset).
	visible      bool
	scene        beamScene
	sceneFrame   int
	sceneTicks   int
	drawScene    beamScene
	drawFrame    int
	settledDim   bool
	settledFinal bool
}

type beamGroup struct {
	start   int
	length  int
	isRow   bool
	speed   float64
	nextIdx int
	counter float64
}

// Beams creates row and column light beams that sweep across the canvas,
// leaving dimmed characters behind before a diagonal brighten wipe reveals
// the final gradient.
func Beams(opts ...BeamsOption) tarang.Effect {
	cfg := beamsConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &beams{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		color:          cfg.color,
		customColor:    cfg.customColor,
	}
}

type beams struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	color          tarang.Color
	customColor    bool

	target     tarang.Target
	width      int
	height     int
	unstyled   bool
	beamColors [9]tarang.Color
	totalTicks int // computed only when duration > 0

	cells           []beamCell
	groupCells      []int
	groups          []beamGroup
	batchSizes      []uint8
	wipeCells       []int
	wipeGroupEnds   []int
	activeGroups    []int
	activeCells     []int
	inActive        []bool
	spectrumScratch []tarang.Color
	diagScratch     []beamDiagItem

	// Simulation state (rewound in Reset).
	phase         beamPhase
	delay         int
	pendingHead   int
	batchIdx      int
	wipeNextGroup int
	tick          int
	elapsed       time.Duration
	drawnInitial  bool
	done          bool
}

type beamDiagItem struct {
	diag int
	cell int
}

// Init builds the canvas cell grid, shuffled row/column beam groups, diagonal
// wipe groups, and per-cell fade/brighten color ramps.
func (b *beams) Init(target tarang.Target, seed uint64) {
	b.target = target
	b.width = target.Width
	b.height = target.Height
	nGlyphs := len(target.Glyphs)
	if nGlyphs == 0 || b.width <= 0 || b.height <= 0 {
		b.cells = b.cells[:0]
		b.groups = b.groups[:0]
		b.wipeCells = b.wipeCells[:0]
		b.wipeGroupEnds = b.wipeGroupEnds[:0]
		b.totalTicks = 0
		b.Reset()
		return
	}

	b.unstyled = b.customGradient && len(b.gradient.Stops) == 0

	// Build 9-color beam gradient (#ffffff -> #00d1ff -> #8a008a, steps=(2, 6)).
	beamStops := beamDefaultBeamStops
	if b.customColor {
		beamStops[0] = b.color
	}
	b.spectrumScratch = tteBuildSpectrum(b.spectrumScratch, beamStops[:], beamGradSteps[:])
	for i := range b.beamColors {
		if i < len(b.spectrumScratch) {
			b.beamColors[i] = b.spectrumScratch[i]
		}
	}

	// Build final vertical gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if b.customGradient {
		finalStops = b.gradient.Stops
	} else {
		finalStops = beamDefaultFinalStops[:]
	}
	steps := [1]int{beamFinalGradSteps}
	b.spectrumScratch = tteBuildSpectrum(b.spectrumScratch, finalStops, steps[:])

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	rowSpan := maxY - minY

	// Allocate/reuse canvas cell grid.
	gridLen := b.width * b.height
	if cap(b.cells) < gridLen {
		b.cells = make([]beamCell, gridLen)
	} else {
		b.cells = b.cells[:gridLen]
	}
	for y := range b.height {
		rowOff := y * b.width
		for x := range b.width {
			c := &b.cells[rowOff+x]
			*c = beamCell{
				x:        x,
				y:        y,
				glyphIdx: -1,
			}
		}
	}

	// Place glyphs and mark wide-glyph continuation cells so beams skip them.
	var tmpRamp [beamFadeSteps + 1]tarang.Color
	for i, g := range target.Glyphs {
		if g.X < 0 || g.X >= b.width || g.Y < 0 || g.Y >= b.height {
			continue
		}
		idx := g.Y*b.width + g.X
		c := &b.cells[idx]
		c.glyphIdx = i
		if !b.unstyled {
			frac := 0.0
			if rowSpan > 0 {
				// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
				frac = float64(maxY-g.Y) / float64(rowSpan)
			}
			fc := tteSpectrumAt(b.spectrumScratch, frac)
			dim := tteAdjustBrightness(fc, beamBrightFactor)
			c.finalColor = fc

			pairFade := [2]tarang.Color{fc, dim}
			pairBright := [2]tarang.Color{dim, fc}
			fadeSteps := [1]int{beamFadeSteps}
			ramp := tteBuildSpectrum(tmpRamp[:0], pairFade[:], fadeSteps[:])
			copy(c.fadeColors[:], ramp)
			ramp = tteBuildSpectrum(tmpRamp[:0], pairBright[:], fadeSteps[:])
			copy(c.brightenColors[:], ramp)
		}
		if g.Width == 2 && g.X+1 < b.width {
			b.cells[idx+1].glyphIdx = -2
		}
	}

	rng := newRNG(seed)

	// Build row and column beam groups over all non-continuation canvas cells.
	b.groupCells = b.groupCells[:0]
	b.groups = b.groups[:0]

	for y := range b.height {
		start := len(b.groupCells)
		rowOff := y * b.width
		for x := range b.width {
			if b.cells[rowOff+x].glyphIdx != -2 {
				b.groupCells = append(b.groupCells, rowOff+x)
			}
		}
		length := len(b.groupCells) - start
		if length == 0 {
			continue
		}
		speed := float64(beamRowSpeedMin+rng.IntN(beamRowSpeedMax-beamRowSpeedMin+1)) * 0.1
		if rng.IntN(2) == 1 {
			slices.Reverse(b.groupCells[start : start+length])
		}
		b.groups = append(b.groups, beamGroup{
			start:  start,
			length: length,
			isRow:  true,
			speed:  speed,
		})
	}

	for x := range b.width {
		start := len(b.groupCells)
		for y := b.height - 1; y >= 0; y-- {
			idx := y*b.width + x
			if b.cells[idx].glyphIdx != -2 {
				b.groupCells = append(b.groupCells, idx)
			}
		}
		length := len(b.groupCells) - start
		if length == 0 {
			continue
		}
		speed := float64(beamColSpeedMin+rng.IntN(beamColSpeedMax-beamColSpeedMin+1)) * 0.1
		if rng.IntN(2) == 1 {
			slices.Reverse(b.groupCells[start : start+length])
		}
		b.groups = append(b.groups, beamGroup{
			start:  start,
			length: length,
			isRow:  false,
			speed:  speed,
		})
	}

	// Shuffle all row and column groups together.
	for i := len(b.groups) - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		b.groups[i], b.groups[j] = b.groups[j], b.groups[i]
	}

	// Precompute batch sizes (random 1..5 per wave) so Reset/Step stay zero-alloc.
	b.batchSizes = b.batchSizes[:0]
	for rem := len(b.groups); rem > 0; {
		n := 1 + rng.IntN(5)
		b.batchSizes = append(b.batchSizes, uint8(n))
		rem -= n
	}

	// Build diagonal top-left to bottom-right groups for non-fill text glyphs.
	b.diagScratch = b.diagScratch[:0]
	for idx := range b.cells {
		if b.cells[idx].glyphIdx >= 0 {
			b.diagScratch = append(b.diagScratch, beamDiagItem{
				diag: b.cells[idx].x + b.cells[idx].y,
				cell: idx,
			})
		}
	}
	slices.SortStableFunc(b.diagScratch, func(a, c beamDiagItem) int {
		if a.diag != c.diag {
			if a.diag < c.diag {
				return -1
			}
			return 1
		}
		return a.cell - c.cell
	})
	b.wipeCells = b.wipeCells[:0]
	b.wipeGroupEnds = b.wipeGroupEnds[:0]
	for i, item := range b.diagScratch {
		b.wipeCells = append(b.wipeCells, item.cell)
		if i+1 == len(b.diagScratch) || b.diagScratch[i+1].diag != item.diag {
			b.wipeGroupEnds = append(b.wipeGroupEnds, len(b.wipeCells))
		}
	}

	// Preallocate active tracking buffers for zero-alloc Step/Reset.
	if cap(b.activeGroups) < len(b.groups) {
		b.activeGroups = make([]int, 0, len(b.groups))
	} else {
		b.activeGroups = b.activeGroups[:0]
	}
	if cap(b.activeCells) < gridLen {
		b.activeCells = make([]int, 0, gridLen)
	} else {
		b.activeCells = b.activeCells[:0]
	}
	if cap(b.inActive) < gridLen {
		b.inActive = make([]bool, gridLen)
	} else {
		b.inActive = b.inActive[:gridLen]
	}

	b.totalTicks = 0
	if b.duration > 0 {
		b.Reset()
		const maxDryTicks = 20000
		for !b.done && b.tick < maxDryTicks {
			b.advanceTick()
		}
		b.totalTicks = b.tick
	}
	b.Reset()
}

// Reset rewinds the beams simulation to frame 0 without reallocating.
func (b *beams) Reset() {
	b.phase = beamPhaseBeams
	b.delay = 0
	b.pendingHead = 0
	b.batchIdx = 0
	b.wipeNextGroup = 0
	b.tick = 0
	b.elapsed = 0
	b.drawnInitial = false
	b.done = len(b.cells) == 0

	b.activeGroups = b.activeGroups[:0]
	b.activeCells = b.activeCells[:0]
	clear(b.inActive)

	for i := range b.groups {
		b.groups[i].nextIdx = 0
		b.groups[i].counter = 0
	}
	for i := range b.cells {
		c := &b.cells[i]
		c.visible = false
		c.scene = beamSceneNone
		c.sceneFrame = 0
		c.sceneTicks = 0
		c.drawScene = beamSceneNone
		c.drawFrame = 0
		c.settledDim = false
		c.settledFinal = false
	}
}

// Step advances the beams simulation by dt and renders the current frame.
func (b *beams) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.cells) == 0 {
		if b.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.drawnInitial = true
		return true, true
	}

	if b.done && b.drawnInitial {
		return false, true
	}

	if dt > 0 {
		b.elapsed += dt
	}

	targetTick := tteScaleTargetTick(b.elapsed, b.duration, b.totalTicks)

	if !b.drawnInitial {
		b.advanceTick()
		b.drawnInitial = true
		for b.tick <= targetTick && !b.done {
			b.advanceTick()
		}
		b.render(dst)
		return true, b.done
	}

	if targetTick < b.tick {
		return false, false
	}

	for b.tick <= targetTick && !b.done {
		b.advanceTick()
	}
	b.render(dst)
	return true, b.done
}

func (b *beams) activateCell(cellIdx int, scene beamScene) {
	c := &b.cells[cellIdx]
	c.visible = true
	c.scene = scene
	c.sceneFrame = 0
	c.sceneTicks = 0
	c.drawScene = scene
	c.drawFrame = 0
	if !b.inActive[cellIdx] {
		b.inActive[cellIdx] = true
		b.activeCells = append(b.activeCells, cellIdx)
	}
}

func (b *beams) advanceTick() {
	b.tick++

	switch b.phase {
	case beamPhaseBeams:
		if b.delay == 0 {
			if b.pendingHead < len(b.groups) && b.batchIdx < len(b.batchSizes) {
				batch := int(b.batchSizes[b.batchIdx])
				b.batchIdx++
				for range batch {
					if b.pendingHead >= len(b.groups) {
						break
					}
					b.activeGroups = append(b.activeGroups, b.pendingHead)
					b.pendingHead++
				}
			}
			b.delay = beamDelayFrames
		} else {
			b.delay--
		}

		// Advance active beam groups and compact finished ones in-place.
		keptGroups := 0
		for _, gIdx := range b.activeGroups {
			g := &b.groups[gIdx]
			g.counter += g.speed
			steps := int(g.counter)
			scene := beamSceneCol
			if g.isRow {
				scene = beamSceneRow
			}
			for range steps {
				if g.nextIdx >= g.length {
					break
				}
				g.counter -= 1.0
				cellIdx := b.groupCells[g.start+g.nextIdx]
				g.nextIdx++
				b.activateCell(cellIdx, scene)
			}
			if g.nextIdx < g.length {
				b.activeGroups[keptGroups] = gIdx
				keptGroups++
			}
		}
		b.activeGroups = b.activeGroups[:keptGroups]

		if b.pendingHead >= len(b.groups) && len(b.activeGroups) == 0 && len(b.activeCells) == 0 {
			b.phase = beamPhaseFinalWipe
		}

	case beamPhaseFinalWipe:
		if b.wipeNextGroup < len(b.wipeGroupEnds) {
			for range beamFinalWipeSpeed {
				if b.wipeNextGroup >= len(b.wipeGroupEnds) {
					break
				}
				start := 0
				if b.wipeNextGroup > 0 {
					start = b.wipeGroupEnds[b.wipeNextGroup-1]
				}
				end := b.wipeGroupEnds[b.wipeNextGroup]
				b.wipeNextGroup++
				for _, cellIdx := range b.wipeCells[start:end] {
					b.activateCell(cellIdx, beamSceneBrighten)
				}
			}
		} else {
			b.phase = beamPhaseComplete
		}
	}

	// Step all active cell scenes and compact finished ones in-place.
	keptCells := 0
	for _, cellIdx := range b.activeCells {
		c := &b.cells[cellIdx]
		c.drawScene = c.scene
		c.drawFrame = c.sceneFrame

		var frameDur, totalFrames int
		if c.scene == beamSceneBrighten {
			frameDur = beamFinalGradFrames
			totalFrames = beamBrightenLen
		} else {
			if c.sceneFrame < 9 {
				frameDur = beamGradFrames
			} else {
				frameDur = beamFadeFrames
			}
			totalFrames = beamSceneLen
		}

		c.sceneTicks++
		if c.sceneTicks >= frameDur {
			c.sceneTicks = 0
			c.sceneFrame++
			if c.sceneFrame >= totalFrames {
				if c.scene == beamSceneBrighten {
					c.settledFinal = true
				} else {
					c.settledDim = true
				}
				c.scene = beamSceneNone
				c.sceneFrame = 0
				b.inActive[cellIdx] = false
				continue
			}
		}
		b.activeCells[keptCells] = cellIdx
		keptCells++
	}
	b.activeCells = b.activeCells[:keptCells]

	if b.phase == beamPhaseComplete && len(b.activeCells) == 0 {
		b.done = true
	}
}

func (b *beams) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range b.cells {
		c := &b.cells[i]
		if !c.visible {
			continue
		}
		switch c.drawScene {
		case beamSceneRow:
			if c.drawFrame < 9 {
				dst.SetRune(c.x, c.y, beamRowSymbols[c.drawFrame], tarang.Style{FG: b.beamColors[c.drawFrame]})
				continue
			}
			if c.glyphIdx >= 0 {
				var st tarang.Style
				if !b.unstyled {
					st.FG = c.fadeColors[c.drawFrame-9]
				}
				dst.SetGlyph(c.x, c.y, b.target.Glyphs[c.glyphIdx], st)
			}
		case beamSceneCol:
			if c.drawFrame < 9 {
				dst.SetRune(c.x, c.y, beamColSymbols[c.drawFrame], tarang.Style{FG: b.beamColors[c.drawFrame]})
				continue
			}
			if c.glyphIdx >= 0 {
				var st tarang.Style
				if !b.unstyled {
					st.FG = c.fadeColors[c.drawFrame-9]
				}
				dst.SetGlyph(c.x, c.y, b.target.Glyphs[c.glyphIdx], st)
			}
		case beamSceneBrighten:
			if c.glyphIdx >= 0 {
				var st tarang.Style
				if !b.unstyled {
					st.FG = c.brightenColors[c.drawFrame]
				}
				dst.SetGlyph(c.x, c.y, b.target.Glyphs[c.glyphIdx], st)
			}
		default:
			if c.glyphIdx >= 0 {
				var st tarang.Style
				if !b.unstyled {
					if c.settledFinal {
						st.FG = c.finalColor
					} else if c.settledDim {
						st.FG = c.fadeColors[beamFadeSteps]
					}
				}
				dst.SetGlyph(c.x, c.y, b.target.Glyphs[c.glyphIdx], st)
			}
		}
	}
}
