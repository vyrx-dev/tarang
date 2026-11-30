package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// BlackholeOption configures a [Blackhole] effect.
type BlackholeOption func(*blackholeConfig)

type blackholeConfig struct {
	duration        time.Duration
	gradient        tarang.Gradient
	customGradient  bool
	starColor       tarang.Color
	customStarColor bool
}

// WithBlackholeDuration scales the four cosmic phases to finish in d.
//
// Non-positive durations are ignored, keeping the native physics timing.
func WithBlackholeDuration(d time.Duration) BlackholeOption {
	return func(c *blackholeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBlackholeGradient sets the color ramp the exploded glyphs settle into.
//
// An empty gradient renders the settled glyphs unstyled.
func WithBlackholeGradient(g tarang.Gradient) BlackholeOption {
	return func(c *blackholeConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithBlackholeStarColor sets the color of the event horizon border stars.
//
// Passing an unset color renders the starfield and event horizon unstyled.
func WithBlackholeStarColor(c tarang.Color) BlackholeOption {
	return func(cfg *blackholeConfig) {
		cfg.starColor = c
		cfg.customStarColor = true
	}
}

const (
	bhTickRate     = 60
	bhRowScale     = 2
	bhRingFormSpd  = 0.7
	bhRingRotSpd   = 0.45
	bhRingExpSpd   = 0.2
	bhRingColSpd   = 0.3
	bhCoolStepDur  = 20
	bhPointStepDur = 3
	bhGradSteps    = 9
	bhFadeSteps    = 10
	bhStarFieldStp = 6
)

var (
	bhStarSymbols     = [7]rune{'*', '\'', '`', '¤', '•', '°', '·'}
	bhUnstableSymbols = [7]rune{'◦', '◎', '◉', '●', '◉', '◎', '◦'}
	bhDefaultStars    = [6]tarang.Color{
		tarang.MustHex("#ffcc0d"),
		tarang.MustHex("#ff7326"),
		tarang.MustHex("#ff194d"),
		tarang.MustHex("#bf2669"),
		tarang.MustHex("#702a8c"),
		tarang.MustHex("#049dbf"),
	}
	bhDefaultBorder = tarang.MustHex("#ffffff")
	bhDefaultFinal  = [3]tarang.Color{
		tarang.MustHex("#8a008a"),
		tarang.MustHex("#00d1ff"),
		tarang.MustHex("#ffffff"),
	}
	bhStarFieldStart = tarang.MustHex("#4a4a4d")
	bhStarFieldEnd   = tarang.MustHex("#ffffff")
	bhBlack          = tarang.RGB(0, 0, 0)
)

// Blackhole scatters the text into a starfield, forms a rotating event horizon,
// consumes the stars into a singularity, pulses, and explodes the glyphs back
// into place where they cool into the final gradient.
func Blackhole(opts ...BlackholeOption) tarang.Effect {
	cfg := blackholeConfig{
		gradient: tarang.NewGradient(bhDefaultFinal[0], bhDefaultFinal[1], bhDefaultFinal[2]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &blackhole{
		duration:        cfg.duration,
		gradient:        cfg.gradient,
		customGradient:  cfg.customGradient,
		starColor:       cfg.starColor,
		customStarColor: cfg.customStarColor,
	}
}

type bhCoord struct {
	x, y int
}

type bhPhase uint8

const (
	bhPhaseForming bhPhase = iota
	bhPhaseConsuming
	bhPhaseCollapsing
	bhPhaseExploding
	bhPhaseComplete
)

type bhPathKind uint8

const (
	bhPathNone bhPathKind = iota
	bhPathFormRing
	bhPathRotateRing
	bhPathSingularity
	bhPathExpandRing
	bhPathCollapseRing
	bhPathExplodeNearby
	bhPathSettleInput
)

type bhSceneKind uint8

const (
	bhSceneNone bhSceneKind = iota
	bhSceneConsumed
	bhScenePoint
	bhSceneCooling
)

type bhChar struct {
	// Immutable after Init.
	glyphIdx         int // -1 for helper blackhole border stars
	isBlackhole      bool
	ringIdx          int
	isPointChar      bool
	initX, initY     int
	starRune         rune
	starColor        tarang.Color
	singularitySpeed float64
	nearbyX, nearbyY int
	nearbySpeed      float64
	inputSpeed       float64
	explodeColor     tarang.Color
	finalColor       tarang.Color
	consumedColors   [bhFadeSteps + 1]tarang.Color
	coolingColors    [bhFadeSteps + 1]tarang.Color
	pointColors      [21]tarang.Color

	// Mutable simulation state (rewound in Reset).
	visible       bool
	layer         uint8
	curX, curY    float64
	cellX, cellY  int
	useGlyph      bool
	drawRune      rune
	drawColor     tarang.Color
	path          bhPathKind
	pathStep      int
	pathMaxSteps  int
	pathTotalDist float64
	pathLastDist  float64
	pathSpeed     float64
	pStartX       float64
	pStartY       float64
	pEndX         float64
	pEndY         float64
	rotOriginDist float64
	rotOriginX    float64
	rotOriginY    float64
	scene         bhSceneKind
	sceneFrame    int
	sceneTicks    int
}

type blackhole struct {
	duration        time.Duration
	gradient        tarang.Gradient
	customGradient  bool
	starColor       tarang.Color
	customStarColor bool

	target           tarang.Target
	cx, cy           int
	radius           int
	compact          bool
	ringPos          []bhCoord
	ringSegDist      []float64 // distance from ringPos[i] to ringPos[(i+1)%len(ringPos)]
	expandedPos      []bhCoord
	chars            []bhChar
	blackholeIdx     []int // indices into chars for the blackhole border
	formationDelay   int
	totalTicks       int // computed only when duration > 0
	spectrumScratch  []tarang.Color
	coordScratch     []bhCoord
	availableScratch []int

	// Simulation state.
	phase              bhPhase
	fDelay             int
	nextBH             int
	consumptionStarted bool
	tick               int
	elapsed            time.Duration
	drawnInitial       bool
	done               bool
}

func (b *blackhole) Init(target tarang.Target, seed uint64) {
	b.target = target
	n := len(target.Glyphs)
	if n == 0 {
		b.chars = b.chars[:0]
		b.blackholeIdx = b.blackholeIdx[:0]
		b.ringPos = b.ringPos[:0]
		b.totalTicks = 0
		b.Reset()
		return
	}

	rng := newRNG(seed)
	w, h := target.Width, target.Height
	b.cx = (w - 1) / 2
	b.cy = h - 1 - (h-1)/2

	// Text bounding box for diagonal final gradient.
	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs {
		if g.X < minX {
			minX = g.X
		}
		endX := g.X + int(g.Width) - 1
		if endX > maxX {
			maxX = endX
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	// Build final gradient spectrum.
	b.spectrumScratch = buildSpectrum(b.spectrumScratch[:0], b.gradient.Stops, bhGradSteps)
	var starfieldSpectrum [bhStarFieldStp + 1]tarang.Color
	sfTmp := buildSpectrum(nil, []tarang.Color{bhStarFieldStart, bhStarFieldEnd}, bhStarFieldStp)
	copy(starfieldSpectrum[:], sfTmp)

	unstyledStars := b.customStarColor && !b.starColor.Set

	// Ring geometry matching TTE's terminal-adjusted circle.
	baseRadius := max(min(int(math.Round(float64(w)*0.3)), int(math.Round(float64(h)*0.20))), 3)
	b.radius = bhRowScale * baseRadius
	bhCharCount := (b.radius * 3) / bhRowScale
	effRadius := min(b.radius, (w-1)/2, ((h-1)/2)*bhRowScale)
	b.compact = effRadius < b.radius

	if effRadius >= bhRowScale {
		b.coordScratch = findCoordsOnCircle(b.coordScratch[:0], b.cx, b.cy, effRadius, bhCharCount)
	} else {
		b.coordScratch = findCoordsOnRect(b.coordScratch[:0], b.cx, b.cy, (w-1)/2, (h-1)/2)
	}
	ringCount := min(len(b.coordScratch), bhCharCount)
	if ringCount < 1 {
		ringCount = 1
		b.coordScratch = append(b.coordScratch[:0], bhCoord{b.cx, b.cy})
	}

	b.ringPos = resizeBHCoords(b.ringPos, ringCount)
	for i := range ringCount {
		b.ringPos[i] = b.coordScratch[i*len(b.coordScratch)/ringCount]
	}

	b.ringSegDist = resizeFloats(b.ringSegDist, ringCount)
	for i := range ringCount {
		next := b.ringPos[(i+1)%ringCount]
		b.ringSegDist[i] = bhLineLen(float64(b.ringPos[i].x), float64(b.ringPos[i].y), float64(next.x), float64(next.y))
	}

	// Precompute expanded ring positions for collapse phase.
	if b.compact {
		b.expandedPos = resizeBHCoords(b.expandedPos, ringCount)
		copy(b.expandedPos, b.ringPos)
	} else {
		b.coordScratch = findCoordsOnCircle(b.coordScratch[:0], b.cx, b.cy, b.radius+3*bhRowScale, ringCount)
		b.expandedPos = resizeBHCoords(b.expandedPos, ringCount)
		for i := range ringCount {
			if i < len(b.coordScratch) {
				b.expandedPos[i] = b.coordScratch[i]
			} else {
				b.expandedPos[i] = b.ringPos[i]
			}
		}
	}

	// Decide whether real glyphs or helper stars form the blackhole border.
	useHelpers := n <= ringCount
	totalChars := n
	if useHelpers {
		totalChars = n + ringCount
	}
	b.chars = resizeBHChars(b.chars, totalChars)
	b.blackholeIdx = resizeInts(b.blackholeIdx, ringCount)

	for i := range totalChars {
		b.chars[i] = bhChar{glyphIdx: -1}
	}

	diagSpan := (maxY-minY)*bhRowScale + (maxX - minX)
	for i, g := range target.Glyphs {
		ch := &b.chars[i]
		ch.glyphIdx = i
		if len(b.spectrumScratch) > 0 {
			frac := 0.0
			if diagSpan > 0 {
				frac = float64((maxY-g.Y)*bhRowScale+(g.X-minX)) / float64(diagSpan)
			}
			idx := int(math.RoundToEven(frac * float64(len(b.spectrumScratch)-1)))
			idx = max(0, min(idx, len(b.spectrumScratch)-1))
			ch.finalColor = b.spectrumScratch[idx]
		}
	}

	if useHelpers {
		for r := range ringCount {
			idx := n + r
			b.chars[idx].glyphIdx = -1
			b.chars[idx].isBlackhole = true
			b.chars[idx].ringIdx = r
			b.chars[idx].initX = b.cx
			b.chars[idx].initY = b.cy
			b.blackholeIdx[r] = idx
		}
	} else {
		b.availableScratch = resizeInts(b.availableScratch, n)
		for i := range n {
			b.availableScratch[i] = i
		}
		availLen := n
		for r := range ringCount {
			pick := rng.IntN(availLen)
			charIdx := b.availableScratch[pick]
			// Preserve order-removal semantics like Python list.pop(pick).
			copy(b.availableScratch[pick:availLen-1], b.availableScratch[pick+1:availLen])
			availLen--
			b.chars[charIdx].isBlackhole = true
			b.chars[charIdx].ringIdx = r
			b.chars[charIdx].initX = target.Glyphs[charIdx].X
			b.chars[charIdx].initY = target.Glyphs[charIdx].Y
			b.blackholeIdx[r] = charIdx
		}
	}
	b.chars[b.blackholeIdx[0]].isPointChar = true

	// Assign initial star symbols, starfield positions, consumption & explosion parameters.
	for i := range b.chars {
		ch := &b.chars[i]
		ch.starRune = bhStarSymbols[rng.IntN(len(bhStarSymbols))]
		if !unstyledStars {
			ch.starColor = starfieldSpectrum[rng.IntN(len(starfieldSpectrum))]
			fillLinearRamp(ch.consumedColors[:], ch.starColor, bhBlack)
		}
		if !ch.isBlackhole {
			ch.initX = rng.IntN(max(1, w))
			ch.initY = rng.IntN(max(1, h))
			ch.singularitySpeed = 0.17 + rng.Float64()*(0.30-0.17)
		}
		if ch.isPointChar {
			for j := range ch.pointColors {
				if !unstyledStars {
					ch.pointColors[j] = bhDefaultStars[rng.IntN(len(bhDefaultStars))]
				}
			}
		}
		if ch.glyphIdx >= 0 {
			g := target.Glyphs[ch.glyphIdx]
			b.coordScratch = findCoordsOnCircle(b.coordScratch[:0], g.X, g.Y, 3*bhRowScale, 5)
			pick := b.coordScratch[rng.IntN(len(b.coordScratch))]
			ch.nearbyX = pick.x
			ch.nearbyY = pick.y
			ch.nearbySpeed = float64(3+rng.IntN(2)) / 10.0
			ch.inputSpeed = float64(4+rng.IntN(3)) / 100.0
			if !unstyledStars {
				ch.explodeColor = bhDefaultStars[rng.IntN(len(bhDefaultStars))]
			}
			fillCoolingRamp(ch.coolingColors[:], ch.explodeColor, ch.finalColor)
		}
	}

	b.formationDelay = max(100/ringCount, 6)

	// Measure total ticks when a custom duration scaling was explicitly requested.
	b.totalTicks = 0
	if b.duration > 0 {
		b.Reset()
		for !b.done && b.tick < 20000 {
			b.advanceTick()
		}
		b.totalTicks = b.tick
	}
	b.Reset()
}

func (b *blackhole) Reset() {
	b.phase = bhPhaseForming
	b.fDelay = b.formationDelay
	b.nextBH = 0
	b.consumptionStarted = false
	b.tick = 0
	b.elapsed = 0
	b.drawnInitial = false
	b.done = false

	for i := range b.chars {
		ch := &b.chars[i]
		ch.visible = true
		ch.layer = 0
		ch.curX = float64(ch.initX)
		ch.curY = float64(ch.initY)
		ch.cellX = ch.initX
		ch.cellY = ch.initY
		ch.useGlyph = false
		ch.drawRune = ch.starRune
		ch.drawColor = ch.starColor
		ch.path = bhPathNone
		ch.pathStep = 0
		ch.pathMaxSteps = 0
		ch.pathTotalDist = 0
		ch.pathLastDist = 0
		ch.scene = bhSceneNone
		ch.sceneFrame = 0
		ch.sceneTicks = 0
	}
}

func (b *blackhole) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.done = true
		return true, true
	}
	if b.done {
		return false, true
	}

	if dt > 0 {
		b.elapsed += dt
	}

	var targetTick int
	if b.duration > 0 && b.totalTicks > 0 {
		lastTick := b.totalTicks - 1
		if b.elapsed >= b.duration {
			targetTick = lastTick
		} else {
			ratio := float64(b.elapsed) / float64(b.duration)
			targetTick = int(math.Floor(ratio * float64(lastTick)))
			if targetTick >= lastTick {
				targetTick = lastTick - 1
			}
			if targetTick < 0 {
				targetTick = 0
			}
		}
	} else {
		targetTick = int((b.elapsed * bhTickRate) / time.Second)
	}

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

func (b *blackhole) borderColor() tarang.Color {
	if b.customStarColor {
		return b.starColor
	}
	return bhDefaultBorder
}

func (b *blackhole) advanceTick() {
	b.tick++

	switch b.phase {
	case bhPhaseForming:
		if b.nextBH < len(b.blackholeIdx) {
			if b.fDelay == 0 {
				ch := &b.chars[b.blackholeIdx[b.nextBH]]
				dest := b.ringPos[ch.ringIdx]
				ch.layer = 1
				ch.visible = true
				ch.useGlyph = false
				ch.drawRune = '*'
				ch.drawColor = b.borderColor()
				ch.startStraightPath(bhPathFormRing, float64(dest.x), float64(dest.y), bhRingFormSpd)
				b.nextBH++
				b.fDelay = b.formationDelay
			} else {
				b.fDelay--
			}
		} else if !b.anyActive() {
			b.startRotateBlackhole()
			b.phase = bhPhaseConsuming
		}

	case bhPhaseConsuming:
		if !b.consumptionStarted {
			for i := range b.chars {
				ch := &b.chars[i]
				if ch.isBlackhole {
					continue
				}
				ch.layer = 2
				ch.startStraightPath(bhPathSingularity, float64(b.cx), float64(b.cy), ch.singularitySpeed)
				ch.scene = bhSceneConsumed
				ch.sceneFrame = 0
				ch.sceneTicks = 0
				ch.drawRune = ch.starRune
				ch.drawColor = ch.consumedColors[0]
			}
			b.consumptionStarted = true
		} else if !b.anyNonBlackholeActive() {
			b.phase = bhPhaseCollapsing
		}

	case bhPhaseCollapsing:
		b.startCollapseBlackhole()
		b.phase = bhPhaseExploding

	case bhPhaseExploding:
		if !b.anyBlackholeActive() {
			b.startExplodeSingularity()
			b.phase = bhPhaseComplete
		}
	}

	// Update every active character (motion first, then scene — matching TTE tick order).
	for i := range b.chars {
		ch := &b.chars[i]
		if ch.path == bhPathNone && ch.scene == bhSceneNone {
			continue
		}
		b.stepMotion(ch)
		b.stepScene(ch)
	}

	if b.phase == bhPhaseComplete && !b.anyActive() {
		b.done = true
	}
}

func (b *blackhole) anyActive() bool {
	for i := range b.chars {
		if b.chars[i].path != bhPathNone || b.chars[i].scene != bhSceneNone {
			return true
		}
	}
	return false
}

func (b *blackhole) anyNonBlackholeActive() bool {
	for i := range b.chars {
		ch := &b.chars[i]
		if !ch.isBlackhole && (ch.path != bhPathNone || ch.scene != bhSceneNone) {
			return true
		}
	}
	return false
}

func (b *blackhole) anyBlackholeActive() bool {
	for _, idx := range b.blackholeIdx {
		ch := &b.chars[idx]
		if ch.path != bhPathNone || ch.scene != bhSceneNone {
			return true
		}
	}
	return false
}

func (b *blackhole) startRotateBlackhole() {
	for _, idx := range b.blackholeIdx {
		b.activateRotationPath(&b.chars[idx])
	}
}

func (b *blackhole) activateRotationPath(ch *bhChar) {
	n := len(b.ringPos)
	if n == 0 {
		ch.path = bhPathNone
		return
	}
	first := b.ringPos[ch.ringIdx]
	ch.rotOriginX = ch.curX
	ch.rotOriginY = ch.curY
	ch.rotOriginDist = bhLineLen(ch.curX, ch.curY, float64(first.x), float64(first.y))
	total := ch.rotOriginDist
	for k := range n - 1 {
		total += b.ringSegDist[(ch.ringIdx+k)%n]
	}
	ch.path = bhPathRotateRing
	ch.pathSpeed = bhRingRotSpd
	ch.pathTotalDist = total
	ch.pathStep = 0
	ch.pathLastDist = 0
	ch.pathMaxSteps = int(math.Round(total / bhRingRotSpd))
}

func (b *blackhole) startCollapseBlackhole() {
	for _, idx := range b.blackholeIdx {
		ch := &b.chars[idx]
		dest := b.expandedPos[ch.ringIdx]
		ch.startStraightPath(bhPathExpandRing, float64(dest.x), float64(dest.y), bhRingExpSpd)
	}
}

func (b *blackhole) startExplodeSingularity() {
	for i := range b.chars {
		ch := &b.chars[i]
		if ch.glyphIdx < 0 {
			ch.visible = false
			ch.path = bhPathNone
			ch.scene = bhSceneNone
			continue
		}
		ch.visible = true
		ch.useGlyph = true
		ch.drawColor = ch.explodeColor
		ch.scene = bhSceneNone
		ch.startStraightPath(bhPathExplodeNearby, float64(ch.nearbyX), float64(ch.nearbyY), ch.nearbySpeed)
	}
}

func (ch *bhChar) startStraightPath(kind bhPathKind, endX, endY, speed float64) {
	ch.path = kind
	ch.pStartX = ch.curX
	ch.pStartY = ch.curY
	ch.pEndX = endX
	ch.pEndY = endY
	ch.pathSpeed = speed
	ch.pathTotalDist = bhLineLen(ch.curX, ch.curY, endX, endY)
	ch.pathStep = 0
	ch.pathLastDist = 0
	ch.pathMaxSteps = int(math.Round(ch.pathTotalDist / speed))
}

func (b *blackhole) stepMotion(ch *bhChar) {
	if ch.path == bhPathNone {
		return
	}

	if ch.path == bhPathRotateRing {
		b.stepRotationMotion(ch)
		return
	}

	if ch.pathMaxSteps <= 0 || ch.pathStep >= ch.pathMaxSteps || ch.pathTotalDist <= 0 {
		ch.curX = ch.pEndX
		ch.curY = ch.pEndY
		ch.cellX = int(math.Round(ch.curX))
		ch.cellY = int(math.Round(ch.curY))
		ch.pathLastDist = ch.pathTotalDist
		b.finishPath(ch)
		return
	}

	ch.pathStep++
	ratio := float64(ch.pathStep) / float64(ch.pathMaxSteps)
	var factor float64
	switch ch.path {
	case bhPathFormRing:
		factor = ease.InOutSine(ratio)
	case bhPathSingularity, bhPathExpandRing, bhPathCollapseRing:
		factor = bhEaseInExpo(ratio)
	case bhPathExplodeNearby:
		factor = bhEaseOutExpo(ratio)
	case bhPathSettleInput:
		factor = ease.InCubic(ratio)
	default:
		factor = ratio
	}

	ch.pathLastDist = factor * ch.pathTotalDist
	ch.curX = ch.pStartX + (ch.pEndX-ch.pStartX)*factor
	ch.curY = ch.pStartY + (ch.pEndY-ch.pStartY)*factor
	ch.cellX = int(math.Round(ch.curX))
	ch.cellY = int(math.Round(ch.curY))

	if ch.pathStep >= ch.pathMaxSteps {
		b.finishPath(ch)
	}
}

func (b *blackhole) stepRotationMotion(ch *bhChar) {
	n := len(b.ringPos)
	if n == 0 {
		ch.path = bhPathNone
		return
	}
	if ch.pathMaxSteps <= 0 || ch.pathStep >= ch.pathMaxSteps || ch.pathTotalDist <= 0 {
		lastPos := b.ringPos[(ch.ringIdx+n-1)%n]
		ch.curX = float64(lastPos.x)
		ch.curY = float64(lastPos.y)
		ch.cellX = lastPos.x
		ch.cellY = lastPos.y
		if n > 1 {
			b.activateRotationPath(ch)
		} else {
			ch.path = bhPathNone
		}
		return
	}

	ch.pathStep++
	dist := (float64(ch.pathStep) / float64(ch.pathMaxSteps)) * ch.pathTotalDist
	ch.pathLastDist = dist

	// Walk origin segment then n-1 ring segments.
	if dist <= ch.rotOriginDist {
		t := 0.0
		if ch.rotOriginDist > 0 {
			t = dist / ch.rotOriginDist
		}
		first := b.ringPos[ch.ringIdx]
		ch.curX = ch.rotOriginX + (float64(first.x)-ch.rotOriginX)*t
		ch.curY = ch.rotOriginY + (float64(first.y)-ch.rotOriginY)*t
	} else {
		rem := dist - ch.rotOriginDist
		placed := false
		for k := range n - 1 {
			segIdx := (ch.ringIdx + k) % n
			segLen := b.ringSegDist[segIdx]
			if rem <= segLen {
				t := 0.0
				if segLen > 0 {
					t = rem / segLen
				}
				a := b.ringPos[segIdx]
				c := b.ringPos[(segIdx+1)%n]
				ch.curX = float64(a.x) + float64(c.x-a.x)*t
				ch.curY = float64(a.y) + float64(c.y-a.y)*t
				placed = true
				break
			}
			rem -= segLen
		}
		if !placed {
			lastPos := b.ringPos[(ch.ringIdx+n-1)%n]
			ch.curX = float64(lastPos.x)
			ch.curY = float64(lastPos.y)
		}
	}
	ch.cellX = int(math.Round(ch.curX))
	ch.cellY = int(math.Round(ch.curY))

	if ch.pathStep >= ch.pathMaxSteps {
		if n > 1 {
			b.activateRotationPath(ch)
		} else {
			ch.path = bhPathNone
		}
	}
}

func (b *blackhole) finishPath(ch *bhChar) {
	completed := ch.path
	ch.path = bhPathNone

	switch completed {
	case bhPathExpandRing:
		ch.startStraightPath(bhPathCollapseRing, float64(b.cx), float64(b.cy), bhRingColSpd)

	case bhPathCollapseRing:
		if ch.isPointChar {
			ch.layer = 3
			ch.scene = bhScenePoint
			ch.sceneFrame = 0
			ch.sceneTicks = 0
			ch.useGlyph = false
			ch.drawRune = bhUnstableSymbols[0]
			ch.drawColor = ch.pointColors[0]
		}

	case bhPathExplodeNearby:
		g := b.target.Glyphs[ch.glyphIdx]
		ch.startStraightPath(bhPathSettleInput, float64(g.X), float64(g.Y), ch.inputSpeed)
		ch.scene = bhSceneCooling
		ch.sceneFrame = 0
		ch.sceneTicks = 0
		ch.useGlyph = true
		ch.drawColor = ch.coolingColors[0]
	}
}

func (b *blackhole) stepScene(ch *bhChar) {
	switch ch.scene {
	case bhSceneConsumed:
		// SyncMetric.DISTANCE: 11 gradient colors (0..10) + 1 final blank space (11).
		if ch.path == bhPathNone {
			ch.drawRune = ' '
			ch.drawColor = tarang.Color{}
			ch.scene = bhSceneNone
			return
		}
		ratio := 0.0
		if ch.pathTotalDist > 0 {
			ratio = clamp01(ch.pathLastDist / ch.pathTotalDist)
		}
		frameIdx := int(math.Round(float64(bhFadeSteps+1) * ratio))
		if frameIdx > bhFadeSteps {
			ch.drawRune = ' '
			ch.drawColor = tarang.Color{}
		} else {
			ch.drawRune = ch.starRune
			ch.drawColor = ch.consumedColors[frameIdx]
		}

	case bhScenePoint:
		ch.useGlyph = false
		ch.drawRune = bhUnstableSymbols[ch.sceneFrame%len(bhUnstableSymbols)]
		ch.drawColor = ch.pointColors[ch.sceneFrame]
		ch.sceneTicks++
		if ch.sceneTicks >= bhPointStepDur {
			ch.sceneTicks = 0
			ch.sceneFrame++
			if ch.sceneFrame >= len(ch.pointColors) {
				ch.scene = bhSceneNone
			}
		}

	case bhSceneCooling:
		ch.useGlyph = true
		ch.drawColor = ch.coolingColors[ch.sceneFrame]
		ch.sceneTicks++
		if ch.sceneTicks >= bhCoolStepDur {
			ch.sceneTicks = 0
			ch.sceneFrame++
			if ch.sceneFrame >= len(ch.coolingColors) {
				ch.scene = bhSceneNone
			}
		}
	}
}

func (b *blackhole) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	w, h := b.target.Width, b.target.Height
	for layer := uint8(0); layer <= 3; layer++ {
		for i := range b.chars {
			ch := &b.chars[i]
			if !ch.visible || ch.layer != layer {
				continue
			}
			x, y := ch.cellX, ch.cellY
			if y < 0 || y >= h {
				continue
			}
			if ch.useGlyph && ch.glyphIdx >= 0 {
				g := b.target.Glyphs[ch.glyphIdx]
				if g.Width == 2 && x == w-1 && w >= 2 {
					x = w - 2
				}
				if x < 0 || x >= w {
					continue
				}
				dst.SetGlyph(x, y, g, tarang.Style{FG: ch.drawColor})
				continue
			}
			if ch.drawRune == 0 || ch.drawRune == ' ' {
				continue
			}
			if x < 0 || x >= w {
				continue
			}
			dst.SetRune(x, y, ch.drawRune, tarang.Style{FG: ch.drawColor})
		}
	}
}

func bhLineLen(x0, y0, x1, y1 float64) float64 {
	return math.Hypot(x1-x0, (y1-y0)*bhRowScale)
}

func bhEaseInExpo(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return math.Pow(2, 10*t-10)
}

func bhEaseOutExpo(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 1 - math.Pow(2, -10*t)
}

func buildSpectrum(dst []tarang.Color, stops []tarang.Color, steps int) []tarang.Color {
	dst = dst[:0]
	if len(stops) == 0 {
		return dst
	}
	if len(stops) == 1 || steps <= 0 {
		return append(dst, stops[0])
	}
	dst = append(dst, stops[0])
	for s := range len(stops) - 1 {
		a, c := stops[s], stops[s+1]
		for i := 1; i < steps; i++ {
			dst = append(dst, a.Lerp(c, float64(i)/float64(steps)))
		}
		dst = append(dst, c)
	}
	return dst
}

func fillLinearRamp(dst []tarang.Color, start, end tarang.Color) {
	n := len(dst)
	if n == 0 {
		return
	}
	if n == 1 {
		dst[0] = end
		return
	}
	for i := range n {
		dst[i] = start.Lerp(end, float64(i)/float64(n-1))
	}
}

func fillCoolingRamp(dst []tarang.Color, start, end tarang.Color) {
	n := len(dst)
	if n == 0 {
		return
	}
	if !start.Set && !end.Set {
		for i := range n {
			dst[i] = tarang.Color{}
		}
		return
	}
	fillLinearRamp(dst, start, end)
	if !end.Set {
		dst[n-1] = tarang.Color{}
	}
}

func findCoordsOnCircle(dst []bhCoord, cx, cy, radius, limit int) []bhCoord {
	dst = dst[:0]
	if radius <= 0 {
		return append(dst, bhCoord{cx, cy})
	}
	if limit <= 0 {
		limit = int(math.Round(2 * math.Pi * float64(radius)))
	}
	angleStep := (2 * math.Pi) / float64(limit)
	rowRadius := radius / bhRowScale
	for i := range limit {
		angle := angleStep * float64(i)
		x := cx + int(math.Round(float64(radius)*math.Cos(angle)))
		y := cy - int(math.Round(float64(rowRadius)*math.Sin(angle)))
		pt := bhCoord{x, y}
		if !slices.Contains(dst, pt) {
			dst = append(dst, pt)
		}
	}
	if len(dst) == 0 {
		dst = append(dst, bhCoord{cx, cy})
	}
	return dst
}

func findCoordsOnRect(dst []bhCoord, cx, cy, halfW, halfH int) []bhCoord {
	dst = dst[:0]
	if halfW <= 0 && halfH <= 0 {
		return append(dst, bhCoord{cx, cy})
	}
	if halfW <= 0 {
		for y := cy + halfH; y >= cy-halfH; y-- {
			dst = append(dst, bhCoord{cx, y})
		}
		return dst
	}
	if halfH <= 0 {
		for x := cx - halfW; x <= cx+halfW; x++ {
			dst = append(dst, bhCoord{x, cy})
		}
		return dst
	}
	for x := cx - halfW; x <= cx+halfW; x++ {
		if x == cx-halfW || x == cx+halfW {
			for y := cy + halfH; y >= cy-halfH; y-- {
				dst = append(dst, bhCoord{x, y})
			}
		} else {
			dst = append(dst, bhCoord{x, cy + halfH})
			dst = append(dst, bhCoord{x, cy - halfH})
		}
	}
	return dst
}

func resizeBHCoords(s []bhCoord, n int) []bhCoord {
	if cap(s) < n {
		return make([]bhCoord, n)
	}
	return s[:n]
}

func resizeBHChars(s []bhChar, n int) []bhChar {
	if cap(s) < n {
		return make([]bhChar, n)
	}
	return s[:n]
}
