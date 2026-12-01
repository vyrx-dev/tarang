package effects

import (
	"math"
	"strings"
	"time"

	"github.com/vyrx-dev/tarang"
)

// ThunderstormOption configures a [Thunderstorm] effect.
type ThunderstormOption func(*thunderstormConfig)

type thunderstormConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	boltColor tarang.Color
	rainColor tarang.Color
	custom    bool
}

// WithThunderstormDuration scales the storm to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithThunderstormDuration(d time.Duration) ThunderstormOption {
	return func(c *thunderstormConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithThunderstormGradient sets the color ramp glyphs settle into.
//
// An empty gradient settles glyphs unstyled.
func WithThunderstormGradient(g tarang.Gradient) ThunderstormOption {
	return func(c *thunderstormConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithThunderstormBoltColor sets the color of lightning bolts.
func WithThunderstormBoltColor(c tarang.Color) ThunderstormOption {
	return func(cfg *thunderstormConfig) {
		cfg.boltColor = c
	}
}

// WithThunderstormRainColor sets the color of falling raindrops.
func WithThunderstormRainColor(c tarang.Color) ThunderstormOption {
	return func(cfg *thunderstormConfig) {
		cfg.rainColor = c
	}
}

// TTE ThunderstormConfig defaults.
const (
	tstormGradientSteps  = 12
	tstormStormSeconds   = 12
	tstormStormFrames    = tstormStormSeconds * tteTickRate
	tstormRainInitial    = 50
	tstormSparkInitial   = 200
	tstormSparkMax       = 2000
	tstormStrikeInitial  = 200
	tstormStrikeBatch    = 20
	tstormTextFadeFrames = 8
	tstormTextFadeDur    = 12
	tstormTextGlowFrames = 8
	tstormTextGlowDur    = 6
	tstormFlashFrames    = 15
	tstormFlashDur       = 6
	tstormStrikeFadeNum  = 7
	tstormStrikeFadeDur  = 2
	tstormSparkFrames    = 8
	tstormSparkDur       = 18
	tstormRainDelayMin   = 1
	tstormRainDelayMax   = 7
	tstormRainSpawnMin   = 1
	tstormRainSpawnMax   = 6
	tstormStrikeBase     = 0.008
	tstormBranchChance   = 0.05
	tstormBranchStep     = 0.01
	tstormStrikeBatchMin = 1
	tstormStrikeBatchMax = 3
	tstormSparkBurstMin  = 12
	tstormSparkBurstMax  = 18
	tstormSparkSpeedMin  = 0.1
	tstormSparkSpeedMax  = 0.25
	tstormSparkTargetMin = 4
	tstormSparkTargetMax = 20
	tstormSparkHold      = 30
	tstormRainSpeedMin   = 0.5
	tstormRainSpeedMax   = 1.5
)

var tstormDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8a008a"),
	tarang.MustHex("#00d1ff"),
	tarang.MustHex("#ffffff"),
}

var (
	tstormDefaultBolt   = tarang.MustHex("#68a3e8")
	tstormDefaultRain   = tarang.MustHex("#aaaaff")
	tstormDefaultGlow   = tarang.MustHex("#ef5411")
	tstormDefaultSpark  = tarang.MustHex("#ff4d00")
	tstormBackground    = tarang.MustHex("#000000")
	tstormRainSymbols   = [3]rune{'\\', '.', ','}
	tstormSparkSymbols  = [3]rune{'*', '.', '\''}
	tstormStrikeSymbols = [3]rune{'\\', '/', '|'}
)

// Effect phases, mirroring terminaltexteffects' Thunderstorm iterator.
const (
	tstormPhasePreStorm = iota
	tstormPhaseWaiting
	tstormPhaseStorm
	tstormPhaseComplete
)

// Text scene kinds.
const (
	tstormTextNone int8 = iota
	tstormTextFade
	tstormTextGlow
	tstormTextFlash
	tstormTextUnfade
)

// Strike character phases.
const (
	tstormStrikeHidden int8 = iota
	tstormStrikeStatic
	tstormStrikeFlash
	tstormStrikeFade
)

// Thunderstorm rains over the text, dims it into storm colors, strikes it with
// seeded lightning bolts and sparks, and fades the text back in.
//
// Rain scheduling, lightning geometry and branches, spark paths, glow timing,
// and particle pools replay terminaltexteffects' seeded Mersenne Twister
// stream, so a seeded Tarang run matches TTE tick for tick.
func Thunderstorm(opts ...ThunderstormOption) tarang.Effect {
	cfg := thunderstormConfig{
		gradient:  tarang.NewGradient(tstormDefaultStops[0], tstormDefaultStops[1], tstormDefaultStops[2]),
		boltColor: tstormDefaultBolt,
		rainColor: tstormDefaultRain,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &thunderstorm{
		duration: cfg.duration,
		gradient: cfg.gradient,
		custom:   cfg.custom,
		unstyled: cfg.custom && len(cfg.gradient.Stops) == 0,
		bolt:     cfg.boltColor,
		rain:     cfg.rainColor,
	}
}

type tstormRainDrop struct {
	symbol     rune
	startCol   float64
	startRow   float64
	endCol     float64
	endRow     float64
	total      float64
	maxSteps   int32
	step       int32
	col        int32
	row        int32
	startFrame int32
	active     bool
	visible    bool
}

type tstormSpark struct {
	symbol     rune
	originCol  float64
	originRow  float64
	ctrlCol    float64
	ctrlRow    float64
	endCol     float64
	endRow     float64
	total      float64
	maxSteps   int32
	step       int32
	col        int32
	row        int32
	startFrame int32
	active     bool
	visible    bool
}

type tstormStrikeChar struct {
	symbol     rune
	col        int32
	row        int32
	phase      int8
	flashStart int32
	fadeStart  int32
	y2         float64
	visible    bool
}

type thunderstorm struct {
	duration time.Duration
	gradient tarang.Gradient
	custom   bool
	unstyled bool
	bolt     tarang.Color
	rain     tarang.Color

	target        tarang.Target
	width, height int
	n             int

	col    []int32
	row    []int32
	cell   []int32
	vis    []tarang.Color
	storm  []tarang.Color
	rest   []tarang.Color
	fade   []tarang.Color
	glow   []tarang.Color
	unfade []tarang.Color
	flash  []tarang.Color

	tScene []int8
	tStart []int32
	tY2    []float64

	rainDrops []tstormRainDrop
	rainAvail []int32
	rainOwned int

	sparks     []tstormSpark
	sparkAvail []int32
	sparkOwned int

	strikes     []tstormStrikeChar
	strikeAvail []int32
	strikeOwned int

	stPending        []int32
	stPendingAt      int
	stActivated      []int32
	strikeEnd        int32
	strikeDelay      int
	strikeY2         float64
	strikeInProgress bool
	branchChance     float64

	strikeFlash []tarang.Color
	strikeFade  []tarang.Color
	sparkGlow   []tarang.Color

	textSpectrum []tarang.Color

	rng      ttePythonRand
	rngStart ttePythonRand

	fillStart   int32
	addBase     int32
	idGlyph     []int32
	glyphID     []int32
	glyphOrder  []int32
	addKind     []uint8
	addIndex    []int32
	active      tstormSet
	dead        tstormSet
	snapshot    []int32
	rainID      []int32
	sparkID     []int32
	strikeID    []int32
	pendingGlow []int32

	phase        int
	tick         int
	totalTick    int
	rainDelay    int
	fadeComplete int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' build stream, then dry-runs the storm to
// time explicit durations.
func (s *thunderstorm) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.width, s.height = target.Width, target.Height
	s.n = len(target.Glyphs)
	s.totalTick = 0
	if s.n == 0 || s.width <= 0 || s.height <= 0 {
		s.Reset()
		return
	}

	stops := s.gradient.Stops
	if !s.custom {
		stops = tstormDefaultStops[:]
	}
	s.textSpectrum = s.textSpectrum[:0]
	if len(stops) > 0 {
		s.textSpectrum = tteBuildSpectrum(s.textSpectrum, stops, []int{tstormGradientSteps})
	}

	s.buildText(stops)
	s.buildPalettes()
	s.buildPools(seed)
	s.resetRun()
	for !s.done {
		s.advanceTick()
	}
	s.totalTick = s.tick
	s.resetRun()
}

// buildText records each glyph's cell, final color, and cell lookup.
func (s *thunderstorm) buildText(stops []tarang.Color) {
	n := s.n
	s.col = resizeInt32s(s.col, n)
	s.row = resizeInt32s(s.row, n)
	s.cell = resizeInt32s(s.cell, s.width*s.height)
	for i := range s.cell {
		s.cell[i] = -1
	}
	textBottom, textTop := s.height, 1
	for i, g := range s.target.Glyphs {
		s.col[i] = int32(g.X + 1)
		s.row[i] = int32(s.height - g.Y)
		textBottom = min(textBottom, s.height-g.Y)
		textTop = max(textTop, s.height-g.Y)
		row0 := s.height - 1 - g.Y
		idx := row0*s.width + g.X
		if idx >= 0 && idx < len(s.cell) {
			s.cell[idx] = int32(i)
			for k := 1; k < int(g.Width) && idx+k < (row0+1)*s.width; k++ {
				s.cell[idx+k] = int32(i)
			}
		}
	}
	span := textTop - textBottom
	s.buildIDs(textTop - textBottom + 1)
	s.vis = resizeColors(s.vis, n)
	for i := range n {
		if len(stops) == 0 {
			s.vis[i] = tarang.Color{}
			continue
		}
		frac := 0.0
		if span > 0 {
			frac = (float64(s.row[i]) - float64(textBottom)) / float64(span)
		}
		s.vis[i] = tteSpectrumAt(s.textSpectrum, frac)
	}
}

// buildPalettes precomputes every text scene's color sequence.
func (s *thunderstorm) buildPalettes() {
	n := s.n
	s.storm = resizeColors(s.storm, n)
	s.rest = resizeColors(s.rest, n)
	s.fade = resizeColors(s.fade, n*tstormTextFadeFrames)
	s.glow = resizeColors(s.glow, n*tstormTextGlowFrames)
	s.unfade = resizeColors(s.unfade, n*tstormTextFadeFrames)
	s.flash = resizeColors(s.flash, n*tstormFlashFrames)
	s.tScene = resizeInt8s(s.tScene, n)
	s.tStart = resizeInt32s(s.tStart, n)
	s.tY2 = resizeFloats(s.tY2, n)

	for i := range n {
		visible := s.vis[i]
		if s.unstyled {
			s.storm[i] = tarang.Color{}
			s.rest[i] = tarang.Color{}
			for k := range tstormTextFadeFrames {
				s.fade[i*tstormTextFadeFrames+k] = tarang.Color{}
				s.unfade[i*tstormTextFadeFrames+k] = tarang.Color{}
			}
			for k := range tstormTextGlowFrames {
				s.glow[i*tstormTextGlowFrames+k] = tarang.Color{}
			}
			for k := range tstormFlashFrames {
				s.flash[i*tstormFlashFrames+k] = tarang.Color{}
			}
			continue
		}
		storm := tteAdjustBrightness(visible, 0.5)
		s.storm[i] = storm
		s.rest[i] = visible
		fade := s.fade[i*tstormTextFadeFrames : (i+1)*tstormTextFadeFrames]
		tteBuildSpectrum(fade[:0], []tarang.Color{visible, storm}, []int{tstormTextFadeFrames - 1})
		unfade := s.unfade[i*tstormTextFadeFrames : (i+1)*tstormTextFadeFrames]
		for k := range tstormTextFadeFrames {
			unfade[k] = fade[tstormTextFadeFrames-1-k]
		}
		glow := s.glow[i*tstormTextGlowFrames : (i+1)*tstormTextGlowFrames]
		tteBuildSpectrum(glow[:0], []tarang.Color{tstormDefaultGlow, storm}, []int{tstormTextGlowFrames - 1})
		flash := s.flash[i*tstormFlashFrames : (i+1)*tstormFlashFrames]
		tteBuildSpectrum(flash[:0], []tarang.Color{storm, tteAdjustBrightness(visible, 1.7), storm}, []int{tstormFlashFrames / 2})
	}

	s.strikeFlash = resizeColors(s.strikeFlash, tstormFlashFrames)
	tteBuildSpectrum(s.strikeFlash[:0], []tarang.Color{s.bolt, tteAdjustBrightness(s.bolt, 1.7), s.bolt}, []int{tstormFlashFrames / 2})
	s.strikeFade = resizeColors(s.strikeFade, tstormStrikeFadeNum)
	tteBuildSpectrum(s.strikeFade[:0], []tarang.Color{s.bolt, tstormBackground}, []int{tstormStrikeFadeNum - 1})
	s.sparkGlow = resizeColors(s.sparkGlow, tstormSparkFrames)
	tteBuildSpectrum(s.sparkGlow[:0], []tarang.Color{tstormDefaultSpark, tstormBackground}, []int{tstormSparkFrames - 1})
}

// buildPools creates the seeded rain, spark, and strike character pools.
func (s *thunderstorm) buildPools(seed uint64) {
	s.rng = newTTEPythonRand(seed)

	s.rainOwned = 0
	s.sparkOwned = 0
	s.strikeOwned = 0
	s.rainDrops = s.rainDrops[:0]
	s.rainAvail = s.rainAvail[:0]
	for range tstormRainInitial {
		s.rainAvail = append(s.rainAvail, int32(s.createRain()))
	}
	s.sparks = s.sparks[:0]
	s.sparkAvail = s.sparkAvail[:0]
	for range tstormSparkInitial {
		s.sparkAvail = append(s.sparkAvail, int32(s.createSpark()))
	}
	s.strikes = s.strikes[:0]
	s.strikeAvail = s.strikeAvail[:0]
	for range tstormStrikeInitial {
		s.createStrike()
	}

	s.rngStart = s.rng
}

// createRain appends one available raindrop with a seeded symbol.
func (s *thunderstorm) createRain() int {
	idx := s.rainOwned
	symbol := tstormRainSymbols[s.rng.below(len(tstormRainSymbols))]
	if idx >= len(s.rainDrops) {
		s.rainDrops = append(s.rainDrops, tstormRainDrop{})
	}
	s.rainDrops[idx] = tstormRainDrop{symbol: symbol}
	s.rainOwned++
	s.rainID = append(s.rainID, s.addBase+int32(len(s.addKind)))
	s.logAdd(tstormAddRain, idx)
	return idx
}

// createSpark appends one available spark with a seeded symbol.
func (s *thunderstorm) createSpark() int {
	idx := s.sparkOwned
	symbol := tstormSparkSymbols[s.rng.below(len(tstormSparkSymbols))]
	if idx >= len(s.sparks) {
		s.sparks = append(s.sparks, tstormSpark{})
	}
	s.sparks[idx] = tstormSpark{symbol: symbol}
	s.sparkOwned++
	s.sparkID = append(s.sparkID, s.addBase+int32(len(s.addKind)))
	s.logAdd(tstormAddSpark, idx)
	return idx
}

// createStrike appends one available lightning character.
func (s *thunderstorm) createStrike() {
	idx := s.strikeOwned
	if idx >= len(s.strikes) {
		s.strikes = append(s.strikes, tstormStrikeChar{})
	}
	s.strikes[idx] = tstormStrikeChar{}
	s.strikeAvail = append(s.strikeAvail, int32(idx))
	s.strikeOwned++
	s.strikeID = append(s.strikeID, s.addBase+int32(len(s.addKind)))
	s.logAdd(tstormAddStrike, idx)
}

// acquireRain returns a raindrop, growing the pool when exhausted.
func (s *thunderstorm) acquireRain() int {
	if len(s.rainAvail) > 0 {
		idx := s.rainAvail[len(s.rainAvail)-1]
		s.rainAvail = s.rainAvail[:len(s.rainAvail)-1]
		return int(idx)
	}
	return s.createRain()
}

// acquireSpark returns a spark, respecting the pool cap.
func (s *thunderstorm) acquireSpark() int {
	if len(s.sparkAvail) > 0 {
		idx := s.sparkAvail[len(s.sparkAvail)-1]
		s.sparkAvail = s.sparkAvail[:len(s.sparkAvail)-1]
		return int(idx)
	}
	if s.sparkOwned >= tstormSparkMax {
		return -1
	}
	return s.createSpark()
}

// acquireStrike returns a lightning character, creating a batch when empty.
func (s *thunderstorm) acquireStrike() int {
	if len(s.strikeAvail) == 0 {
		for range tstormStrikeBatch {
			s.createStrike()
		}
	}
	idx := s.strikeAvail[len(s.strikeAvail)-1]
	s.strikeAvail = s.strikeAvail[:len(s.strikeAvail)-1]
	return int(idx)
}

// resetRun restores the seeded build state for deterministic replay.
func (s *thunderstorm) resetRun() {
	s.rng = s.rngStart
	s.tick = 0
	s.phase = tstormPhasePreStorm
	s.done = false
	s.rainDelay = 0
	s.strikeDelay = 0
	s.fadeComplete = 0
	s.strikeEnd = -1
	s.strikeInProgress = false
	s.branchChance = tstormBranchChance
	s.stPending = s.stPending[:0]
	s.stPendingAt = 0
	s.stActivated = s.stActivated[:0]
	for i := range s.tScene {
		s.tScene[i] = tstormTextNone
		s.tStart[i] = 0
		s.tY2[i] = 0
		s.rest[i] = s.vis[i]
	}
	s.rainAvail = s.rainAvail[:0]
	for i := 0; i < tstormRainInitial && i < len(s.rainDrops); i++ {
		s.rainAvail = append(s.rainAvail, int32(i))
		s.rainDrops[i].active = false
		s.rainDrops[i].visible = false
	}
	s.sparkAvail = s.sparkAvail[:0]
	for i := 0; i < tstormSparkInitial && i < len(s.sparks); i++ {
		s.sparkAvail = append(s.sparkAvail, int32(i))
		s.sparks[i].active = false
		s.sparks[i].visible = false
	}
	initialAdds := min(len(s.addKind), tstormRainInitial+tstormSparkInitial+tstormStrikeInitial)
	s.addKind = s.addKind[:initialAdds]
	s.addIndex = s.addIndex[:initialAdds]
	s.rainID = s.rainID[:min(len(s.rainID), tstormRainInitial)]
	s.sparkID = s.sparkID[:min(len(s.sparkID), tstormSparkInitial)]
	s.strikeID = s.strikeID[:min(len(s.strikeID), tstormStrikeInitial)]
	s.active.init()
	s.dead.init()
	s.snapshot = s.snapshot[:0]
	s.pendingGlow = s.pendingGlow[:0]
	s.strikeAvail = s.strikeAvail[:0]
	for i := 0; i < tstormStrikeInitial && i < len(s.strikes); i++ {
		s.strikeAvail = append(s.strikeAvail, int32(i))
		s.strikes[i].phase = tstormStrikeHidden
		s.strikes[i].visible = false
	}
	s.rainOwned = tstormRainInitial
	s.sparkOwned = tstormSparkInitial
	s.strikeOwned = tstormStrikeInitial
}

// activateTextScene switches every glyph to a scene starting this frame.
func (s *thunderstorm) activateTextScene(scene int8, frame int32) {
	for _, order := range s.glyphOrder {
		i := int(order)
		s.tScene[i] = scene
		s.tStart[i] = frame
		if s.glyphID[i] >= 0 {
			s.active.add(s.glyphID[i])
		}
	}
}

// Reset rewinds the storm, keeping the precomputed timeline.
func (s *thunderstorm) Reset() {
	s.resetRun()
	s.elapsed = 0
	s.drawnInitial = false
	s.done = s.n == 0
	s.tick = 0
}

// Step advances the storm by dt and draws the current frame.
func (s *thunderstorm) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
func (s *thunderstorm) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick performs one terminaltexteffects frame.
func (s *thunderstorm) advanceTick() {
	if s.done {
		return
	}
	s.tick++
	t := s.tick

	switch s.phase {
	case tstormPhasePreStorm:
		s.activateTextScene(tstormTextFade, int32(t))
		s.phase = tstormPhaseWaiting
	case tstormPhaseStorm:
		s.rainTick(t)
		if !s.strikeInProgress && s.rng.float64() < tstormStrikeBase {
			s.strikeInProgress = true
			s.lightningStrike()
		}
		if s.strikeInProgress {
			s.stepStrike(t)
		}
		for _, gi := range s.pendingGlow {
			if id := s.glyphID[gi]; id >= 0 {
				s.active.add(id)
			}
		}
		s.pendingGlow = s.pendingGlow[:0]
		if t >= s.fadeComplete+tstormStormFrames && !s.strikeInProgress {
			s.activateTextScene(tstormTextUnfade, int32(t))
			s.phase = tstormPhaseComplete
		}
	}

	s.update(t)
	if s.phase == tstormPhaseComplete && !s.anyActive() {
		s.done = true
	}
}

// rainTick emits raindrops on terminaltexteffects' seeded schedule.
func (s *thunderstorm) rainTick(frame int) {
	if s.rainDelay > 0 {
		s.rainDelay--
		return
	}
	count := tstormRainSpawnMin + s.rng.below(tstormRainSpawnMax-tstormRainSpawnMin+1)
	top := s.height
	for range count {
		spawn := 1 - top + s.rng.below(top+s.width)
		s.emitRain(spawn-1, top+1, frame)
	}
	s.rainDelay = tstormRainDelayMin + s.rng.below(tstormRainDelayMax-tstormRainDelayMin+1)
}

// emitRain starts one seeded raindrop falling across the canvas.
func (s *thunderstorm) emitRain(col, row, frame int) {
	idx := s.acquireRain()
	drop := &s.rainDrops[idx]
	drop.active = true
	drop.visible = true
	drop.startFrame = int32(frame)
	drop.startCol = float64(col)
	drop.startRow = float64(row)
	drop.endCol = float64(col + s.height + 1)
	drop.endRow = 0
	dx := drop.endCol - drop.startCol
	dy := (drop.endRow - drop.startRow) * 2
	drop.total = tteHypot(dx, dy)
	speed := tstormRainSpeedMin + (tstormRainSpeedMax-tstormRainSpeedMin)*s.rng.float64()
	drop.maxSteps = int32(math.RoundToEven(drop.total / speed))
	drop.step = 0
	drop.col = int32(math.RoundToEven(drop.startCol))
	drop.row = int32(math.RoundToEven(drop.startRow))
	if idx < len(s.rainID) {
		s.active.add(s.rainID[idx])
	}
}

// lightningStrike builds one seeded lightning bolt with branches.
func (s *thunderstorm) lightningStrike() {
	s.stPending = s.stPending[:0]
	s.stPendingAt = 0
	s.stActivated = s.stActivated[:0]
	s.strikeEnd = -1
	s.branchChance = tstormBranchChance
	s.setupStrike(0, 0, false)
	s.strikeY2 = -0.6 + 1.0*s.rng.float64()
}

// setupStrike walks one vertical path, recursing into branches.
func (s *thunderstorm) setupStrike(col, row int32, branch bool) {
	if !branch {
		col = int32(1 + s.rng.below(s.width))
		row = int32(s.height)
	}
	branchPending := branch
	for row >= 1 {
		var symbol rune
		if branchPending {
			// terminaltexteffects reads the parent's input symbol, which is
			// always "|" for pooled strike characters, so every branch starts
			// with the same seeded diagonal choice.
			if s.rng.below(2) == 1 {
				col++
				symbol = '\\'
			} else {
				col--
				symbol = '/'
			}
		} else {
			symbol = tstormStrikeSymbols[s.rng.below(len(tstormStrikeSymbols))]
		}

		idx := s.acquireStrike()
		strike := &s.strikes[idx]
		strike.symbol = symbol
		strike.col = col
		strike.row = row
		strike.phase = tstormStrikeHidden
		strike.visible = false
		parentCol, parentRow := col, row
		row--
		switch symbol {
		case '\\':
			col++
		case '/':
			col--
		}
		s.stPending = append(s.stPending, int32(idx))
		if s.rng.float64() < s.branchChance && !branchPending {
			s.branchChance -= tstormBranchStep
			s.setupStrike(parentCol, parentRow, true)
		}
		branchPending = false
	}
	s.branchChance = tstormBranchChance
}

// stepStrike activates pending lightning characters in seeded batches.
func (s *thunderstorm) stepStrike(frame int) {
	if s.strikeDelay > 0 {
		s.strikeDelay--
		return
	}
	if s.stPendingAt >= len(s.stPending) {
		return
	}
	batches := tstormStrikeBatchMin + s.rng.below(tstormStrikeBatchMax-tstormStrikeBatchMin+1)
	for range batches {
		if s.stPendingAt >= len(s.stPending) {
			break
		}
		idx := s.stPending[s.stPendingAt]
		s.stPendingAt++
		strike := &s.strikes[idx]
		strike.phase = tstormStrikeStatic
		strike.visible = true
		s.stActivated = append(s.stActivated, idx)
		s.strikeDelay = 1

		if s.stPendingAt >= len(s.stPending) {
			burst := tstormSparkBurstMin + s.rng.below(tstormSparkBurstMax-tstormSparkBurstMin+1)
			for range burst {
				s.emitSpark(int(strike.col), int(strike.row), frame)
			}
			for _, active := range s.stActivated {
				a := &s.strikes[active]
				a.phase = tstormStrikeFlash
				a.flashStart = int32(frame)
				a.y2 = s.strikeY2
				if int(active) < len(s.strikeID) {
					s.active.add(s.strikeID[active])
				}
			}
			s.stActivated = s.stActivated[:0]
			s.strikeEnd = idx
			for _, order := range s.glyphOrder {
				i := int(order)
				s.tScene[i] = tstormTextFlash
				s.tStart[i] = int32(frame)
				s.tY2[i] = s.strikeY2
				if s.glyphID[i] >= 0 {
					s.active.add(s.glyphID[i])
				}
			}
		}
	}
}

// sign mirrors random.choice((1, -1)).
func (s *thunderstorm) sign() int {
	if s.rng.below(2) == 1 {
		return -1
	}
	return 1
}

// emitSpark sends one spark from a lightning impact along a seeded bezier path.
func (s *thunderstorm) emitSpark(col, row, frame int) {
	idx := s.acquireSpark()
	if idx < 0 {
		return
	}
	spark := &s.sparks[idx]
	spark.active = true
	spark.visible = true
	spark.startFrame = int32(frame)
	spark.originCol = float64(col)
	spark.originRow = float64(row)
	speed := tstormSparkSpeedMin + (tstormSparkSpeedMax-tstormSparkSpeedMin)*s.rng.float64()
	targetCol := col + (tstormSparkTargetMin+s.rng.below(tstormSparkTargetMax-tstormSparkTargetMin+1))*s.sign()
	bezierCol := col - tstormFloorDiv(col-targetCol, 2)
	controlRow := 1 + s.rng.below(s.height)
	spark.endCol = float64(targetCol)
	spark.endRow = 1
	spark.ctrlCol = float64(bezierCol)
	spark.ctrlRow = float64(controlRow)
	spark.total = tstormCurveLength(
		tstormPoint{spark.originCol, spark.originRow * 2},
		tstormPoint{spark.ctrlCol, spark.ctrlRow * 2},
		tstormPoint{spark.endCol, spark.endRow * 2},
	)
	spark.maxSteps = int32(math.RoundToEven(spark.total / speed))
	spark.step = 0
	spark.col = int32(math.RoundToEven(spark.originCol))
	spark.row = int32(math.RoundToEven(spark.originRow))
	if idx < len(s.sparkID) {
		s.active.add(s.sparkID[idx])
	}
}

// update ticks every active character in terminaltexteffects' set order.
func (s *thunderstorm) update(frame int) {
	s.snapshot = s.snapshot[:0]
	for i := range s.active.table {
		e := s.active.table[i]
		if e.key != 0 {
			s.snapshot = append(s.snapshot, e.key-1)
		}
	}
	for _, id := range s.snapshot {
		if id < s.fillStart {
			if gi := s.idGlyph[id]; gi >= 0 {
				s.tickText(int(gi), frame)
			}
			continue
		}
		pos := int(id - s.addBase)
		if pos < 0 || pos >= len(s.addKind) {
			continue
		}
		switch s.addKind[pos] {
		case tstormAddRain:
			drop := &s.rainDrops[s.addIndex[pos]]
			if drop.active && s.moveRain(drop) {
				s.rainAvail = append(s.rainAvail, s.addIndex[pos])
				s.active.discard(id)
			}
		case tstormAddSpark:
			spark := &s.sparks[s.addIndex[pos]]
			if !spark.active {
				continue
			}
			s.moveSpark(spark)
			if frame-int(spark.startFrame) >= tstormSparkFrames*tstormSparkDur-1 {
				spark.active = false
				spark.visible = false
				s.sparkAvail = append(s.sparkAvail, s.addIndex[pos])
				s.active.discard(id)
			}
		case tstormAddStrike:
			strike := &s.strikes[s.addIndex[pos]]
			switch strike.phase {
			case tstormStrikeFlash:
				if frame == int(strike.flashStart)+tstormFlashFrames*tstormFlashDur-1 {
					strike.phase = tstormStrikeFade
					strike.fadeStart = int32(frame) + 1
				}
			case tstormStrikeFade:
				if frame >= int(strike.fadeStart)+tstormStrikeFadeNum*tstormStrikeFadeDur-1 {
					strike.visible = false
					strike.phase = tstormStrikeHidden
					s.makeCharGlow(int(strike.col), int(strike.row))
					s.strikeAvail = append(s.strikeAvail, s.addIndex[pos])
					if s.addIndex[pos] == s.strikeEnd {
						s.strikeInProgress = false
						s.strikeEnd = -1
					}
				}
			}
		}
	}

	s.dead.init()
	for i := range s.active.table {
		e := s.active.table[i]
		if e.key != 0 && !s.charActive(e.key-1) {
			s.dead.add(e.key - 1)
		}
	}
	for i := range s.dead.table {
		e := s.dead.table[i]
		if e.key != 0 {
			s.active.discard(e.key - 1)
		}
	}
	s.active.reconcile()
}

// charActive mirrors EffectCharacter.is_active for a character id.
func (s *thunderstorm) charActive(id int32) bool {
	if id < s.fillStart {
		gi := s.idGlyph[id]
		return gi >= 0 && s.tScene[gi] != tstormTextNone
	}
	pos := int(id - s.addBase)
	if pos < 0 || pos >= len(s.addKind) {
		return false
	}
	switch s.addKind[pos] {
	case tstormAddRain:
		return s.rainDrops[s.addIndex[pos]].active
	case tstormAddSpark:
		return s.sparks[s.addIndex[pos]].active
	case tstormAddStrike:
		phase := s.strikes[s.addIndex[pos]].phase
		return phase == tstormStrikeFlash || phase == tstormStrikeFade
	default:
		return false
	}
}

// tickText completes text scenes at their terminal frame.
func (s *thunderstorm) tickText(i, frame int) {
	scene := s.tScene[i]
	if scene == tstormTextNone {
		return
	}
	if frame < int(s.tStart[i]) {
		return
	}
	u := frame - int(s.tStart[i]) + 1
	if u < s.textTicks(scene) {
		return
	}
	switch scene {
	case tstormTextUnfade:
		s.rest[i] = s.vis[i]
	case tstormTextFade:
		s.rest[i] = s.storm[i]
		if s.fadeComplete == 0 {
			s.fadeComplete = frame
			s.phase = tstormPhaseStorm
		}
	default:
		s.rest[i] = s.storm[i]
	}
	s.tScene[i] = tstormTextNone
}

// textTicks returns a text scene's total playback ticks.
func (s *thunderstorm) textTicks(scene int8) int {
	switch scene {
	case tstormTextFade, tstormTextUnfade:
		return tstormTextFadeFrames * tstormTextFadeDur
	case tstormTextGlow:
		return tstormTextGlowFrames * tstormTextGlowDur
	case tstormTextFlash:
		return tstormFlashFrames * tstormFlashDur
	default:
		return 0
	}
}

// moveRain advances one raindrop and completes it at the end of its path.
func (s *thunderstorm) moveRain(drop *tstormRainDrop) bool {
	if drop.maxSteps == 0 || drop.step >= drop.maxSteps || drop.total == 0 {
		drop.col = int32(math.RoundToEven(drop.endCol))
		drop.row = int32(math.RoundToEven(drop.endRow))
		drop.active = false
		drop.visible = false
		return true
	}
	drop.step++
	factor := float64(drop.step) / float64(drop.maxSteps)
	dist := factor * drop.total
	t := dist / drop.total
	if t > 1 {
		t = 1
	}
	u := 1 - t
	x := u*drop.startCol + t*drop.endCol
	y := u*drop.startRow + t*drop.endRow
	drop.col = int32(math.RoundToEven(x))
	drop.row = int32(math.RoundToEven(y))
	if drop.step >= drop.maxSteps {
		drop.active = false
		drop.visible = false
		return true
	}
	return false
}

// moveSpark advances one spark along its eased bezier path.
func (s *thunderstorm) moveSpark(spark *tstormSpark) {
	if spark.step < spark.maxSteps && spark.total > 0 {
		spark.step++
		r := float64(spark.step) / float64(spark.maxSteps)
		inv := 1 - r
		factor := 1 - inv*inv*inv*inv*inv
		dist := factor * spark.total
		t := dist / spark.total
		u := 1 - t
		px := u*u*spark.originCol + 2*u*t*spark.ctrlCol + t*t*spark.endCol
		py := u*u*spark.originRow + 2*u*t*spark.ctrlRow + t*t*spark.endRow
		spark.col = int32(math.RoundToEven(px))
		spark.row = int32(math.RoundToEven(py))
	}
}

// makeCharGlow starts the post-strike glow scene on a struck glyph.
func (s *thunderstorm) makeCharGlow(col, row int) {
	if col < 1 || col > s.width || row < 1 || row > s.height {
		return
	}
	idx := s.cell[(row-1)*s.width+(col-1)]
	if idx < 0 {
		return
	}
	s.tScene[idx] = tstormTextGlow
	s.tStart[idx] = int32(s.tick) + 1
	s.pendingGlow = append(s.pendingGlow, idx)
}

// anyActive reports whether any character is still animating.
func (s *thunderstorm) anyActive() bool {
	for i := range s.active.table {
		if s.active.table[i].key != 0 {
			return true
		}
	}
	return false
}

// render paints text, rain, lightning, and sparks in terminaltexteffects'
// painter order.
func (s *thunderstorm) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range s.n {
		color := s.textColor(i)
		dst.SetGlyph(int(s.col[i])-1, s.height-int(s.row[i]), s.target.Glyphs[i], tarang.Style{FG: color})
	}
	rainStyle := tarang.Style{FG: s.rain}
	// Rain and lightning characters share layer 1; terminaltexteffects paints
	// them by character id, which interleaves as pools grow.
	for pos := range s.addKind {
		switch s.addKind[pos] {
		case tstormAddRain:
			drop := &s.rainDrops[s.addIndex[pos]]
			if drop.visible {
				dst.SetRune(int(drop.col)-1, s.height-int(drop.row), drop.symbol, rainStyle)
			}
		case tstormAddStrike:
			strike := &s.strikes[s.addIndex[pos]]
			if strike.visible {
				dst.SetRune(int(strike.col)-1, s.height-int(strike.row), strike.symbol, tarang.Style{FG: s.strikeColor(strike)})
			}
		}
	}
	for i := 0; i < s.sparkOwned; i++ {
		spark := &s.sparks[i]
		if !spark.visible {
			continue
		}
		dst.SetRune(int(spark.col)-1, s.height-int(spark.row), spark.symbol, tarang.Style{FG: s.sparkColor(spark)})
	}
}

// textColor resolves a glyph's current scene color.
func (s *thunderstorm) textColor(i int) tarang.Color {
	scene := s.tScene[i]
	if scene == tstormTextNone {
		return s.rest[i]
	}
	start := int(s.tStart[i])
	frame := s.tick
	if frame < start-1 {
		return s.rest[i]
	}
	if frame == start-1 {
		return s.textPalette(scene, i)[0]
	}
	u := frame - start + 1
	u = max(u, 1)
	palette := s.textPalette(scene, i)
	switch scene {
	case tstormTextFlash:
		return palette[tstormEasedFrame(u, tstormFlashFrames, tstormFlashDur, s.tY2[i], false)]
	case tstormTextGlow:
		return palette[min((u-1)/tstormTextGlowDur, tstormTextGlowFrames-1)]
	default:
		return palette[min((u-1)/tstormTextFadeDur, tstormTextFadeFrames-1)]
	}
}

// textPalette returns the flat color sequence for one text scene.
func (s *thunderstorm) textPalette(scene int8, i int) []tarang.Color {
	switch scene {
	case tstormTextFade:
		return s.fade[i*tstormTextFadeFrames : (i+1)*tstormTextFadeFrames]
	case tstormTextGlow:
		return s.glow[i*tstormTextGlowFrames : (i+1)*tstormTextGlowFrames]
	case tstormTextFlash:
		return s.flash[i*tstormFlashFrames : (i+1)*tstormFlashFrames]
	default:
		return s.unfade[i*tstormTextFadeFrames : (i+1)*tstormTextFadeFrames]
	}
}

// strikeColor resolves a lightning character's flash or fade color.
func (s *thunderstorm) strikeColor(strike *tstormStrikeChar) tarang.Color {
	switch strike.phase {
	case tstormStrikeStatic:
		return s.bolt
	case tstormStrikeFlash:
		u := s.tick - int(strike.flashStart) + 1
		u = max(u, 1)
		return s.strikeFlash[tstormEasedFrame(u, tstormFlashFrames, tstormFlashDur, strike.y2, false)]
	case tstormStrikeFade:
		start := int(strike.fadeStart)
		if s.tick == start-1 {
			return s.strikeFade[0]
		}
		u := s.tick - start + 1
		u = max(u, 1)
		return s.strikeFade[min((u-1)/tstormStrikeFadeDur, tstormStrikeFadeNum-1)]
	default:
		return s.bolt
	}
}

// sparkColor resolves a spark's eased glow color.
func (s *thunderstorm) sparkColor(spark *tstormSpark) tarang.Color {
	u := s.tick - int(spark.startFrame) + 1
	u = max(u, 1)
	return s.sparkGlow[tstormEasedFrame(u, tstormSparkFrames, tstormSparkDur, 0, true)]
}

// tstormPoint is a 2D point in terminaltext effects' cell space.
type tstormPoint struct{ x, y float64 }

// tstormCurveLength mirrors geometry.find_length_of_bezier_curve for a
// quadratic curve without allocating.
func tstormCurveLength(a, b, c tstormPoint) float64 {
	var recurse func(a, b, c tstormPoint, depth int) float64
	recurse = func(a, b, c tstormPoint, depth int) float64 {
		chord := tstormDist(a, c)
		polygon := tstormDist(a, b) + tstormDist(b, c)
		if depth >= 12 || polygon-chord <= 1e-4 {
			return (polygon + chord) / 2
		}
		ab := tstormMid(a, b)
		bc := tstormMid(b, c)
		abc := tstormMid(ab, bc)
		return recurse(a, ab, abc, depth+1) + recurse(abc, bc, c, depth+1)
	}
	return recurse(a, b, c, 0)
}

func tstormMid(a, b tstormPoint) tstormPoint {
	return tstormPoint{x: (a.x + b.x) / 2, y: (a.y + b.y) / 2}
}

func tstormDist(a, b tstormPoint) float64 {
	return tteHypot(b.x-a.x, b.y-a.y)
}

// tstormFloorDiv mirrors Python's floor division for a positive divisor.
func tstormFloorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// tstormEasedFrame resolves an eased scene's frame from its update count.
func tstormEasedFrame(u, frames, duration int, y2 float64, circular bool) int {
	step := max(u-1, 0)
	total := frames * duration
	if step >= total {
		step = total - 1
	}
	progress := float64(step) / float64(total-1)
	var factor float64
	if circular {
		factor = 1 - math.Sqrt(1-progress*progress)
	} else {
		factor = tstormBezierEase(progress, y2)
	}
	index := int(math.RoundToEven(factor * float64(total-1)))
	if index < 0 {
		index = 0
	} else if index >= total {
		index = total - 1
	}
	position := 0
	for position < frames && index >= (position+1)*duration {
		position++
	}
	return min(position, frames-1)
}

// tstormBezierEase mirrors easing.make_easing(0, 1.6, 1, y2).
func tstormBezierEase(progress, y2 float64) float64 {
	if progress <= 0 {
		return 0
	}
	if progress >= 1 {
		return 1
	}
	lower, upper := 0.0, 1.0
	t := progress
	for range 50 {
		xEst := tstormCurveX(t)
		if xEst == progress {
			break
		}
		if xEst < progress {
			lower = t
		} else {
			upper = t
		}
		derivative := 6 * (1 - t) * t
		candidate := -1.0
		if derivative > 0 {
			candidate = t - (xEst-progress)/derivative
		}
		if !(lower < candidate && candidate < upper) {
			candidate = (lower + upper) / 2
		}
		if math.Abs(candidate-t) <= 1e-12 {
			t = candidate
			break
		}
		t = candidate
	}
	return tstormCurveY(t, y2)
}

func tstormCurveX(t float64) float64 {
	u := 1 - t
	return 3*u*(t*t) + t*t*t
}

func tstormCurveY(t, y2 float64) float64 {
	u := 1 - t
	return 3*1.6*u*u*t + 3*y2*u*t*t + t*t*t
}

// resizeInt8s resizes an int8 slice to n, reusing its backing array.
func resizeInt8s(s []int8, n int) []int8 {
	if cap(s) < n {
		return make([]int8, n)
	}
	return s[:n]
}

// ── CPython set emulation ───────────────────────────────────────────────────
//
// terminaltexteffects iterates active characters from a Python set keyed by
// character id. The resulting iteration order decides particle reclaim order
// and therefore which pooled symbol is reused later, so seeded runs need the
// same table layout.

type tstormSetEntry struct {
	key  int32
	hash int32
}

type tstormSet struct {
	bufA, bufB []tstormSetEntry
	table      []tstormSetEntry
	tableIsA   bool
	fill, used int
	small      bool
}

func (s *tstormSet) init() {
	if s.bufA == nil {
		s.bufA = make([]tstormSetEntry, 4096)
		s.bufB = make([]tstormSetEntry, 4096)
	}
	s.table = s.bufA[:8]
	s.tableIsA = true
	for i := range s.table {
		s.table[i] = tstormSetEntry{}
	}
	for i := range s.bufB {
		s.bufB[i] = tstormSetEntry{}
	}
	s.fill, s.used = 0, 0
	s.small = true
}

func (s *tstormSet) add(id int32) {
	key := id + 1
	if s.contains(id) {
		return
	}
	hash := id
	mask := len(s.table) - 1
	i := int(uint32(hash)) & mask
	freeslot := -1
	perturb := uint32(hash)
	for {
		count := 1
		if i+9 <= mask {
			count = 10
		}
		for j := 0; j < count; j++ {
			e := &s.table[i+j]
			if e.hash == 0 && e.key == 0 {
				if freeslot >= 0 {
					s.table[freeslot] = tstormSetEntry{key: key, hash: hash}
					s.used++
					return
				}
				e.key = key
				e.hash = hash
				s.fill++
				s.used++
				if s.fill*5 >= mask*3 {
					s.resize(s.used * 4)
				}
				return
			}
			if e.hash == hash && e.key == key {
				return
			}
			if e.hash == -1 {
				freeslot = i + j
			}
		}
		perturb >>= 5
		i = (i*5 + 1 + int(perturb)) & mask
	}
}

func (s *tstormSet) contains(id int32) bool {
	return s.lookup(id) >= 0
}

func (s *tstormSet) lookup(id int32) int {
	key := id + 1
	hash := id
	mask := len(s.table) - 1
	i := int(uint32(hash)) & mask
	perturb := uint32(hash)
	for {
		count := 1
		if i+9 <= mask {
			count = 10
		}
		for j := 0; j < count; j++ {
			e := &s.table[i+j]
			if e.hash == 0 && e.key == 0 {
				return -1
			}
			if e.hash == hash && e.key == key {
				return i + j
			}
		}
		perturb >>= 5
		i = (i*5 + 1 + int(perturb)) & mask
	}
}

func (s *tstormSet) discard(id int32) {
	pos := s.lookup(id)
	if pos < 0 {
		return
	}
	s.table[pos] = tstormSetEntry{key: 0, hash: -1}
	s.used--
}

// reconcile drops accumulated dummy slots like set.difference_update.
func (s *tstormSet) reconcile() {
	if s.fill-s.used <= (len(s.table)-1)/4 {
		return
	}
	s.resize(s.used * 4)
}

func (s *tstormSet) resize(minused int) {
	newsize := 8
	for newsize <= minused {
		newsize <<= 1
	}
	if newsize == 8 && s.small && s.fill == s.used {
		return
	}
	var next []tstormSetEntry
	if s.tableIsA {
		if cap(s.bufB) < newsize {
			s.bufB = make([]tstormSetEntry, newsize)
		}
		next = s.bufB[:newsize]
	} else {
		if cap(s.bufA) < newsize {
			s.bufA = make([]tstormSetEntry, newsize)
		}
		next = s.bufA[:newsize]
	}
	for i := range next {
		next[i] = tstormSetEntry{}
	}
	mask := newsize - 1
	for i := range s.table {
		e := s.table[i]
		if e.key == 0 {
			continue
		}
		pos := int(uint32(e.hash)) & mask
		perturb := uint32(e.hash)
		for {
			count := 1
			if pos+9 <= mask {
				count = 10
			}
			placed := false
			for j := 0; j < count; j++ {
				if next[pos+j].key == 0 {
					next[pos+j] = e
					placed = true
					break
				}
			}
			if placed {
				break
			}
			perturb >>= 5
			pos = (pos*5 + 1 + int(perturb)) & mask
		}
	}
	s.table = next
	s.tableIsA = !s.tableIsA
	s.fill = s.used
	s.small = newsize == 8
}

// buildIDs reconstructs terminaltexteffects' parser character ids so set
// iteration order matches a seeded TTE run.
func (s *thunderstorm) buildIDs(rows int) {
	lines := strings.Split(s.target.Text, "\n")
	lineEnd := make([]int, len(lines))
	for _, g := range s.target.Glyphs {
		if g.Y < len(lineEnd) {
			lineEnd[g.Y] = max(lineEnd[g.Y], g.X+int(g.Width))
		}
	}
	maxLine := 0
	for _, end := range lineEnd {
		maxLine = max(maxLine, end)
	}
	pad := max(0, s.width-maxLine)
	origWidth := make([]int, len(lines))
	maxOrig := 1
	for i, end := range lineEnd {
		origWidth[i] = max(0, end-pad)
		maxOrig = max(maxOrig, origWidth[i])
	}
	occupied := 0
	for _, g := range s.target.Glyphs {
		occupied += int(g.Width)
	}
	s.fillStart = int32(rows * maxOrig)
	s.addBase = s.fillStart + int32(s.width*s.height-occupied)

	s.idGlyph = resizeInt32s(s.idGlyph, int(s.addBase))
	for i := range s.idGlyph {
		s.idGlyph[i] = -1
	}
	s.glyphID = resizeInt32s(s.glyphID, s.n)
	for i := range s.glyphID {
		s.glyphID[i] = -1
	}
	offset := 0
	for y := range lines {
		for i, g := range s.target.Glyphs {
			if g.Y != y {
				continue
			}
			id := offset + (g.X - pad)
			if id >= 0 && id < len(s.idGlyph) {
				s.idGlyph[id] = int32(i)
				s.glyphID[i] = int32(id)
			}
		}
		offset += origWidth[y]
	}

	s.glyphOrder = resizeInt32s(s.glyphOrder, s.n)
	for i := range s.n {
		s.glyphOrder[i] = int32(i)
	}
	for i := 1; i < len(s.glyphOrder); i++ {
		v := s.glyphOrder[i]
		j := i - 1
		for j >= 0 && (s.row[s.glyphOrder[j]] < s.row[v] ||
			(s.row[s.glyphOrder[j]] == s.row[v] && s.col[s.glyphOrder[j]] > s.col[v])) {
			s.glyphOrder[j+1] = s.glyphOrder[j]
			j--
		}
		s.glyphOrder[j+1] = v
	}

	s.active.init()
	s.dead.init()
	s.snapshot = s.snapshot[:0]
	s.addKind = s.addKind[:0]
	s.addIndex = s.addIndex[:0]
	s.rainID = s.rainID[:0]
	s.sparkID = s.sparkID[:0]
	s.strikeID = s.strikeID[:0]
	s.pendingGlow = s.pendingGlow[:0]
}

// logAdd records the kind of a newly created added character.
func (s *thunderstorm) logAdd(kind uint8, index int) {
	s.addKind = append(s.addKind, kind)
	s.addIndex = append(s.addIndex, int32(index))
}

// Added character kinds.
const (
	tstormAddRain uint8 = iota
	tstormAddSpark
	tstormAddStrike
)
