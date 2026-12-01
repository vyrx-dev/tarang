package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BouncyBallsOption configures a [BouncyBalls] effect.
type BouncyBallsOption func(*bouncyBallsConfig)

type bouncyBallsConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	symbol   rune
	custom   bool
}

// WithBouncyBallsDuration scales the drop-and-settle animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithBouncyBallsDuration(d time.Duration) BouncyBallsOption {
	return func(c *bouncyBallsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBouncyBallsGradient sets the color ramp the balls settle into.
//
// An empty gradient renders the settled text unstyled.
func WithBouncyBallsGradient(g tarang.Gradient) BouncyBallsOption {
	return func(c *bouncyBallsConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithBouncyBallsSymbol sets the rune drawn while a ball is in flight.
//
// A zero rune is ignored, keeping terminaltexteffects' default ball symbols
// ("*", "o", "O", "0", ".") chosen per character from the seed.
func WithBouncyBallsSymbol(r rune) BouncyBallsOption {
	return func(c *bouncyBallsConfig) {
		if r != 0 {
			c.symbol = r
			c.custom = true
		}
	}
}

// TTE BouncyBallsConfig defaults.
const (
	bouncyBallsGradientSteps = 12
	bouncyBallsFinalSteps    = 10 // ball color to final color, 11 frames
	bouncyBallsFinalDur      = 6
	bouncyBallsFinalFrames   = bouncyBallsFinalSteps + 1
	bouncyBallsFinalTicks    = bouncyBallsFinalFrames * bouncyBallsFinalDur
	bouncyBallsDelay         = 4
	bouncyBallsSpeed         = 0.45
	bouncyBallsMinDrop       = 2
	bouncyBallsMaxDrop       = 6
)

var (
	bouncyBallsDefaultStops = [2]tarang.Color{
		tarang.MustHex("#f8ffae"),
		tarang.MustHex("#43c6ac"),
	}
	bouncyBallsBallColors = [3]tarang.Color{
		tarang.MustHex("#d1f4a5"),
		tarang.MustHex("#96e2a4"),
		tarang.MustHex("#5acda9"),
	}
	bouncyBallsBallSymbols = [5]rune{'*', 'o', 'O', '0', '.'}
)

// BouncyBalls drops glyphs from above the top edge as bouncing balls that
// morph back into their target glyphs on landing.
//
// The drop groups, ball colors, ball symbols, and start heights replay
// terminaltexteffects' seeded Mersenne Twister stream, so a seeded Tarang run
// matches TTE tick for tick.
func BouncyBalls(opts ...BouncyBallsOption) tarang.Effect {
	cfg := bouncyBallsConfig{
		gradient: tarang.NewGradient(bouncyBallsDefaultStops[0], bouncyBallsDefaultStops[1]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &bouncyBalls{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		symbol:         cfg.symbol,
		customSymbol:   cfg.custom && cfg.symbol != 0,
	}
}

type bouncyBalls struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	symbol         rune
	customSymbol   bool

	target    tarang.Target
	width     int
	height    int
	unstyled  bool
	spectrum  []tarang.Color
	final     []tarang.Color
	ballColor []tarang.Color
	ballSym   []rune
	startRow  []int
	col       []int
	inRow     []int
	dist      []float64
	maxSteps  []int
	active    []bool
	pathDone  []bool
	pathStep  []int

	groups     [][]int
	groupOrder []int
	groupSize  []int
	pending    []int

	// Simulation state (rewound in Reset).
	rng          ttePythonRand
	rngStart     ttePythonRand
	groupCursor  int
	ballDelay    int
	activeCount  int
	sceneTick    []int
	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' build RNG to place every ball, then
// dry-runs the timeline so an explicit duration maps its final tick.
func (b *bouncyBalls) Init(target tarang.Target, seed uint64) {
	b.target = target
	b.width, b.height = target.Width, target.Height
	b.totalTick = 0
	b.groups = b.groups[:0]
	b.groupOrder = b.groupOrder[:0]
	b.groupSize = b.groupSize[:0]
	b.groupCursor = 0

	n := len(target.Glyphs)
	if n == 0 || b.width <= 0 || b.height <= 0 {
		b.Reset()
		return
	}

	b.unstyled = b.customGradient && len(b.gradient.Stops) == 0

	var stops []tarang.Color
	if b.customGradient {
		stops = b.gradient.Stops
	} else {
		stops = bouncyBallsDefaultStops[:]
	}
	b.spectrum = tteBuildSpectrum(b.spectrum[:0], stops, []int{bouncyBallsGradientSteps})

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
	minRow, maxRow := b.height-maxY, b.height-minY

	if cap(b.final) < n {
		b.final = make([]tarang.Color, n)
		b.ballColor = make([]tarang.Color, n)
		b.ballSym = make([]rune, n)
		b.startRow = make([]int, n)
		b.col = make([]int, n)
		b.inRow = make([]int, n)
		b.dist = make([]float64, n)
		b.maxSteps = make([]int, n)
		b.active = make([]bool, n)
		b.pathDone = make([]bool, n)
		b.pathStep = make([]int, n)
		b.sceneTick = make([]int, n)
	} else {
		b.final = b.final[:n]
		b.ballColor = b.ballColor[:n]
		b.ballSym = b.ballSym[:n]
		b.startRow = b.startRow[:n]
		b.col = b.col[:n]
		b.inRow = b.inRow[:n]
		b.dist = b.dist[:n]
		b.maxSteps = b.maxSteps[:n]
		b.active = b.active[:n]
		b.pathDone = b.pathDone[:n]
		b.pathStep = b.pathStep[:n]
		b.sceneTick = b.sceneTick[:n]
	}

	rng := newTTEPythonRand(seed)
	for i, g := range target.Glyphs {
		b.ballColor[i] = bouncyBallsBallColors[rng.below(len(bouncyBallsBallColors))]
		sym := bouncyBallsBallSymbols[rng.below(len(bouncyBallsBallSymbols))]
		if b.customSymbol {
			sym = b.symbol
		}
		b.ballSym[i] = sym
		start := int(float64(b.height) * (1.0 + float64(0.5*rng.float64())))
		b.startRow[i] = start
		b.col[i] = g.X + 1
		b.inRow[i] = b.height - g.Y
		if b.unstyled {
			b.final[i] = tarang.Color{}
		} else {
			b.final[i] = tteDiagonalColor(b.spectrum, b.col[i], b.inRow[i], minCol, maxCol, minRow, maxRow)
		}
		dist := tteHypot(0, float64((b.inRow[i]-start)*2))
		b.dist[i] = dist
		b.maxSteps[i] = int(math.RoundToEven(dist / bouncyBallsSpeed))
	}
	b.rngStart = rng

	b.buildGroups()
	b.Reset()
	for {
		b.advanceTick()
		if b.complete() {
			break
		}
	}
	b.totalTick = b.tick
	b.Reset()
}

// buildGroups groups glyph indices by input row, bottom row first.
func (b *bouncyBalls) buildGroups() {
	byRow := make(map[int][]int)
	rows := make([]int, 0, 16)
	for i := range b.target.Glyphs {
		row := b.inRow[i]
		if _, ok := byRow[row]; !ok {
			rows = append(rows, row)
		}
		byRow[row] = append(byRow[row], i)
	}
	// Ascending row order, matching terminaltexteffects' min-key pop.
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j] < rows[j-1]; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
	for _, row := range rows {
		b.groups = append(b.groups, byRow[row])
	}
}

// complete reports whether the TTE iterator would stop.
func (b *bouncyBalls) complete() bool {
	return b.activeCount == 0 && len(b.pending) == 0 && b.groupCursor >= len(b.groups)
}

// Reset rewinds the animation, keeping the built target and timing.
func (b *bouncyBalls) Reset() {
	b.rng = b.rngStart
	b.groupCursor = 0
	b.ballDelay = 0
	b.activeCount = 0
	b.tick = 0
	b.elapsed = 0
	b.drawnInitial = false
	b.done = len(b.target.Glyphs) == 0
	b.pending = b.pending[:0]
	for i := range b.active {
		b.active[i] = false
		b.pathDone[i] = false
		b.pathStep[i] = 0
		b.sceneTick[i] = 0
	}
}

// advanceTick runs one terminaltexteffects frame: release a drop batch, then
// tick every active character (motion first, then its final scene).
func (b *bouncyBalls) advanceTick() {
	b.tick++
	if b.totalTick > 0 && b.tick >= b.totalTick {
		b.done = true
	}

	if len(b.pending) == 0 && b.groupCursor < len(b.groups) {
		b.pending = append(b.pending[:0], b.groups[b.groupCursor]...)
		b.groupCursor++
	}
	if len(b.pending) > 0 {
		if b.ballDelay == 0 {
			count := bouncyBallsMinDrop + b.rng.below(bouncyBallsMaxDrop-bouncyBallsMinDrop+1)
			for range count {
				if len(b.pending) == 0 {
					break
				}
				idx := b.rng.below(len(b.pending))
				gi := b.pending[idx]
				copy(b.pending[idx:], b.pending[idx+1:])
				b.pending = b.pending[:len(b.pending)-1]
				b.active[gi] = true
				b.pathDone[gi] = false
				b.pathStep[gi] = 0
				b.sceneTick[gi] = 0
				b.activeCount++
			}
			b.ballDelay = bouncyBallsDelay
		} else {
			b.ballDelay--
		}
	}

	for i := range b.active {
		if !b.active[i] {
			continue
		}
		if !b.pathDone[i] {
			if b.maxSteps[i] == 0 {
				b.pathDone[i] = true
			} else {
				b.pathStep[i]++
				if b.pathStep[i] >= b.maxSteps[i] {
					b.pathDone[i] = true
				}
			}
		}
		if b.pathDone[i] && b.sceneTick[i] < bouncyBallsFinalTicks {
			b.sceneTick[i]++
		}
		if b.pathDone[i] && b.sceneTick[i] >= bouncyBallsFinalTicks {
			b.active[i] = false
			b.activeCount--
		}
	}
}

// Step advances the animation by dt and draws the current frame.
func (b *bouncyBalls) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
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
	targetTick := b.targetTick()

	if !b.drawnInitial {
		if b.duration > 0 && b.totalTick <= 1 {
			if b.elapsed < b.duration {
				b.drawnInitial = true
				b.render(dst)
				return true, false
			}
			b.advanceTick()
			b.drawnInitial = true
			b.done = true
			b.render(dst)
			return true, true
		}
		b.advanceTick()
		b.drawnInitial = true
		for b.tick < targetTick && !b.done {
			b.advanceTick()
		}
		b.render(dst)
		return true, b.finished()
	}

	if b.duration > 0 && b.totalTick <= 1 {
		if b.elapsed < b.duration {
			return false, false
		}
		b.done = true
		b.render(dst)
		return true, true
	}
	if targetTick <= b.tick {
		return false, false
	}
	for b.tick < targetTick && !b.done {
		b.advanceTick()
	}
	b.render(dst)
	return true, b.finished()
}

// finished reports whether an explicitly timed run has completed.
func (b *bouncyBalls) finished() bool {
	return b.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (b *bouncyBalls) targetTick() int {
	if b.duration > 0 {
		return tteScaleTargetTick(b.elapsed, b.duration, b.totalTick) + 1
	}
	return tteScaleTargetTick(b.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints every dropped ball at its current TTE coordinate.
func (b *bouncyBalls) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range b.target.Glyphs {
		if !b.active[i] && !b.pathDone[i] && b.sceneTick[i] == 0 {
			continue
		}
		if b.active[i] || b.sceneTick[i] > 0 {
			g := b.target.Glyphs[i]
			y := b.height - b.inRow[i]
			if !b.pathDone[i] {
				t := 1.0
				if b.maxSteps[i] > 0 {
					factor := bouncyBallsOutBounce(float64(b.pathStep[i]) / float64(b.maxSteps[i]))
					travel := float64(factor * b.dist[i])
					t = travel / b.dist[i]
				}
				row := int(math.RoundToEven(float64(b.startRow[i]) + float64(float64(b.inRow[i]-b.startRow[i])*t)))
				dst.SetRune(b.col[i]-1, b.height-row, b.ballSym[i], tarang.Style{FG: b.ballColor[i]})
				continue
			}
			style := tarang.Style{}
			if !b.unstyled {
				frame := min(max((b.sceneTick[i]-1)/bouncyBallsFinalDur, 0), bouncyBallsFinalFrames-1)
				style.FG = tteLerpColor(b.ballColor[i], b.final[i], float64(frame)/float64(bouncyBallsFinalSteps))
			}
			dst.SetGlyph(g.X, y, g, style)
		}
	}
}

// tteDiagonalColor returns the final gradient color for a TTE cell using the
// diagonal (row-scaled) coordinate mapping.
func tteDiagonalColor(spectrum []tarang.Color, col, row, minCol, maxCol, minRow, maxRow int) tarang.Color {
	diag := (maxRow-minRow)*2 + (maxCol - minCol)
	frac := 0.0
	if diag != 0 {
		frac = float64((row-minRow)*2+(col-minCol)) / float64(diag)
	}
	return tteSpectrumAt(spectrum, frac)
}

// tteHypot returns sqrt(x*x+y*y) with the per-operation rounding CPython's
// math.hypot produces for the small coordinate ranges these effects use.
func tteHypot(x, y float64) float64 {
	return math.Sqrt(float64(x*x) + float64(y*y))
}

// tteLerpColor interpolates two set colors with ties-to-even channel rounding.
func tteLerpColor(a, b tarang.Color, f float64) tarang.Color {
	return tarang.RGB(
		tteLerpChannel(a.R, b.R, f),
		tteLerpChannel(a.G, b.G, f),
		tteLerpChannel(a.B, b.B, f),
	)
}

// bouncyBallsOutBounce mirrors terminaltexteffects' out_bounce easing.
func bouncyBallsOutBounce(t float64) float64 {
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
