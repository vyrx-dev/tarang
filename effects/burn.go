package effects

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BurnOption configures a [Burn] effect.
type BurnOption func(*burnConfig)

type burnConfig struct {
	duration            time.Duration
	gradient            tarang.Gradient
	customGradient      bool
	flameGradient       tarang.Gradient
	customFlameGradient bool
}

// WithBurnDuration scales the burn animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithBurnDuration(d time.Duration) BurnOption {
	return func(c *burnConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBurnGradient sets the vertical color ramp cooled glyphs are revealed in.
//
// An empty gradient renders cooled glyphs unstyled.
func WithBurnGradient(g tarang.Gradient) BurnOption {
	return func(c *burnConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithBurnFlameGradient sets the color ramp cycled by burning flame glyphs.
//
// An empty gradient renders flame glyphs unstyled.
func WithBurnFlameGradient(g tarang.Gradient) BurnOption {
	return func(c *burnConfig) {
		c.flameGradient = g
		c.customFlameGradient = true
	}
}

// TTE BurnConfig defaults.
const (
	burnFlameSteps     = 10
	burnFrameDur       = 4
	burnCoolSteps      = 8
	burnCoolFrames     = burnCoolSteps + 1
	burnFinalGradSteps = 12
	burnSmokeSteps     = 9
	burnSmokeFrames    = burnSmokeSteps + 1
	burnSmokeFrameDur  = 10
	burnSmokeSpeed     = 0.5
	burnSmokeChance    = 0.5
	burnSmokePoolMax   = 2000
	burnRowScale       = 2.0
)

var (
	burnStartingColor = tarang.MustHex("#837373")
	burnDefaultFlame  = [5]tarang.Color{
		tarang.MustHex("#ffffff"),
		tarang.MustHex("#fff75d"),
		tarang.MustHex("#fe650d"),
		tarang.MustHex("#8A003C"),
		tarang.MustHex("#510100"),
	}
	burnDefaultFinal = [2]tarang.Color{
		tarang.MustHex("#00c3ff"),
		tarang.MustHex("#ffff1c"),
	}
	burnSmokeStart   = tarang.MustHex("#504F4F")
	burnSmokeEnd     = tarang.MustHex("#C7C7C7")
	burnCharOrder    = [9]rune{'\'', '.', '▖', '▙', '█', '▜', '▀', '▝', '.'}
	burnSmokeSymbols = [6]rune{'.', ',', '\'', '`', '#', '*'}
)

type burnGlyphState uint8

const (
	burnStateWaiting burnGlyphState = iota
	burnStateBurning
	burnStateCooling
	burnStateSettled
)

type burnFlameFrame struct {
	sym   rune
	color tarang.Color
}

type burnGlyph struct {
	x, y       int
	finalColor tarang.Color
	coolColors [burnCoolFrames]tarang.Color

	// Mutable simulation state (rewound in Reset).
	state      burnGlyphState
	sceneFrame int
	sceneTicks int
	drawState  burnGlyphState
	drawFrame  int
}

type burnSmoke struct {
	sym rune

	// Mutable simulation state (rewound in Reset).
	active     bool
	startX     float64
	startY     float64
	endX       float64
	endY       float64
	cellX      int
	cellY      int
	pathStep   int
	pathMax    int
	pathActive bool
	sceneFrame int
	sceneTicks int
	drawFrame  int
}

type burnNode struct {
	x, y int
	w    int
}

// Burn ignites the text along a spanning tree and lets the fire consume each
// glyph with rising smoke before cooling into the final vertical gradient.
func Burn(opts ...BurnOption) tarang.Effect {
	cfg := burnConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &burn{
		duration:            cfg.duration,
		gradient:            cfg.gradient,
		customGradient:      cfg.customGradient,
		flameGradient:       cfg.flameGradient,
		customFlameGradient: cfg.customFlameGradient,
	}
}

type burn struct {
	duration            time.Duration
	gradient            tarang.Gradient
	customGradient      bool
	flameGradient       tarang.Gradient
	customFlameGradient bool

	target        tarang.Target
	seed          uint64
	unstyled      bool
	unstyledFlame bool
	totalTicks    int // computed only when duration > 0

	burnFrames  []burnFlameFrame
	smokeColors [burnSmokeFrames]tarang.Color
	glyphs      []burnGlyph
	linkOrder   []int // spanning tree order; < len(glyphs) is a burnable glyph
	smokePool   []burnSmoke

	// Reusable scratch/runtime buffers (zero allocs in Reset/Step).
	activeGlyphs    []int
	smokeFree       []int
	activeSmoke     []int
	spectrumScratch []tarang.Color
	boxGridScratch  []int
	nodesScratch    []burnNode
	visitedScratch  []bool
	edgeScratch     []int

	rngPCG *rand.PCG
	rng    *rand.Rand

	// Mutable simulation state (rewound in Reset).
	linkHead     int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init builds the vertical final gradient, flame frames, PrimsSimple spanning
// tree, and preallocated smoke particle pool.
func (b *burn) Init(target tarang.Target, seed uint64) {
	b.target = target
	b.seed = seed
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		b.glyphs = b.glyphs[:0]
		b.linkOrder = b.linkOrder[:0]
		b.smokePool = b.smokePool[:0]
		b.totalTicks = 0
		b.Reset()
		return
	}

	b.unstyled = b.customGradient && len(b.gradient.Stops) == 0
	b.unstyledFlame = b.customFlameGradient && len(b.flameGradient.Stops) == 0

	// Precompute smoke fade gradient (#504F4F -> #C7C7C7, steps=9 => 10 colors).
	smokePair := [2]tarang.Color{burnSmokeStart, burnSmokeEnd}
	smokeSteps := [1]int{burnSmokeSteps}
	b.spectrumScratch = tteBuildSpectrum(b.spectrumScratch, smokePair[:], smokeSteps[:])
	copy(b.smokeColors[:], b.spectrumScratch)

	// Build flame frames via TTE's cyclic_distribution.
	emberColor := burnDefaultFlame[len(burnDefaultFlame)-1]
	b.burnFrames = b.burnFrames[:0]
	if b.unstyledFlame {
		for _, sym := range burnCharOrder {
			b.burnFrames = append(b.burnFrames, burnFlameFrame{sym: sym})
		}
	} else {
		var flameStops []tarang.Color
		if b.customFlameGradient {
			flameStops = b.flameGradient.Stops
		} else {
			flameStops = burnDefaultFlame[:]
		}
		fSteps := [1]int{burnFlameSteps}
		b.spectrumScratch = tteBuildSpectrum(b.spectrumScratch, flameStops, fSteps[:])
		if len(b.spectrumScratch) > 0 {
			emberColor = b.spectrumScratch[len(b.spectrumScratch)-1]
		}
		b.appendBurnFrames(b.spectrumScratch)
	}

	// Build vertical final gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if b.customGradient {
		finalStops = b.gradient.Stops
	} else {
		finalStops = burnDefaultFinal[:]
	}
	finalSteps := [1]int{burnFinalGradSteps}
	b.spectrumScratch = tteBuildSpectrum(b.spectrumScratch, finalStops, finalSteps[:])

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
	rowSpan := maxY - minY

	if cap(b.glyphs) < n {
		b.glyphs = make([]burnGlyph, n)
	} else {
		b.glyphs = b.glyphs[:n]
	}

	var coolTmp [burnCoolFrames]tarang.Color
	coolSteps := [1]int{burnCoolSteps}
	for i, g := range target.Glyphs {
		bg := &b.glyphs[i]
		*bg = burnGlyph{x: g.X, y: g.Y}
		if !b.unstyled {
			frac := 0.0
			if rowSpan > 0 {
				// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
				frac = float64(maxY-g.Y) / float64(rowSpan)
			}
			fc := tteSpectrumAt(b.spectrumScratch, frac)
			bg.finalColor = fc
			pair := [2]tarang.Color{emberColor, fc}
			ramp := tteBuildSpectrum(coolTmp[:0], pair[:], coolSteps[:])
			copy(bg.coolColors[:], ramp)
		}
	}

	initRNG := newRNG(seed)

	// Preallocate smoke particle pool with random symbols matching TTE.
	poolCap := min(n, burnSmokePoolMax)
	if cap(b.smokePool) < poolCap {
		b.smokePool = make([]burnSmoke, poolCap)
	} else {
		b.smokePool = b.smokePool[:poolCap]
	}
	for i := range poolCap {
		b.smokePool[i] = burnSmoke{
			sym: burnSmokeSymbols[initRNG.IntN(len(burnSmokeSymbols))],
		}
	}

	// Build PrimsSimple spanning tree within text bounds (including inner spaces).
	b.buildSpanningTree(target.Glyphs, minX, maxX, minY, maxY, initRNG)

	// Preallocate runtime slices for zero-alloc Reset/Step.
	if cap(b.activeGlyphs) < n {
		b.activeGlyphs = make([]int, 0, n)
	} else {
		b.activeGlyphs = b.activeGlyphs[:0]
	}
	if cap(b.smokeFree) < poolCap {
		b.smokeFree = make([]int, 0, poolCap)
	} else {
		b.smokeFree = b.smokeFree[:0]
	}
	if cap(b.activeSmoke) < poolCap {
		b.activeSmoke = make([]int, 0, poolCap)
	} else {
		b.activeSmoke = b.activeSmoke[:0]
	}

	if b.rng == nil {
		b.rngPCG = rand.NewPCG(0, 0)
		b.rng = rand.New(b.rngPCG)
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

func (b *burn) appendBurnFrames(colors []tarang.Color) {
	nSyms := len(burnCharOrder)
	nColors := len(colors)
	if nColors == 0 {
		return
	}
	if nSyms >= nColors {
		repeatFactor := nSyms / nColors
		overflowCount := nSyms % nColors
		overflowUsed := false
		cIdx := 0
		curRepeat := 0
		for _, sym := range burnCharOrder {
			if curRepeat >= repeatFactor {
				if overflowCount > 0 {
					if overflowUsed {
						cIdx++
						curRepeat = 0
						overflowUsed = false
					} else {
						overflowUsed = true
						overflowCount--
					}
				} else {
					cIdx++
					curRepeat = 0
				}
			}
			curRepeat++
			b.burnFrames = append(b.burnFrames, burnFlameFrame{sym: sym, color: colors[cIdx]})
		}
		return
	}

	repeatFactor := nColors / nSyms
	overflowCount := nColors % nSyms
	overflowUsed := false
	sIdx := 0
	curRepeat := 0
	for _, col := range colors {
		if curRepeat >= repeatFactor {
			if overflowCount > 0 {
				if overflowUsed {
					sIdx++
					curRepeat = 0
					overflowUsed = false
				} else {
					overflowUsed = true
					overflowCount--
				}
			} else {
				sIdx++
				curRepeat = 0
			}
		}
		curRepeat++
		b.burnFrames = append(b.burnFrames, burnFlameFrame{sym: burnCharOrder[sIdx], color: col})
	}
}

func (b *burn) buildSpanningTree(glyphs []tarang.Glyph, minX, maxX, minY, maxY int, rng *rand.Rand) {
	n := len(glyphs)
	boxW := maxX - minX + 1
	boxH := maxY - minY + 1
	gridSize := boxW * boxH

	b.boxGridScratch = resizeInts(b.boxGridScratch, gridSize)
	for i := range b.boxGridScratch {
		b.boxGridScratch[i] = -1
	}

	b.nodesScratch = b.nodesScratch[:0]
	for i, g := range glyphs {
		bx := g.X - minX
		by := g.Y - minY
		w := max(1, int(g.Width))
		b.nodesScratch = append(b.nodesScratch, burnNode{x: bx, y: by, w: w})
		if bx >= 0 && bx < boxW && by >= 0 && by < boxH {
			b.boxGridScratch[by*boxW+bx] = i
			if w == 2 && bx+1 < boxW {
				b.boxGridScratch[by*boxW+bx+1] = i
			}
		}
	}

	for by := range boxH {
		rowOff := by * boxW
		for bx := range boxW {
			if b.boxGridScratch[rowOff+bx] == -1 {
				id := len(b.nodesScratch)
				b.boxGridScratch[rowOff+bx] = id
				b.nodesScratch = append(b.nodesScratch, burnNode{x: bx, y: by, w: 1})
			}
		}
	}

	totalNodes := len(b.nodesScratch)
	if cap(b.visitedScratch) < totalNodes {
		b.visitedScratch = make([]bool, totalNodes)
	} else {
		b.visitedScratch = b.visitedScratch[:totalNodes]
		clear(b.visitedScratch)
	}

	b.linkOrder = b.linkOrder[:0]
	b.edgeScratch = b.edgeScratch[:0]

	startNode := max(0, b.boxGridScratch[rng.IntN(boxH)*boxW+rng.IntN(boxW)])
	b.visitedScratch[startNode] = true
	b.linkOrder = append(b.linkOrder, startNode)
	b.edgeScratch = append(b.edgeScratch, startNode)

	var nbBuf [4]int
	collectNeighbors := func(nodeID int) int {
		nd := b.nodesScratch[nodeID]
		count := 0
		tryAdd := func(nx, ny int) {
			if nx < 0 || nx >= boxW || ny < 0 || ny >= boxH {
				return
			}
			nid := b.boxGridScratch[ny*boxW+nx]
			if nid < 0 || nid == nodeID || b.visitedScratch[nid] {
				return
			}
			for k := range count {
				if nbBuf[k] == nid {
					return
				}
			}
			nbBuf[count] = nid
			count++
		}
		tryAdd(nd.x, nd.y-1)    // north
		tryAdd(nd.x, nd.y+1)    // south
		tryAdd(nd.x-1, nd.y)    // west
		tryAdd(nd.x+nd.w, nd.y) // east
		return count
	}

	for len(b.edgeScratch) > 0 {
		pick := rng.IntN(len(b.edgeScratch))
		cur := b.edgeScratch[pick]
		last := len(b.edgeScratch) - 1
		b.edgeScratch[pick] = b.edgeScratch[last]
		b.edgeScratch = b.edgeScratch[:last]

		nbCount := collectNeighbors(cur)
		if nbCount == 0 {
			continue
		}
		nbPick := rng.IntN(nbCount)
		nextNode := nbBuf[nbPick]
		b.visitedScratch[nextNode] = true
		b.linkOrder = append(b.linkOrder, nextNode)

		if nbCount > 1 {
			b.edgeScratch = append(b.edgeScratch, cur)
		}
		if collectNeighbors(nextNode) > 0 {
			b.edgeScratch = append(b.edgeScratch, nextNode)
		}
	}

	// Ensure any unvisited burnable glyph is still included.
	for i := range n {
		if !b.visitedScratch[i] {
			b.linkOrder = append(b.linkOrder, i)
		}
	}
}

// Reset rewinds the burn simulation to frame 0 without reallocating.
func (b *burn) Reset() {
	if b.rngPCG != nil {
		b.rngPCG.Seed(b.seed^0x6a09e667f3bcc908, b.seed^0xbb67ae8584caa73b)
	}
	b.linkHead = 0
	b.tick = 0
	b.elapsed = 0
	b.drawnInitial = false
	b.done = len(b.glyphs) == 0

	b.activeGlyphs = b.activeGlyphs[:0]
	b.activeSmoke = b.activeSmoke[:0]
	b.smokeFree = b.smokeFree[:0]
	for i := len(b.smokePool) - 1; i >= 0; i-- {
		b.smokePool[i].active = false
		b.smokeFree = append(b.smokeFree, i)
	}

	for i := range b.glyphs {
		g := &b.glyphs[i]
		g.state = burnStateWaiting
		g.sceneFrame = 0
		g.sceneTicks = 0
		g.drawState = burnStateWaiting
		g.drawFrame = 0
	}
}

// Step advances the burn simulation by dt and renders the current frame.
func (b *burn) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.glyphs) == 0 {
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

func (b *burn) advanceTick() {
	b.tick++

	// Ignite 2..4 spanning-tree nodes per tick (spaces consume slots like TTE).
	if b.linkHead < len(b.linkOrder) {
		count := 2 + b.rng.IntN(3)
		for range count {
			if b.linkHead >= len(b.linkOrder) {
				break
			}
			nodeID := b.linkOrder[b.linkHead]
			b.linkHead++
			if nodeID < 0 || nodeID >= len(b.glyphs) {
				continue
			}
			g := &b.glyphs[nodeID]
			g.state = burnStateBurning
			g.sceneFrame = 0
			g.sceneTicks = 0
			g.drawState = burnStateBurning
			g.drawFrame = 0
			b.activeGlyphs = append(b.activeGlyphs, nodeID)
		}
	}

	// Step existing smoke particles before newly emitted ones are added this tick.
	keptSmoke := 0
	for _, sIdx := range b.activeSmoke {
		s := &b.smokePool[sIdx]
		if s.pathActive {
			if s.pathMax <= 0 || s.pathStep >= s.pathMax {
				s.cellX = int(math.RoundToEven(s.endX))
				s.cellY = int(math.RoundToEven(s.endY))
				s.pathActive = false
			} else {
				s.pathStep++
				t := float64(s.pathStep) / float64(s.pathMax)
				s.cellX = int(math.RoundToEven(s.startX + (s.endX-s.startX)*t))
				s.cellY = int(math.RoundToEven(s.startY + (s.endY-s.startY)*t))
				if s.pathStep >= s.pathMax {
					s.pathActive = false
				}
			}
		}

		s.drawFrame = s.sceneFrame
		s.sceneTicks++
		if s.sceneTicks >= burnSmokeFrameDur {
			s.sceneTicks = 0
			s.sceneFrame++
			if s.sceneFrame >= burnSmokeFrames {
				s.active = false
				b.smokeFree = append(b.smokeFree, sIdx)
				continue
			}
		}
		b.activeSmoke[keptSmoke] = sIdx
		keptSmoke++
	}
	b.activeSmoke = b.activeSmoke[:keptSmoke]

	// Step active glyphs (burn_scn -> final_color_scn + smoke emission).
	keptGlyphs := 0
	nBurnFrames := len(b.burnFrames)
	for _, gIdx := range b.activeGlyphs {
		g := &b.glyphs[gIdx]
		g.drawState = g.state
		g.drawFrame = g.sceneFrame

		g.sceneTicks++
		if g.sceneTicks >= burnFrameDur {
			g.sceneTicks = 0
			g.sceneFrame++
			if g.state == burnStateBurning && g.sceneFrame >= nBurnFrames {
				g.state = burnStateCooling
				g.sceneFrame = 0
				g.sceneTicks = 0
				g.drawState = burnStateCooling
				g.drawFrame = 0
				b.emitSmoke(g.x, g.y)
			} else if g.state == burnStateCooling && g.sceneFrame >= burnCoolFrames {
				g.state = burnStateSettled
				g.sceneFrame = 0
				g.sceneTicks = 0
				g.drawState = burnStateSettled
				g.drawFrame = 0
				continue
			}
		}
		b.activeGlyphs[keptGlyphs] = gIdx
		keptGlyphs++
	}
	b.activeGlyphs = b.activeGlyphs[:keptGlyphs]

	if b.linkHead >= len(b.linkOrder) && len(b.activeGlyphs) == 0 && len(b.activeSmoke) == 0 {
		b.done = true
	}
}

func (b *burn) emitSmoke(originX, originY int) {
	if b.rng.Float64() > burnSmokeChance {
		return
	}
	if len(b.smokeFree) == 0 {
		return
	}
	last := len(b.smokeFree) - 1
	sIdx := b.smokeFree[last]
	b.smokeFree = b.smokeFree[:last]

	targetX := originX + b.rng.IntN(9) - 4
	const targetY = -1 // TTE canvas.top + 1 (one row above top of canvas)
	dx := float64(targetX - originX)
	dy := float64(targetY-originY) * burnRowScale
	dist := math.Hypot(dx, dy)

	s := &b.smokePool[sIdx]
	s.active = true
	s.startX = float64(originX)
	s.startY = float64(originY)
	s.endX = float64(targetX)
	s.endY = float64(targetY)
	s.cellX = originX
	s.cellY = originY
	s.pathStep = 0
	s.pathMax = int(math.RoundToEven(dist / burnSmokeSpeed))
	s.pathActive = true
	s.sceneFrame = 0
	s.sceneTicks = 0
	s.drawFrame = 0

	b.activeSmoke = append(b.activeSmoke, sIdx)
}

func (b *burn) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range b.glyphs {
		bg := &b.glyphs[i]
		g := b.target.Glyphs[i]
		switch bg.drawState {
		case burnStateWaiting:
			dst.SetGlyph(bg.x, bg.y, g, tarang.Style{FG: burnStartingColor})
		case burnStateBurning:
			f := b.burnFrames[bg.drawFrame]
			dst.SetRune(bg.x, bg.y, f.sym, tarang.Style{FG: f.color})
		case burnStateCooling:
			var st tarang.Style
			if !b.unstyled {
				st.FG = bg.coolColors[bg.drawFrame]
			}
			dst.SetGlyph(bg.x, bg.y, g, st)
		default:
			var st tarang.Style
			if !b.unstyled {
				st.FG = bg.finalColor
			}
			dst.SetGlyph(bg.x, bg.y, g, st)
		}
	}

	// Smoke particles render above text glyphs.
	for _, sIdx := range slices.Backward(b.activeSmoke) {
		s := &b.smokePool[sIdx]
		if s.cellX >= 0 && s.cellX < b.target.Width && s.cellY >= 0 && s.cellY < b.target.Height {
			dst.SetRune(s.cellX, s.cellY, s.sym, tarang.Style{FG: b.smokeColors[s.drawFrame]})
		}
	}
}
