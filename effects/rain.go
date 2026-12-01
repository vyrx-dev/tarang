package effects

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// RainOption configures a [Rain] effect.
type RainOption func(*rainConfig)

type rainConfig struct {
	duration        time.Duration
	easeFn          ease.Func
	dropColor       tarang.Color
	customDropColor bool
	gradient        tarang.Gradient
	customGradient  bool
}

// WithRainDuration scales the raindrop fall and fade animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithRainDuration(d time.Duration) RainOption {
	return func(c *rainConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithRainEase sets the easing curve applied to each raindrop's fall.
//
// A nil function is ignored, keeping the default quartic ease-in curve.
func WithRainEase(fn ease.Func) RainOption {
	return func(c *rainConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithRainDropColor sets the color of raindrops while they are falling.
func WithRainDropColor(c tarang.Color) RainOption {
	return func(cfg *rainConfig) {
		cfg.dropColor = c
		cfg.customDropColor = true
	}
}

// WithRainGradient sets the diagonal color ramp glyphs settle into.
//
// An empty gradient keeps falling glyphs in the drop color and settles them
// unstyled.
func WithRainGradient(g tarang.Gradient) RainOption {
	return func(c *rainConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE RainConfig defaults.
const (
	rainSpeedMin       = 0.33
	rainSpeedMax       = 0.57
	rainRowScale       = 2.0
	rainFinalGradSteps = 12
	rainFadeSteps      = 7
	rainFadeFrames     = rainFadeSteps + 1
	rainFadeFrameDur   = 3
)

var (
	rainDefaultColors = [8]tarang.Color{
		tarang.MustHex("#00315C"),
		tarang.MustHex("#004C8F"),
		tarang.MustHex("#0075DB"),
		tarang.MustHex("#3F91D9"),
		tarang.MustHex("#78B9F2"),
		tarang.MustHex("#9AC8F5"),
		tarang.MustHex("#B8D8F8"),
		tarang.MustHex("#E3EFFC"),
	}
	rainDefaultSymbols = [5]rune{'o', '.', ',', '*', '|'}
	rainDefaultFinal   = [3]tarang.Color{
		tarang.MustHex("#488bff"),
		tarang.MustHex("#b2e7de"),
		tarang.MustHex("#57eaf7"),
	}
)

func rainInQuart(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	t2 := t * t
	return t2 * t2
}

type rainGlyphState uint8

const (
	rainStateFalling rainGlyphState = iota
	rainStateFading
	rainStateSettled
)

type rainGlyph struct {
	x, y       int
	rainSym    rune
	dropColor  tarang.Color
	finalColor tarang.Color
	fadeColors [rainFadeFrames]tarang.Color
	pathMax    int

	// Mutable simulation state (rewound in Reset).
	visible    bool
	cellY      int
	pathStep   int
	pathActive bool
	state      rainGlyphState
	fadeFrame  int
	fadeTicks  int
	drawState  rainGlyphState
	drawFrame  int
}

type rainRowItem struct {
	y   int
	idx int
}

// Rain drops stylized raindrops from the top edge row by row from bottom to
// top, fading each landed glyph into the diagonal final gradient.
func Rain(opts ...RainOption) tarang.Effect {
	cfg := rainConfig{
		easeFn: rainInQuart,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &rain{
		duration:        cfg.duration,
		easeFn:          cfg.easeFn,
		dropColor:       cfg.dropColor,
		customDropColor: cfg.customDropColor,
		gradient:        cfg.gradient,
		customGradient:  cfg.customGradient,
	}
}

type rain struct {
	duration        time.Duration
	easeFn          ease.Func
	dropColor       tarang.Color
	customDropColor bool
	gradient        tarang.Gradient
	customGradient  bool

	target     tarang.Target
	seed       uint64
	unstyled   bool
	totalTicks int // computed only when duration > 0

	glyphs          []rainGlyph
	rowOrder        []int
	rowEnds         []int
	active          []int
	spectrumScratch []tarang.Color
	rowScratch      []rainRowItem

	rngPCG *rand.PCG
	rng    *rand.Rand

	// Mutable simulation state (rewound in Reset).
	curRow       int
	rowPos       int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init builds the diagonal final gradient, per-glyph raindrop parameters, and
// bottom-to-top shuffled row drop order.
func (r *rain) Init(target tarang.Target, seed uint64) {
	r.target = target
	r.seed = seed
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		r.glyphs = r.glyphs[:0]
		r.rowOrder = r.rowOrder[:0]
		r.rowEnds = r.rowEnds[:0]
		r.active = r.active[:0]
		r.totalTicks = 0
		r.Reset()
		return
	}

	r.unstyled = r.customGradient && len(r.gradient.Stops) == 0

	// Build diagonal final gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if r.customGradient {
		finalStops = r.gradient.Stops
	} else {
		finalStops = rainDefaultFinal[:]
	}
	finalSteps := [1]int{rainFinalGradSteps}
	r.spectrumScratch = tteBuildSpectrum(r.spectrumScratch, finalStops, finalSteps[:])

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
	diagSpan := (maxY-minY)*int(rainRowScale) + (maxX - minX)

	if cap(r.glyphs) < n {
		r.glyphs = make([]rainGlyph, n)
	} else {
		r.glyphs = r.glyphs[:n]
	}

	initRNG := newRNG(seed)
	var fadeTmp [rainFadeFrames]tarang.Color
	fadeSteps := [1]int{rainFadeSteps}

	for i, g := range target.Glyphs {
		rg := &r.glyphs[i]
		dropCol := rainDefaultColors[initRNG.IntN(len(rainDefaultColors))]
		if r.customDropColor {
			dropCol = r.dropColor
		}
		rainSym := rainDefaultSymbols[initRNG.IntN(len(rainDefaultSymbols))]
		speed := rainSpeedMin + initRNG.Float64()*(rainSpeedMax-rainSpeedMin)
		dist := float64(g.Y) * rainRowScale

		*rg = rainGlyph{
			x:         g.X,
			y:         g.Y,
			rainSym:   rainSym,
			dropColor: dropCol,
			pathMax:   int(math.RoundToEven(dist / speed)),
		}

		if !r.unstyled {
			frac := 0.0
			if diagSpan > 0 {
				// TTE DIAGONAL: bottom-left (maxY, minX) = 0.0 -> top-right (minY, maxX) = 1.0.
				frac = float64((maxY-g.Y)*int(rainRowScale)+(g.X-minX)) / float64(diagSpan)
			}
			fc := tteSpectrumAt(r.spectrumScratch, frac)
			rg.finalColor = fc
			if dropCol.Set {
				pair := [2]tarang.Color{dropCol, fc}
				ramp := tteBuildSpectrum(fadeTmp[:0], pair[:], fadeSteps[:])
				copy(rg.fadeColors[:], ramp)
			} else {
				for k := range rg.fadeColors {
					rg.fadeColors[k] = fc
				}
			}
		}
	}

	// Group glyphs by row from bottom (maxY) to top (minY) and shuffle each row.
	r.rowScratch = r.rowScratch[:0]
	for i, g := range target.Glyphs {
		r.rowScratch = append(r.rowScratch, rainRowItem{y: g.Y, idx: i})
	}
	slices.SortStableFunc(r.rowScratch, func(a, b rainRowItem) int {
		if a.y != b.y {
			if a.y > b.y {
				return -1
			}
			return 1
		}
		return a.idx - b.idx
	})

	r.rowOrder = resizeInts(r.rowOrder, n)
	r.rowEnds = r.rowEnds[:0]
	rowStart := 0
	for i, item := range r.rowScratch {
		r.rowOrder[i] = item.idx
		if i+1 == n || r.rowScratch[i+1].y != item.y {
			rowEnd := i + 1
			for k := rowEnd - 1; k > rowStart; k-- {
				j := rowStart + initRNG.IntN(k-rowStart+1)
				r.rowOrder[k], r.rowOrder[j] = r.rowOrder[j], r.rowOrder[k]
			}
			r.rowEnds = append(r.rowEnds, rowEnd)
			rowStart = rowEnd
		}
	}

	if cap(r.active) < n {
		r.active = make([]int, 0, n)
	} else {
		r.active = r.active[:0]
	}

	if r.rng == nil {
		r.rngPCG = rand.NewPCG(0, 0)
		r.rng = rand.New(r.rngPCG)
	}

	r.totalTicks = 0
	if r.duration > 0 {
		r.Reset()
		const maxDryTicks = 20000
		for !r.done && r.tick < maxDryTicks {
			r.advanceTick()
		}
		r.totalTicks = r.tick
	}
	r.Reset()
}

// Reset rewinds the rain simulation to frame 0 without reallocating.
func (r *rain) Reset() {
	if r.rngPCG != nil {
		r.rngPCG.Seed(r.seed^0x3c6ef372fe94f82b, r.seed^0xa54ff53a5f1d36f1)
	}
	r.curRow = 0
	r.rowPos = 0
	r.tick = 0
	r.elapsed = 0
	r.drawnInitial = false
	r.done = len(r.glyphs) == 0
	r.active = r.active[:0]

	for i := range r.glyphs {
		g := &r.glyphs[i]
		g.visible = false
		g.cellY = 0
		g.pathStep = 0
		g.pathActive = true
		g.state = rainStateFalling
		g.fadeFrame = 0
		g.fadeTicks = 0
		g.drawState = rainStateFalling
		g.drawFrame = 0
	}
}

// Step advances the rain simulation by dt and draws the current frame.
func (r *rain) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(r.glyphs) == 0 {
		if r.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		r.drawnInitial = true
		r.done = true
		return true, true
	}

	if r.done && r.drawnInitial {
		return false, true
	}

	if dt > 0 {
		r.elapsed += dt
	}

	targetTick := tteScaleTargetTick(r.elapsed, r.duration, r.totalTicks)

	if !r.drawnInitial {
		r.advanceTick()
		r.drawnInitial = true
		for r.tick <= targetTick && !r.done {
			r.advanceTick()
		}
		r.render(dst)
		return true, r.done
	}

	if targetTick < r.tick {
		return false, false
	}

	for r.tick <= targetTick && !r.done {
		r.advanceTick()
	}
	r.render(dst)
	return true, r.done
}

func (r *rain) advanceTick() {
	r.tick++

	// Release 1..2 raindrops from the current lowest unexhausted row.
	if r.curRow < len(r.rowEnds) {
		rowEnd := r.rowEnds[r.curRow]
		pick := 1 + r.rng.IntN(2)
		for range pick {
			if r.rowPos >= rowEnd {
				break
			}
			idx := r.rowOrder[r.rowPos]
			r.rowPos++
			g := &r.glyphs[idx]
			g.visible = true
			r.active = append(r.active, idx)
		}
		if r.rowPos >= rowEnd {
			r.curRow++
		}
	}

	// Step motion then animation for each active glyph (matching TTE tick order).
	kept := 0
	for _, idx := range r.active {
		g := &r.glyphs[idx]
		if g.pathActive {
			if g.pathMax <= 0 || g.pathStep >= g.pathMax {
				g.cellY = g.y
				g.pathActive = false
				g.state = rainStateFading
				g.fadeFrame = 0
				g.fadeTicks = 0
				g.drawState = rainStateFading
				g.drawFrame = 0
			} else {
				g.pathStep++
				ratio := float64(g.pathStep) / float64(g.pathMax)
				factor := r.easeFn(ratio)
				g.cellY = int(math.RoundToEven(factor * float64(g.y)))
				if g.pathStep >= g.pathMax {
					g.cellY = g.y
					g.pathActive = false
					g.state = rainStateFading
					g.fadeFrame = 0
					g.fadeTicks = 0
					g.drawState = rainStateFading
					g.drawFrame = 0
				}
			}
		}

		if g.state == rainStateFading {
			g.drawState = rainStateFading
			g.drawFrame = g.fadeFrame
			g.fadeTicks++
			if g.fadeTicks >= rainFadeFrameDur {
				g.fadeTicks = 0
				g.fadeFrame++
				if g.fadeFrame >= rainFadeFrames {
					g.state = rainStateSettled
					g.drawState = rainStateSettled
					g.fadeFrame = 0
					continue
				}
			}
		}

		r.active[kept] = idx
		kept++
	}
	r.active = r.active[:kept]

	if r.curRow >= len(r.rowEnds) && len(r.active) == 0 {
		r.done = true
	}
}

func (r *rain) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range r.glyphs {
		rg := &r.glyphs[i]
		if !rg.visible {
			continue
		}
		switch rg.drawState {
		case rainStateFalling:
			dst.SetRune(rg.x, rg.cellY, rg.rainSym, tarang.Style{FG: rg.dropColor})
		case rainStateFading:
			var st tarang.Style
			if !r.unstyled {
				st.FG = rg.fadeColors[rg.drawFrame]
			}
			dst.SetGlyph(rg.x, rg.y, r.target.Glyphs[i], st)
		default:
			var st tarang.Style
			if !r.unstyled {
				st.FG = rg.finalColor
			}
			dst.SetGlyph(rg.x, rg.y, r.target.Glyphs[i], st)
		}
	}
}
