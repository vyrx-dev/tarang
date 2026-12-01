package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// VHSTapeOption configures a [VHSTape] effect.
type VHSTapeOption func(*vhsTapeConfig)

type vhsTapeConfig struct {
	duration    time.Duration
	gradient    tarang.Gradient
	glitchColor tarang.Color
	custom      bool
	glitchRamp  bool
}

// WithVHSTapeDuration scales the tape playback to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithVHSTapeDuration(d time.Duration) VHSTapeOption {
	return func(c *vhsTapeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithVHSTapeGradient sets the color ramp applied to settled glyphs.
//
// An empty gradient renders settled glyphs unstyled.
func WithVHSTapeGradient(g tarang.Gradient) VHSTapeOption {
	return func(c *vhsTapeConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithVHSTapeGlitchColor sets the color ramp used while a line or the tracking
// wave is glitching.
//
// A set color replaces both terminaltexteffects' glitch-line and glitch-wave
// ramps with that single color. An unset color keeps the defaults.
func WithVHSTapeGlitchColor(c tarang.Color) VHSTapeOption {
	return func(cfg *vhsTapeConfig) {
		cfg.glitchColor = c
		cfg.glitchRamp = c.Set
	}
}

// TTE VHSTapeConfig defaults.
const (
	vhsGradientSteps    = 12
	vhsSyncFrames       = 5
	vhsSnowFrames       = 25
	vhsSnowPickFrames   = vhsSnowFrames + 1
	vhsFinalSnowFrames  = 30
	vhsRedrawFrames     = 2
	vhsRedrawHoldTicks  = 6
	vhsTotalGlitchTime  = 600
	vhsMaxGlitchLines   = 3
	vhsGlitchLineChance = 0.05
	vhsNoiseChance      = 0.004
	vhsWaveAdvance      = 0.3
)

var vhsDefaultStops = [3]tarang.Color{
	tarang.MustHex("#ab48ff"),
	tarang.MustHex("#e7b2b2"),
	tarang.MustHex("#fffebd"),
}

var vhsGlitchStops = [5]tarang.Color{
	tarang.MustHex("#ffffff"),
	tarang.MustHex("#ff0000"),
	tarang.MustHex("#00ff00"),
	tarang.MustHex("#0000ff"),
	tarang.MustHex("#ffffff"),
}

var vhsNoiseStops = [6]tarang.Color{
	tarang.MustHex("#1e1e1f"),
	tarang.MustHex("#3c3b3d"),
	tarang.MustHex("#6d6c70"),
	tarang.MustHex("#a2a1a6"),
	tarang.MustHex("#cbc9cf"),
	tarang.MustHex("#ffffff"),
}

var vhsSnowChars = [4]rune{'#', '*', '.', ':'}

var vhsWhite = tarang.MustHex("#ffffff")

// VHS playback phases.
const (
	vhsPhaseGlitching int8 = iota
	vhsPhaseNoise
	vhsPhaseRedraw
	vhsPhaseComplete
)

// Per-character scene slots.
const (
	vhsSceneNone int8 = iota
	vhsSceneBase
	vhsSceneFwd
	vhsSceneBwd
	vhsSceneWave
	vhsSceneSnow
	vhsSceneFinalSnow
	vhsSceneFinalRedraw
	vhsSceneCount
)

// Per-character path slots.
const (
	vhsPathNone int8 = iota
	vhsPathGlitch
	vhsPathRestore
	vhsPathWaveMid
	vhsPathWaveEnd
	vhsPathCount
)

// VHSTape plays text back like an old tape, glitching whole lines left and
// right, washing them with tracking noise, then redrawing the text clean.
//
// terminaltexteffects measures its glitch phase in frames, so 600 frames of
// glitching at 60 FPS is the native pace. Line glitches, the tracking wave,
// noise bursts, and the redraw order replay TTE's seeded Mersenne Twister
// stream, so a seeded Tarang run matches TTE tick for tick.
func VHSTape(opts ...VHSTapeOption) tarang.Effect {
	cfg := vhsTapeConfig{
		gradient: tarang.NewGradient(vhsDefaultStops[0], vhsDefaultStops[1], vhsDefaultStops[2]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	glitchLine := vhsGlitchStops[:]
	glitchWave := vhsGlitchStops[:]
	if cfg.glitchRamp {
		glitchLine = []tarang.Color{cfg.glitchColor}
		glitchWave = []tarang.Color{cfg.glitchColor}
	}
	return &vhsTape{
		duration:   cfg.duration,
		gradient:   cfg.gradient,
		custom:     cfg.custom,
		unstyled:   cfg.custom && len(cfg.gradient.Stops) == 0,
		lineColors: glitchLine,
		waveColors: glitchWave,
		noise:      vhsNoiseStops[:],
	}
}

// vhsSceneState is one non-synced scene's playback position.
type vhsSceneState struct {
	idx   int32
	ticks int32
}

type vhsTape struct {
	duration   time.Duration
	gradient   tarang.Gradient
	custom     bool
	unstyled   bool
	lineColors []tarang.Color
	waveColors []tarang.Color
	noise      []tarang.Color

	target tarang.Target

	width, height int
	textLeft      int
	textRight     int
	textBottom    int
	textTop       int

	spectrum []tarang.Color

	glyphCol []int32
	glyphRow []int32
	posX     []float64
	posY     []float64
	curCol   []int32
	curRow   []int32

	visSym []rune
	visFG  []tarang.Color

	stable []tarang.Color
	final  []tarang.Color

	scene []int8
	path  []int8

	pathStep      []int32
	pathSteps     []int32
	pathHold      []int32
	holdRemaining []int32
	pathSeg       []float64
	pathTravel    []float64
	pathTotal     []float64
	pathOrigin    []float64
	pathSeen      []bool
	originX       []float64
	originY       []float64
	pathCol       []int32
	pathRow       []int32
	pathSpeed     []float64

	scenes []vhsSceneState

	lineOf    []int32
	lineChars [][]int32
	lineHold  []int32

	glitchCol []int32
	snowPick  []uint8
	finalPick []uint8

	active      []bool
	activeCount int

	waveLines   []int32
	glitchLines []int32
	toRedraw    []int32
	scratch     []int32
	waveTop     int32
	glitchSteps int32
	redrawing   bool
	phase       int8

	rng      ttePythonRand
	rngStart ttePythonRand

	totalTick    int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' line and scene construction, then dry-runs
// the timeline so an explicit duration maps its last frame.
func (v *vhsTape) Init(target tarang.Target, seed uint64) {
	v.target = target
	v.width, v.height = target.Width, target.Height
	v.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || v.width <= 0 || v.height <= 0 {
		v.Reset()
		return
	}

	v.allocate(n)
	v.buildColors()
	v.buildLines()

	rng := newTTEPythonRand(seed)
	for line := range v.lineChars {
		chars := v.lineChars[line]
		offset := 4 + rng.below(22)
		direction := 1
		if rng.below(2) == 0 {
			direction = -1
		}
		v.lineHold[line] = int32(1 + rng.below(50))
		for _, i := range chars {
			v.glitchCol[i] = v.glyphCol[i] + int32(offset*direction)
			base := int(i) * int(vhsPathCount)
			for k := range int(vhsPathCount) {
				v.pathSpeed[base+k] = 2
			}
			for f := range vhsSnowFrames {
				sym := rng.below(len(vhsSnowChars))
				col := rng.below(len(v.noise))
				v.snowPick[int(i)*vhsSnowPickFrames+f] = uint8(sym | col<<2)
			}
			for f := range vhsFinalSnowFrames {
				sym := rng.below(len(vhsSnowChars))
				col := rng.below(len(v.noise))
				v.finalPick[int(i)*vhsFinalSnowFrames+f] = uint8(sym | col<<2)
			}
		}
	}

	v.rngStart = rng
	v.Reset()

	for v.phase != vhsPhaseComplete || v.activeCount > 0 {
		v.advanceTick()
	}
	v.totalTick = v.tick
	v.Reset()
}

// allocate sizes every per-glyph and per-line stream for n glyphs.
func (v *vhsTape) allocate(n int) {
	v.glyphCol = resizeInt32s(v.glyphCol, n)
	v.glyphRow = resizeInt32s(v.glyphRow, n)
	v.posX = resizeFloats(v.posX, n)
	v.posY = resizeFloats(v.posY, n)
	v.curCol = resizeInt32s(v.curCol, n)
	v.curRow = resizeInt32s(v.curRow, n)
	v.visSym = resizeRunes(v.visSym, n)
	v.visFG = resizeColors(v.visFG, n)
	v.stable = resizeColors(v.stable, n)
	v.final = resizeColors(v.final, n)
	v.scene = resizeInt8s(v.scene, n)
	v.path = resizeInt8s(v.path, n)
	v.pathStep = resizeInt32s(v.pathStep, n)
	v.pathSteps = resizeInt32s(v.pathSteps, n)
	v.pathHold = resizeInt32s(v.pathHold, n)
	v.holdRemaining = resizeInt32s(v.holdRemaining, n)
	v.pathSeg = resizeFloats(v.pathSeg, n)
	v.pathTravel = resizeFloats(v.pathTravel, n)
	v.pathTotal = resizeFloats(v.pathTotal, n*int(vhsPathCount))
	v.pathOrigin = resizeFloats(v.pathOrigin, n*int(vhsPathCount))
	v.pathSeen = resizeBools(v.pathSeen, n*int(vhsPathCount))
	v.originX = resizeFloats(v.originX, n)
	v.originY = resizeFloats(v.originY, n)
	v.pathCol = resizeInt32s(v.pathCol, n)
	v.pathRow = resizeInt32s(v.pathRow, n)
	v.pathSpeed = resizeFloats(v.pathSpeed, n*int(vhsPathCount))
	v.scenes = resizeSceneStates(v.scenes, n*int(vhsSceneCount))
	v.lineOf = resizeInt32s(v.lineOf, n)
	v.glitchCol = resizeInt32s(v.glitchCol, n)
	v.active = resizeBools(v.active, n)
	v.snowPick = resizeUints8(v.snowPick, n*vhsSnowPickFrames)
	v.finalPick = resizeUints8(v.finalPick, n*vhsFinalSnowFrames)
	for i, g := range v.target.Glyphs {
		v.glyphCol[i] = int32(g.X + 1)
		v.glyphRow[i] = int32(v.height - g.Y)
	}
}

// buildColors resolves the final gradient colors and the text bounds.
func (v *vhsTape) buildColors() {
	v.spectrum = tteBuildSpectrum(v.spectrum[:0], v.gradient.Stops, []int{vhsGradientSteps})

	if n := len(v.target.Glyphs); n > 0 {
		g := v.target.Glyphs[0]
		v.textLeft = g.X + 1
		v.textRight = g.X + int(g.Width)
		v.textBottom = v.height - g.Y
		v.textTop = v.height - g.Y
	}
	for _, g := range v.target.Glyphs {
		v.textLeft = min(v.textLeft, g.X+1)
		v.textRight = max(v.textRight, g.X+int(g.Width))
		v.textBottom = min(v.textBottom, v.height-g.Y)
		v.textTop = max(v.textTop, v.height-g.Y)
	}
	for i, g := range v.target.Glyphs {
		if v.unstyled {
			v.final[i] = tarang.Color{}
			v.stable[i] = tarang.Color{}
			continue
		}
		frac := 0.0
		if span := v.textTop - v.textBottom; span > 0 {
			frac = float64(v.height-g.Y-v.textBottom) / float64(span)
		}
		v.final[i] = tteSpectrumAt(v.spectrum, frac)
		v.stable[i] = v.final[i]
	}
}

// buildLines groups glyphs into bottom-to-top rows, each left to right.
func (v *vhsTape) buildLines() {
	rows := make(map[int][]int32, v.height)
	for i, g := range v.target.Glyphs {
		rows[g.Y] = append(rows[g.Y], int32(i))
	}
	order := make([]int, 0, len(rows))
	for y := range rows {
		order = append(order, y)
	}
	slices.Sort(order)
	slices.Reverse(order)

	if cap(v.lineChars) < len(order) {
		v.lineChars = make([][]int32, len(order))
	} else {
		v.lineChars = v.lineChars[:len(order)]
	}
	v.lineHold = resizeInt32s(v.lineHold, len(order))
	for line, y := range order {
		chars := v.lineChars[line]
		chars = chars[:0]
		for _, i := range rows[y] {
			chars = append(chars, i)
			v.lineOf[i] = int32(line)
		}
		v.lineChars[line] = chars
	}
	if cap(v.toRedraw) < len(v.lineChars) {
		v.toRedraw = make([]int32, 0, len(v.lineChars))
	}
	if cap(v.scratch) < len(v.lineChars) {
		v.scratch = make([]int32, 0, len(v.lineChars))
	}
	if cap(v.waveLines) < len(v.lineChars) {
		v.waveLines = make([]int32, 0, len(v.lineChars))
	}
	if cap(v.glitchLines) < vhsMaxGlitchLines {
		v.glitchLines = make([]int32, 0, vhsMaxGlitchLines)
	}
}

// Reset rewinds the tape to its constructed state.
func (v *vhsTape) Reset() {
	v.rng = v.rngStart
	v.phase = vhsPhaseGlitching
	v.glitchSteps = 0
	v.waveTop = 0
	v.waveLines = v.waveLines[:0]
	v.glitchLines = v.glitchLines[:0]
	v.toRedraw = v.toRedraw[:0]
	for line := range v.lineChars {
		v.toRedraw = append(v.toRedraw, int32(line))
	}
	v.redrawing = false
	v.activeCount = 0
	v.tick = 0
	v.elapsed = 0
	v.drawnInitial = false
	v.done = len(v.target.Glyphs) == 0

	for i := range v.target.Glyphs {
		v.posX[i] = float64(v.glyphCol[i])
		v.posY[i] = float64(v.glyphRow[i])
		v.curCol[i] = v.glyphCol[i]
		v.curRow[i] = v.glyphRow[i]
		v.scene[i] = vhsSceneBase
		v.path[i] = vhsPathNone
		v.pathStep[i] = 0
		v.pathSteps[i] = 0
		v.pathHold[i] = 0
		v.holdRemaining[i] = 0
		v.pathSeg[i] = 0
		v.pathTravel[i] = 0
		for k := range int(vhsPathCount) {
			v.pathTotal[i*int(vhsPathCount)+k] = 0
			v.pathOrigin[i*int(vhsPathCount)+k] = 0
			v.pathSeen[i*int(vhsPathCount)+k] = false
		}
		v.originX[i] = v.posX[i]
		v.originY[i] = v.posY[i]
		v.pathCol[i] = v.glyphCol[i]
		v.pathRow[i] = v.glyphRow[i]
		v.visSym[i] = 0
		v.visFG[i] = v.stable[i]
		v.active[i] = false
		for k := range int(vhsPathCount) {
			v.pathSpeed[i*int(vhsPathCount)+k] = 2
		}
		for k := range int(vhsSceneCount) {
			v.scenes[i*int(vhsSceneCount)+k] = vhsSceneState{}
		}
	}
}

// Step advances the tape by dt and draws the current frame.
func (v *vhsTape) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(v.target.Glyphs) == 0 {
		if v.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		v.drawnInitial = true
		v.done = true
		return true, true
	}
	if v.done && v.drawnInitial {
		return false, true
	}
	if dt > 0 {
		v.elapsed += dt
	}

	if v.duration > 0 && v.totalTick <= 1 {
		changed := false
		if !v.drawnInitial {
			v.drawnInitial = true
			v.tick = 1
			changed = true
		}
		if v.elapsed >= v.duration {
			v.done = true
			v.render(dst)
			return changed, true
		}
		if changed {
			v.render(dst)
		}
		return changed, false
	}

	target := min(v.targetTick(), v.totalTick)
	if v.drawnInitial && target <= v.tick {
		return false, false
	}
	if !v.drawnInitial {
		v.drawnInitial = true
	}
	for v.tick < target {
		v.advanceTick()
	}
	v.done = v.tick >= v.totalTick
	v.render(dst)
	return true, v.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (v *vhsTape) targetTick() int {
	if v.duration > 0 {
		return tteScaleTargetTick(v.elapsed, v.duration, v.totalTick) + 1
	}
	return tteScaleTargetTick(v.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick produces one terminaltexteffects frame.
func (v *vhsTape) advanceTick() {
	v.tick++
	switch v.phase {
	case vhsPhaseGlitching:
		if len(v.waveLines) == 0 || v.waveMovementComplete() {
			v.glitchWave()
		}
		live := v.glitchLines[:0]
		for _, line := range v.glitchLines {
			if !v.lineMovementComplete(line) {
				live = append(live, line)
			}
		}
		v.glitchLines = live
		if v.rng.float64() < vhsGlitchLineChance && len(v.glitchLines) < vhsMaxGlitchLines {
			line := int32(v.rng.below(len(v.lineChars)))
			if !v.lineIn(v.waveLines, line) && !v.lineIn(v.glitchLines, line) {
				v.lineHold[line] = int32(20 + v.rng.below(56))
				v.glitchLines = append(v.glitchLines, line)
				v.glitchLine(line)
				v.addLineActive(line)
			}
		}
		if v.rng.float64() < vhsNoiseChance {
			for line := range v.lineChars {
				v.snowLine(int32(line))
				if !v.lineIn(v.waveLines, int32(line)) && !v.lineIn(v.glitchLines, int32(line)) {
					v.addLineActive(int32(line))
				}
			}
		}
		v.glitchSteps++
		if v.glitchSteps >= vhsTotalGlitchTime {
			for _, line := range v.waveLines {
				v.restoreLine(line)
			}
			for _, line := range v.glitchLines {
				v.restoreLine(line)
			}
			v.phase = vhsPhaseNoise
		}
	case vhsPhaseNoise:
		if v.activeCount == 0 {
			for i := range v.target.Glyphs {
				v.activateScene(i, vhsSceneFinalSnow)
				v.setActive(i)
			}
			v.phase = vhsPhaseRedraw
		}
	case vhsPhaseRedraw:
		if v.redrawing || v.activeCount == 0 {
			v.redrawing = true
			if len(v.toRedraw) > 0 {
				line := v.toRedraw[len(v.toRedraw)-1]
				v.toRedraw = v.toRedraw[:len(v.toRedraw)-1]
				for _, i := range v.lineChars[line] {
					v.activateScene(int(i), vhsSceneFinalRedraw)
					v.setActive(int(i))
				}
			} else {
				v.phase = vhsPhaseComplete
			}
		}
	}

	for i := range v.target.Glyphs {
		if v.active[i] {
			v.tickChar(i)
		}
	}
	for i := range v.target.Glyphs {
		if v.active[i] && !v.charActive(i) {
			v.active[i] = false
			v.activeCount--
		}
	}
}

// setActive adds a character to the ticked set.
func (v *vhsTape) setActive(i int) {
	if !v.active[i] {
		v.active[i] = true
		v.activeCount++
	}
}

// addLineActive adds every character of a line to the ticked set.
func (v *vhsTape) addLineActive(line int32) {
	for _, i := range v.lineChars[line] {
		v.setActive(int(i))
	}
}

// charActive reports whether a character still has a scene or a path to run.
func (v *vhsTape) charActive(i int) bool {
	return v.scene[i] != vhsSceneNone || v.path[i] != vhsPathNone
}

// lineIn reports whether line is in ids.
func (v *vhsTape) lineIn(ids []int32, line int32) bool {
	return slices.Contains(ids, line)
}

// lineMovementComplete reports whether every character of a line has finished
// its active path.
func (v *vhsTape) lineMovementComplete(line int32) bool {
	for _, i := range v.lineChars[line] {
		if v.path[i] != vhsPathNone {
			return false
		}
	}
	return true
}

// waveMovementComplete reports whether the whole tracking wave has settled.
func (v *vhsTape) waveMovementComplete() bool {
	for _, line := range v.waveLines {
		if !v.lineMovementComplete(line) {
			return false
		}
	}
	return true
}

// glitchWave seeds, advances, and re-anchors the tracking wave.
func (v *vhsTape) glitchWave() {
	textHeight := v.textTop - v.textBottom + 1
	if v.waveTop == 0 {
		if textHeight < 3 {
			return
		}
		low := max(3, int(math.RoundToEven(float64(textHeight)*0.5)))
		v.waveTop = int32(v.textBottom + low + v.rng.below(textHeight-low+1))
	}
	if len(v.waveLines) > 0 {
		delta := 0
		if v.rng.float64() < vhsWaveAdvance {
			delta = -1
			if v.rng.float64() < vhsWaveAdvance {
				delta = 1
			}
		}
		v.waveTop += int32(delta)
		v.waveTop = max(2, min(v.waveTop, int32(v.textTop)))
	}

	next := v.scratch[:0]
	for lineIndex := v.waveTop - 2; lineIndex <= v.waveTop; lineIndex++ {
		adjusted := lineIndex - int32(v.textBottom-1)
		if adjusted >= 0 && int(adjusted) < len(v.lineChars) {
			next = append(next, adjusted)
		}
	}
	v.scratch = next

	for _, line := range v.waveLines {
		if !v.lineIn(next, line) {
			v.restoreLine(line)
			v.addLineActive(line)
		}
	}
	v.waveLines = append(v.waveLines[:0], next...)

	if v.waveTop < int32(v.textBottom+2) {
		for _, line := range v.waveLines {
			v.restoreLine(line)
			v.addLineActive(line)
		}
		v.waveTop = 0
		v.waveLines = v.waveLines[:0]
		return
	}
	ids := [3]int8{vhsPathWaveMid, vhsPathWaveEnd, vhsPathWaveMid}
	for k, line := range v.waveLines {
		v.activateLinePath(line, ids[k])
		v.addLineActive(line)
	}
}

// glitchLine sets fresh speeds and starts the left/right line glitch.
func (v *vhsTape) glitchLine(line int32) {
	for _, i := range v.lineChars[line] {
		idx := int(i) * int(vhsPathCount)
		v.pathSpeed[idx+int(vhsPathGlitch)] = 40 / float64(20+v.rng.below(21))
		v.pathSpeed[idx+int(vhsPathRestore)] = 40 / float64(20+v.rng.below(21))
		v.activatePath(int(i), vhsPathGlitch)
	}
}

// restoreLine starts the return trip for every character of a line.
func (v *vhsTape) restoreLine(line int32) {
	for _, i := range v.lineChars[line] {
		idx := int(i)*int(vhsPathCount) + int(vhsPathRestore)
		v.pathSpeed[idx] = 40 / float64(20+v.rng.below(21))
		v.activatePath(int(i), vhsPathRestore)
	}
}

// activateLinePath starts one tracking-wave path for every character of a line.
func (v *vhsTape) activateLinePath(line int32, id int8) {
	for _, i := range v.lineChars[line] {
		v.activatePath(int(i), id)
	}
}

// snowLine washes a line with the snow scene.
func (v *vhsTape) snowLine(line int32) {
	for _, i := range v.lineChars[line] {
		v.activateScene(int(i), vhsSceneSnow)
	}
}

// activatePath starts a path from the character's exact position.
func (v *vhsTape) activatePath(i int, id int8) {
	var col, row int32
	switch id {
	case vhsPathGlitch:
		col, row = v.glitchCol[i], v.glyphRow[i]
	case vhsPathRestore:
		col, row = v.glyphCol[i], v.glyphRow[i]
	case vhsPathWaveMid:
		col, row = v.glyphCol[i]+8, v.glyphRow[i]
	default:
		col, row = v.glyphCol[i]+14, v.glyphRow[i]
	}
	speed := v.pathSpeed[i*int(vhsPathCount)+int(id)]
	seg := tteHypot(float64(col)-v.posX[i], (float64(row)-v.posY[i])*2)
	// terminaltexteffects keeps a path's total distance across activations,
	// adding the new origin segment and subtracting the previous one, so the
	// residue matters for the rounded step count.
	slot := i*int(vhsPathCount) + int(id)
	total := v.pathTotal[slot] + seg
	if v.pathSeen[slot] {
		total -= v.pathOrigin[slot]
	}
	v.pathTotal[slot] = total
	v.pathOrigin[slot] = seg
	v.pathSeen[slot] = true

	v.originX[i], v.originY[i] = v.posX[i], v.posY[i]
	v.pathCol[i], v.pathRow[i] = col, row
	v.pathSeg[i] = seg
	v.pathTravel[i] = total
	v.pathStep[i] = 0
	v.pathSteps[i] = int32(math.RoundToEven(total / speed))
	hold := int32(0)
	if id == vhsPathGlitch {
		hold = v.lineHold[v.lineOf[i]]
	}
	v.pathHold[i] = hold
	v.holdRemaining[i] = hold
	v.path[i] = id
	switch id {
	case vhsPathGlitch:
		v.activateScene(i, vhsSceneFwd)
	case vhsPathRestore:
		v.activateScene(i, vhsSceneBwd)
	case vhsPathWaveMid, vhsPathWaveEnd:
		v.activateScene(i, vhsSceneWave)
	}
}

// tickChar advances one character's motion then its animation.
func (v *vhsTape) tickChar(i int) {
	if v.path[i] != vhsPathNone {
		v.movePath(i)
	}
	v.stepScene(i)
}

// movePath advances the active path and fires its completion event.
func (v *vhsTape) movePath(i int) {
	id := v.path[i]
	steps := int(v.pathSteps[i])
	if steps == 0 || int(v.pathStep[i]) >= steps || v.pathTravel[i] == 0 {
		v.posX[i] = float64(v.pathCol[i])
		v.posY[i] = float64(v.pathRow[i])
	} else {
		v.pathStep[i]++
		factor := float64(v.pathStep[i]) / float64(steps)
		t := 1.0
		if v.pathSeg[i] != 0 {
			t = min((factor*v.pathTravel[i])/v.pathSeg[i], 1)
		}
		inv := 1 - t
		v.posX[i] = float64(inv*v.originX[i]) + float64(t*float64(v.pathCol[i]))
		v.posY[i] = float64(inv*v.originY[i]) + float64(t*float64(v.pathRow[i]))
	}
	v.curCol[i] = int32(math.RoundToEven(v.posX[i]))
	v.curRow[i] = int32(math.RoundToEven(v.posY[i]))

	if int(v.pathStep[i]) != steps {
		return
	}
	if hold := v.pathHold[i]; hold > 0 && v.holdRemaining[i] == hold {
		v.holdRemaining[i]--
		return
	}
	if v.holdRemaining[i] > 0 {
		v.holdRemaining[i]--
		return
	}
	v.path[i] = vhsPathNone
	if id == vhsPathGlitch {
		v.activatePath(i, vhsPathRestore)
	}
}

// activateScene switches the character's active scene.
func (v *vhsTape) activateScene(i int, id int8) {
	v.scene[i] = id
	idx := 0
	if !vhsSynced(id) {
		idx = int(v.scenes[i*int(vhsSceneCount)+int(id)].idx)
	}
	v.setVisual(i, id, idx)
}

// stepScene advances the active scene and fires its completion event.
func (v *vhsTape) stepScene(i int) {
	id := v.scene[i]
	if id == vhsSceneNone {
		return
	}
	if vhsSynced(id) {
		if v.path[i] == vhsPathNone {
			v.setVisual(i, id, vhsSyncFrames-1)
			v.scenes[i*int(vhsSceneCount)+int(id)] = vhsSceneState{}
			v.scene[i] = vhsSceneNone
			if id == vhsSceneBwd {
				v.activateScene(i, vhsSceneBase)
			}
			return
		}
		progress := 0.0
		if v.pathSteps[i] > 0 {
			progress = float64(v.pathStep[i]) / float64(v.pathSteps[i])
		}
		index := int(math.RoundToEven(float64(vhsSyncFrames-1) * clamp01(progress)))
		v.setVisual(i, id, index)
		return
	}

	st := &v.scenes[i*int(vhsSceneCount)+int(id)]
	v.setVisual(i, id, int(st.idx))
	count := vhsSceneFrameCount(id)
	st.ticks++
	if st.ticks >= vhsSceneFrameDuration(id, int(st.idx)) {
		st.ticks = 0
		st.idx++
		if int(st.idx) >= count {
			st.idx = 0
			v.scene[i] = vhsSceneNone
		}
	}
}

// setVisual applies one scene frame's appearance to a character.
func (v *vhsTape) setVisual(i int, id int8, index int) {
	switch id {
	case vhsSceneBase:
		v.visSym[i] = 0
		v.visFG[i] = v.stable[i]
	case vhsSceneFwd:
		v.visSym[i] = 0
		v.visFG[i] = v.lineColors[min(index, len(v.lineColors)-1)]
	case vhsSceneBwd:
		v.visSym[i] = 0
		v.visFG[i] = v.lineColors[len(v.lineColors)-1-min(index, len(v.lineColors)-1)]
	case vhsSceneWave:
		v.visSym[i] = 0
		v.visFG[i] = v.waveColors[min(index, len(v.waveColors)-1)]
	case vhsSceneSnow:
		if index >= vhsSnowFrames {
			v.visSym[i] = 0
			v.visFG[i] = v.stable[i]
			return
		}
		pick := v.snowPick[i*vhsSnowPickFrames+index]
		v.visSym[i] = vhsSnowChars[pick&3]
		v.visFG[i] = v.noise[pick>>2]
	case vhsSceneFinalSnow:
		pick := v.finalPick[i*vhsFinalSnowFrames+index]
		v.visSym[i] = vhsSnowChars[pick&3]
		v.visFG[i] = v.noise[pick>>2]
	case vhsSceneFinalRedraw:
		if index == 0 {
			v.visSym[i] = '█'
			v.visFG[i] = vhsWhite
		} else {
			v.visSym[i] = 0
			v.visFG[i] = v.final[i]
		}
	}
}

// render paints every glyph for the current frame.
func (v *vhsTape) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i, g := range v.target.Glyphs {
		style := tarang.Style{FG: v.visFG[i]}
		x := int(v.curCol[i]) - 1
		y := v.height - int(v.curRow[i])
		if v.visSym[i] != 0 {
			dst.SetRune(x, y, v.visSym[i], style)
			continue
		}
		dst.SetGlyph(x, y, g, style)
	}
}

// vhsSynced reports whether a scene follows the active path's step count.
func vhsSynced(id int8) bool {
	return id == vhsSceneFwd || id == vhsSceneBwd || id == vhsSceneWave
}

// vhsSceneFrameCount returns a non-synced scene's frame count.
func vhsSceneFrameCount(id int8) int {
	switch id {
	case vhsSceneSnow:
		return vhsSnowPickFrames
	case vhsSceneFinalSnow:
		return vhsFinalSnowFrames
	case vhsSceneFinalRedraw:
		return vhsRedrawFrames
	default:
		return 1
	}
}

// vhsSceneFrameDuration returns how many ticks a scene frame is shown.
func vhsSceneFrameDuration(id int8, index int) int32 {
	switch id {
	case vhsSceneSnow:
		if index >= vhsSnowFrames {
			return 1
		}
		return 2
	case vhsSceneFinalSnow:
		return 2
	case vhsSceneFinalRedraw:
		if index == 0 {
			return vhsRedrawHoldTicks
		}
		return 1
	default:
		return 1
	}
}

// resizeSceneStates resizes a scene-state slice to n, reusing its backing array.
func resizeSceneStates(s []vhsSceneState, n int) []vhsSceneState {
	if cap(s) < n {
		return make([]vhsSceneState, n)
	}
	s = s[:n]
	for i := range s {
		s[i] = vhsSceneState{}
	}
	return s
}

// resizeUints8 resizes a uint8 slice to n, reusing its backing array.
func resizeUints8(s []uint8, n int) []uint8 {
	if cap(s) < n {
		return make([]uint8, n)
	}
	return s[:n]
}
