package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// CrumbleOption configures a [Crumble] effect.
type CrumbleOption func(*crumbleConfig)

type crumbleConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	custom   bool
}

// WithCrumbleDuration scales the crumble-vacuum-reform animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithCrumbleDuration(d time.Duration) CrumbleOption {
	return func(c *crumbleConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithCrumbleGradient sets the color ramp the text reforms into.
//
// An empty gradient renders the text, dust, and final frame unstyled.
func WithCrumbleGradient(g tarang.Gradient) CrumbleOption {
	return func(c *crumbleConfig) {
		c.gradient = g
		c.custom = true
	}
}

// TTE CrumbleConfig defaults.
const (
	crumbleGradientSteps = 12
	crumbleWeakenSteps   = 9
	crumbleWeakenFrames  = crumbleWeakenSteps + 1 // 10 frames
	crumbleWeakenDur     = 4
	crumbleWeakenTicks   = crumbleWeakenFrames * crumbleWeakenDur // 40
	crumbleFlashSteps    = 6
	crumbleFlashFrames   = crumbleFlashSteps + 1 // 7 frames
	crumbleFlashDur      = 4
	crumbleFlashTicks    = crumbleFlashFrames * crumbleFlashDur // 28
	crumbleStrengthSteps = 9
	crumbleStrengthFrame = crumbleStrengthSteps + 1 // 10 frames
	crumbleStrengthDur   = 4
	crumbleStrengthTicks = crumbleStrengthFrame * crumbleStrengthDur // 40
	crumbleFallSpeed     = 0.65
	crumbleLiftSpeed     = 1.0
	crumbleResetSpeed    = 1.0
	crumbleRowScale      = 2
	crumbleFallDelay     = 12
	crumbleFallMinDelay  = 9
	crumbleFallMaxDelay  = 12
	crumbleDustFrames    = 5
)

var (
	crumbleDefaultStops = [2]tarang.Color{
		tarang.MustHex("#5CE1FF"),
		tarang.MustHex("#FF8C00"),
	}
	crumbleWhite = tarang.MustHex("#ffffff")
	crumbleDust  = [3]rune{'*', '.', ','}
)

// Animation phases, mirroring terminaltexteffects' per-character state.
const (
	crumblePending = iota
	crumbleWeaken
	crumbleFall
	crumbleBottom
	crumbleVacuum
	crumbleTop
	crumbleReset
	crumbleFlash
	crumbleStrengthen
	crumbleDone
)

// Crumble dissolves text into dust, vacuums the dust upward, and streams it
// back into the original glyph positions.
//
// Falling groups, dust symbols, and both shuffle orders replay
// terminaltexteffects' seeded Mersenne Twister stream so a seeded Tarang run
// matches TTE tick for tick.
func Crumble(opts ...CrumbleOption) tarang.Effect {
	cfg := crumbleConfig{
		gradient: tarang.NewGradient(crumbleDefaultStops[0], crumbleDefaultStops[1]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &crumble{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
	}
}

type crumble struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool

	target   tarang.Target
	width    int
	height   int
	unstyled bool
	spectrum []tarang.Color
	final    []tarang.Color
	weak     []tarang.Color
	dustFG   []tarang.Color
	col      []int
	inRow    []int

	dustSym   [][crumbleDustFrames]rune
	weaken    []crumbleGradient
	flash     []crumbleGradient
	strength  []crumbleGradient
	fallDist  []float64
	fallMax   []int
	topStartX []float64
	topCtrlX  []float64
	topEndX   []float64
	topTotal  []float64
	topMax    []int
	resetDist []float64
	resetMax  []int

	phase      []int
	active     []bool
	layer1     []bool
	posX       []int
	posY       []int
	weakenTick []int
	fallStep   []int
	riseStep   []int
	resetStep  []int
	flashTick  []int
	strongTick []int
	lastTravel []float64
	dustFrame  []int
	pendOrder  []int
	unvacOrder []int
	pendHead   int
	unvacHead  int

	// Simulation state (rewound in Reset).
	rng          ttePythonRand
	rngStart     ttePythonRand
	stage        int
	fallDelay    int
	fallMin      int
	fallDelayMax int
	fallGroupMax int
	resetStarted bool
	activeCount  int
	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Stage identifiers for the global timeline.
const (
	crumbleStageFalling = iota
	crumbleStageVacuum
	crumbleStageReset
	crumbleStageComplete
)

type crumbleGradient struct {
	from tarang.Color
	to   tarang.Color
}

// at returns the discrete gradient color at frame index i of total frames.
func (g crumbleGradient) at(i, steps int) tarang.Color {
	i = min(max(i, 0), steps)
	return tteLerpColor(g.from, g.to, float64(i)/float64(steps))
}

// Init replays terminaltexteffects' build RNG to assign dust and shuffle
// orders, then dry-runs the timeline so an explicit duration maps its last tick.
func (c *crumble) Init(target tarang.Target, seed uint64) {
	c.target = target
	c.width, c.height = target.Width, target.Height
	c.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || c.width <= 0 || c.height <= 0 {
		c.Reset()
		return
	}

	c.unstyled = len(c.gradient.Stops) == 0
	var stops []tarang.Color
	if c.customGradient {
		stops = c.gradient.Stops
	} else {
		stops = crumbleDefaultStops[:]
	}
	c.spectrum = tteBuildSpectrum(c.spectrum[:0], stops, []int{crumbleGradientSteps})

	minX := target.Glyphs[0].X
	maxX := target.Glyphs[0].X + int(target.Glyphs[0].Width) - 1
	minY := target.Glyphs[0].Y
	maxY := target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if right := g.X + int(g.Width) - 1; right > maxX {
			maxX = right
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	minCol, maxCol := minX+1, maxX+1
	minRow, maxRow := c.height-maxY, c.height-minY

	c.col = resizeInts(c.col, n)
	c.inRow = resizeInts(c.inRow, n)
	c.final = resizeColors(c.final, n)
	c.weak = resizeColors(c.weak, n)
	c.dustFG = resizeColors(c.dustFG, n)
	c.posX = resizeInts(c.posX, n)
	c.posY = resizeInts(c.posY, n)
	c.fallDist = resizeFloats(c.fallDist, n)
	c.fallMax = resizeInts(c.fallMax, n)
	c.topStartX = resizeFloats(c.topStartX, n)
	c.topCtrlX = resizeFloats(c.topCtrlX, n)
	c.topEndX = resizeFloats(c.topEndX, n)
	c.topTotal = resizeFloats(c.topTotal, n)
	c.topMax = resizeInts(c.topMax, n)
	c.resetDist = resizeFloats(c.resetDist, n)
	c.resetMax = resizeInts(c.resetMax, n)
	c.phase = resizeInts(c.phase, n)
	c.active = resizeBools(c.active, n)
	c.layer1 = resizeBools(c.layer1, n)
	c.weakenTick = resizeInts(c.weakenTick, n)
	c.fallStep = resizeInts(c.fallStep, n)
	c.riseStep = resizeInts(c.riseStep, n)
	c.resetStep = resizeInts(c.resetStep, n)
	c.flashTick = resizeInts(c.flashTick, n)
	c.strongTick = resizeInts(c.strongTick, n)
	c.lastTravel = resizeFloats(c.lastTravel, n)
	c.dustFrame = resizeInts(c.dustFrame, n)
	if cap(c.dustSym) < n {
		c.dustSym = make([][crumbleDustFrames]rune, n)
		c.weaken = make([]crumbleGradient, n)
		c.flash = make([]crumbleGradient, n)
		c.strength = make([]crumbleGradient, n)
	} else {
		c.dustSym = c.dustSym[:n]
		c.weaken = c.weaken[:n]
		c.flash = c.flash[:n]
		c.strength = c.strength[:n]
	}
	c.pendOrder = resizeInts(c.pendOrder, n)
	c.unvacOrder = resizeInts(c.unvacOrder, n)

	ctrlCol := 1 + (c.width-1)/2
	ctrlRow := 1 + (c.height-1)/2

	rng := newTTEPythonRand(seed)
	for i, g := range target.Glyphs {
		c.col[i] = g.X + 1
		c.inRow[i] = c.height - g.Y
		if c.unstyled {
			c.final[i] = tarang.Color{}
		} else {
			c.final[i] = tteDiagonalColor(c.spectrum, c.col[i], c.inRow[i], minCol, maxCol, minRow, maxRow)
		}
		if c.unstyled {
			c.weak[i] = tarang.Color{}
			c.dustFG[i] = tarang.Color{}
		} else {
			c.weak[i] = tteAdjustBrightness(c.final[i], 0.65)
			c.dustFG[i] = tteAdjustBrightness(c.final[i], 0.55)
		}
		c.weaken[i] = crumbleGradient{from: c.weak[i], to: c.dustFG[i]}
		c.flash[i] = crumbleGradient{from: c.final[i], to: crumbleWhite}
		c.strength[i] = crumbleGradient{from: crumbleWhite, to: c.final[i]}
		for k := range crumbleDustFrames {
			c.dustSym[i][k] = crumbleDust[rng.below(len(crumbleDust))]
		}

		c.fallDist[i] = tteHypot(0, float64((c.inRow[i]-1)*crumbleRowScale))
		c.fallMax[i] = int(math.RoundToEven(c.fallDist[i] / crumbleFallSpeed))
		c.topStartX[i] = float64(c.col[i])
		c.topCtrlX[i] = float64(ctrlCol)
		c.topEndX[i] = float64(c.col[i])
		c.topTotal[i] = crumbleBezierLength(
			float64(c.col[i]), 1*crumbleRowScale,
			float64(ctrlCol), float64(ctrlRow*crumbleRowScale),
			float64(c.col[i]), float64(c.height*crumbleRowScale),
		)
		c.topMax[i] = int(math.RoundToEven(c.topTotal[i] / crumbleLiftSpeed))
		c.resetDist[i] = tteHypot(0, float64((c.height-c.inRow[i])*crumbleRowScale))
		c.resetMax[i] = int(math.RoundToEven(c.resetDist[i] / crumbleResetSpeed))

		c.pendOrder[i] = i
		c.unvacOrder[i] = i
	}
	// terminaltexteffects shuffles the fall order, then the vacuum order.
	rng.shuffle(c.pendOrder[:n])
	rng.shuffle(c.unvacOrder[:n])
	c.rngStart = rng

	c.Reset()
	for {
		c.advanceTick()
		if c.complete() {
			break
		}
	}
	c.totalTick = c.tick
	c.Reset()
}

// complete reports whether the TTE iterator would stop.
func (c *crumble) complete() bool {
	return c.stage == crumbleStageComplete && c.activeCount == 0
}

// Reset rewinds the animation, keeping the built target and timing.
func (c *crumble) Reset() {
	c.rng = c.rngStart
	c.stage = crumbleStageFalling
	c.fallDelay = crumbleFallDelay
	c.fallMin = crumbleFallMinDelay
	c.fallDelayMax = crumbleFallMaxDelay
	c.fallGroupMax = 1
	c.resetStarted = false
	c.pendHead = 0
	c.unvacHead = 0
	c.activeCount = 0
	c.tick = 0
	c.elapsed = 0
	c.drawnInitial = false
	c.done = len(c.target.Glyphs) == 0
	for i := range c.phase {
		c.phase[i] = crumblePending
		c.active[i] = false
		c.layer1[i] = false
		c.posX[i] = c.col[i]
		c.posY[i] = c.inRow[i]
		c.weakenTick[i] = 0
		c.fallStep[i] = 0
		c.riseStep[i] = 0
		c.resetStep[i] = 0
		c.flashTick[i] = 0
		c.strongTick[i] = 0
		c.lastTravel[i] = 0
		c.dustFrame[i] = 0
	}
}

// advanceTick runs one terminaltexteffects frame.
func (c *crumble) advanceTick() {
	c.tick++
	if c.totalTick > 0 && c.tick >= c.totalTick {
		c.done = true
	}

	switch c.stage {
	case crumbleStageFalling:
		if c.pendHead < len(c.pendOrder) {
			if c.fallDelay == 0 {
				size := 1 + c.rng.below(c.fallGroupMax)
				for range size {
					if c.pendHead >= len(c.pendOrder) {
						break
					}
					gi := c.pendOrder[c.pendHead]
					c.pendHead++
					c.startWeaken(gi)
				}
				c.fallDelay = c.fallMin + c.rng.below(c.fallDelayMax-c.fallMin+1)
				if 1+c.rng.below(10) > 4 {
					c.fallGroupMax++
					c.fallMin = max(0, c.fallMin-1)
					c.fallDelayMax = max(0, c.fallDelayMax-1)
				}
			} else {
				c.fallDelay--
			}
		}
		if c.pendHead >= len(c.pendOrder) && c.activeCount == 0 {
			c.stage = crumbleStageVacuum
		}
	case crumbleStageVacuum:
		if c.unvacHead < len(c.unvacOrder) {
			count := 3 + c.rng.below(8)
			for range count {
				if c.unvacHead >= len(c.unvacOrder) {
					break
				}
				gi := c.unvacOrder[c.unvacHead]
				c.unvacHead++
				c.startVacuum(gi)
			}
		}
		if c.activeCount == 0 {
			c.stage = crumbleStageReset
		}
	case crumbleStageReset:
		if !c.resetStarted {
			for i := range c.phase {
				c.startReset(i)
			}
			c.resetStarted = true
		}
		if c.activeCount == 0 {
			c.stage = crumbleStageComplete
		}
	}

	for i := range c.phase {
		if c.active[i] {
			c.tickChar(i)
		}
	}
}

// startWeaken begins one character's dissolve.
func (c *crumble) startWeaken(gi int) {
	c.phase[gi] = crumbleWeaken
	c.weakenTick[gi] = 0
	c.active[gi] = true
	c.activeCount++
}

// startVacuum begins one character's lift toward the top.
func (c *crumble) startVacuum(gi int) {
	c.phase[gi] = crumbleVacuum
	c.riseStep[gi] = 0
	c.active[gi] = true
	c.activeCount++
}

// startReset begins one character's return to its input cell.
func (c *crumble) startReset(gi int) {
	c.phase[gi] = crumbleReset
	c.resetStep[gi] = 0
	c.active[gi] = true
	c.activeCount++
}

// tickChar advances one active character.
func (c *crumble) tickChar(i int) {
	switch c.phase[i] {
	case crumbleWeaken:
		c.weakenTick[i]++
		if c.weakenTick[i] >= crumbleWeakenTicks {
			c.phase[i] = crumbleFall
			c.fallStep[i] = 0
			c.layer1[i] = true
			c.lastTravel[i] = 0
			c.dustFrame[i] = 0
		}
	case crumbleFall:
		if c.fallStep[i] < c.fallMax[i] {
			c.fallStep[i]++
		}
		travel := 0.0
		if c.fallMax[i] > 0 {
			travel = crumbleOutBounce(float64(c.fallStep[i])/float64(c.fallMax[i])) * c.fallDist[i]
		}
		c.lastTravel[i] = travel
		t := 0.0
		if c.fallDist[i] > 0 {
			t = travel / c.fallDist[i]
		}
		c.posY[i] = int(math.RoundToEven(float64(float64(1-t)*float64(c.inRow[i])) + float64(t*1.0)))
		if c.fallStep[i] >= c.fallMax[i] {
			c.phase[i] = crumbleBottom
			c.active[i] = false
			c.activeCount--
			c.lastTravel[i] = c.fallDist[i]
			c.dustFrame[i] = crumbleDustFrames - 1
			c.posY[i] = 1
			return
		}
		c.dustFrame[i] = int(math.RoundToEven(4 * (travel / c.fallDist[i])))
	case crumbleVacuum:
		if c.riseStep[i] < c.topMax[i] {
			c.riseStep[i]++
		}
		t := 0.0
		if c.topMax[i] > 0 {
			t = crumbleOutQuint(float64(c.riseStep[i]) / float64(c.topMax[i]))
		}
		x, y := crumbleBezierPoint(
			c.topStartX[i], 1,
			c.topCtrlX[i], float64(1+(c.height-1)/2),
			c.topEndX[i], float64(c.height),
			t,
		)
		c.posX[i] = int(math.RoundToEven(x))
		c.posY[i] = int(math.RoundToEven(y))
		if c.riseStep[i] >= c.topMax[i] {
			c.phase[i] = crumbleTop
			c.active[i] = false
			c.activeCount--
			c.posX[i] = c.col[i]
			c.posY[i] = c.height
		}
	case crumbleReset:
		if c.resetStep[i] < c.resetMax[i] {
			c.resetStep[i]++
		}
		t := 0.0
		if c.resetMax[i] > 0 {
			t = float64(c.resetStep[i]) / float64(c.resetMax[i])
		}
		c.posY[i] = int(math.RoundToEven(float64(float64(1-t)*float64(c.height)) + float64(t*float64(c.inRow[i]))))
		if c.resetStep[i] >= c.resetMax[i] {
			c.phase[i] = crumbleFlash
			c.flashTick[i] = 1
			c.posY[i] = c.inRow[i]
		}
	case crumbleFlash:
		c.flashTick[i]++
		if c.flashTick[i] >= crumbleFlashTicks {
			c.phase[i] = crumbleStrengthen
			c.strongTick[i] = 0
		}
	case crumbleStrengthen:
		c.strongTick[i]++
		if c.strongTick[i] >= crumbleStrengthTicks {
			c.phase[i] = crumbleDone
			c.active[i] = false
			c.activeCount--
		}
	}
}

// Step advances the animation by dt and draws the current frame.
func (c *crumble) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(c.target.Glyphs) == 0 {
		if c.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		c.drawnInitial = true
		c.done = true
		return true, true
	}

	if c.done && c.drawnInitial {
		return false, true
	}
	if dt > 0 {
		c.elapsed += dt
	}
	targetTick := c.targetTick()

	if !c.drawnInitial {
		if c.duration > 0 && c.totalTick <= 1 {
			if c.elapsed < c.duration {
				c.drawnInitial = true
				c.render(dst)
				return true, false
			}
			c.advanceTick()
			c.drawnInitial = true
			c.done = true
			c.render(dst)
			return true, true
		}
		c.advanceTick()
		c.drawnInitial = true
		for c.tick < targetTick && !c.done {
			c.advanceTick()
		}
		c.render(dst)
		return true, c.done
	}

	if c.duration > 0 && c.totalTick <= 1 {
		if c.elapsed < c.duration {
			return false, false
		}
		c.done = true
		c.render(dst)
		return true, true
	}
	if targetTick <= c.tick {
		return false, false
	}
	for c.tick < targetTick && !c.done {
		c.advanceTick()
	}
	c.render(dst)
	return true, c.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (c *crumble) targetTick() int {
	if c.duration > 0 {
		return tteScaleTargetTick(c.elapsed, c.duration, c.totalTick) + 1
	}
	return tteScaleTargetTick(c.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints layer 0 (undissolved) characters before layer 1 ones.
func (c *crumble) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for layer := range 2 {
		layer1 := layer == 1
		for i := range c.target.Glyphs {
			if c.layer1[i] != layer1 {
				continue
			}
			c.drawGlyph(dst, i)
		}
	}
}

// drawGlyph writes one character's current symbol and color.
func (c *crumble) drawGlyph(dst *tarang.Frame, i int) {
	g := c.target.Glyphs[i]
	x, y := c.posX[i]-1, c.height-c.posY[i]
	if x < 0 || x >= c.width || y < 0 || y >= c.height {
		return
	}
	symbol := g.Rune
	style := tarang.Style{}
	useGlyph := true
	switch c.phase[i] {
	case crumblePending:
		if !c.unstyled {
			style.FG = c.weak[i]
		}
	case crumbleWeaken:
		if !c.unstyled {
			frame := min(max((c.weakenTick[i]-1)/crumbleWeakenDur, 0), crumbleWeakenFrames-1)
			style.FG = c.weaken[i].at(frame, crumbleWeakenSteps)
		}
	case crumbleFall:
		useGlyph = false
		symbol = c.dustSym[i][min(max(c.dustFrame[i], 0), crumbleDustFrames-1)]
		if !c.unstyled {
			style.FG = c.dustFG[i]
		}
	case crumbleBottom, crumbleVacuum, crumbleTop, crumbleReset:
		useGlyph = false
		symbol = c.dustSym[i][crumbleDustFrames-1]
		if !c.unstyled {
			style.FG = c.dustFG[i]
		}
	case crumbleFlash:
		if !c.unstyled {
			frame := min(max((c.flashTick[i]-1)/crumbleFlashDur, 0), crumbleFlashFrames-1)
			style.FG = c.flash[i].at(frame, crumbleFlashSteps)
		}
	case crumbleStrengthen:
		if !c.unstyled {
			frame := min(max((c.strongTick[i]-1)/crumbleStrengthDur, 0), crumbleStrengthFrame-1)
			style.FG = c.strength[i].at(frame, crumbleStrengthSteps)
		}
	case crumbleDone:
		if !c.unstyled {
			style.FG = c.final[i]
		}
	}
	if useGlyph {
		dst.SetGlyph(x, y, g, style)
		return
	}
	dst.SetRune(x, y, symbol, style)
}

// crumbleOutBounce mirrors terminaltexteffects' out_bounce easing.
func crumbleOutBounce(t float64) float64 {
	const n1 = 7.5625
	const d1 = 2.75
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		u := t - 1.5/d1
		return float64(n1*u*u) + 0.75
	case t < 2.5/d1:
		u := t - 2.25/d1
		return float64(n1*u*u) + 0.9375
	default:
		u := t - 2.625/d1
		return float64(n1*u*u) + 0.984375
	}
}

// crumbleOutQuint mirrors terminaltexteffects' out_quint easing.
func crumbleOutQuint(t float64) float64 {
	return 1 - math.Pow(1-t, 5)
}

// crumbleBezierLength approximates a terminal-scaled quadratic bezier length
// with terminaltexteffects' adaptive subdivision.
func crumbleBezierLength(x0, y0, x1, y1, x2, y2 float64) float64 {
	return crumbleApproxLength([3][2]float64{{x0, y0}, {x1, y1}, {x2, y2}}, 0)
}

func crumbleApproxLength(points [3][2]float64, depth int) float64 {
	chord := tteHypot(points[2][0]-points[0][0], points[2][1]-points[0][1])
	polygon := tteHypot(points[1][0]-points[0][0], points[1][1]-points[0][1]) +
		tteHypot(points[2][0]-points[1][0], points[2][1]-points[1][1])
	if depth >= 12 || polygon-chord <= 1e-4 {
		return (polygon + chord) / 2
	}
	mid01 := [2]float64{(points[0][0] + points[1][0]) / 2, (points[0][1] + points[1][1]) / 2}
	mid12 := [2]float64{(points[1][0] + points[2][0]) / 2, (points[1][1] + points[2][1]) / 2}
	mid := [2]float64{(mid01[0] + mid12[0]) / 2, (mid01[1] + mid12[1]) / 2}
	left := [3][2]float64{points[0], mid01, mid}
	right := [3][2]float64{mid, mid12, points[2]}
	return crumbleApproxLength(left, depth+1) + crumbleApproxLength(right, depth+1)
}

// crumbleBezierPoint evaluates a quadratic bezier at t.
func crumbleBezierPoint(x0, y0, x1, y1, x2, y2, t float64) (float64, float64) {
	u := 1 - t
	a := float64(u * u)
	b := float64(2 * u * t)
	d := float64(t * t)
	return float64(a*x0) + float64(b*x1) + float64(d*x2),
		float64(a*y0) + float64(b*y1) + float64(d*y2)
}
