package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// ErrorCorrectOption configures an [ErrorCorrect] effect.
type ErrorCorrectOption func(*errorCorrectConfig)

type errorCorrectConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	ratio          float64
	errorColor     tarang.Color
	fixedColor     tarang.Color
}

// WithErrorCorrectDuration scales the correction pass to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithErrorCorrectDuration(d time.Duration) ErrorCorrectOption {
	return func(c *errorCorrectConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithErrorCorrectGradient sets the color ramp applied to corrected glyphs.
//
// An empty gradient renders corrected glyphs unstyled.
func WithErrorCorrectGradient(g tarang.Gradient) ErrorCorrectOption {
	return func(c *errorCorrectConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithErrorCorrectSwapRatio sets the fraction of glyphs that start swapped.
//
// Values are clamped to [0.05, 1.0]; NaN keeps the 0.1 default.
func WithErrorCorrectSwapRatio(ratio float64) ErrorCorrectOption {
	return func(c *errorCorrectConfig) {
		switch {
		case math.IsNaN(ratio):
			c.ratio = 0.1
		case ratio < 0.05:
			c.ratio = 0.05
		case ratio > 1:
			c.ratio = 1
		default:
			c.ratio = ratio
		}
	}
}

// WithErrorCorrectErrorColor sets the color of swapped glyphs before repair.
func WithErrorCorrectErrorColor(c tarang.Color) ErrorCorrectOption {
	return func(cfg *errorCorrectConfig) {
		cfg.errorColor = c
	}
}

// WithErrorCorrectFixedColor sets the flash color of glyphs that just landed.
func WithErrorCorrectFixedColor(c tarang.Color) ErrorCorrectOption {
	return func(cfg *errorCorrectConfig) {
		cfg.fixedColor = c
	}
}

// TTE ErrorCorrectConfig defaults.
const (
	ecSwapDelay       = 6
	ecFrameTicks      = 3
	ecErrorFrames     = 20
	ecErrorTicks      = ecErrorFrames * ecFrameTicks // 60
	ecBlockStartCount = 8
	ecBlockEndCount   = 7
	ecBlockTicks      = ecBlockStartCount * ecFrameTicks // 24
	ecCorrectSteps    = 10
	ecCorrectFrames   = ecCorrectSteps + 1             // 11
	ecFinalFrames     = ecCorrectSteps + 1             // 11
	ecFinalTicks      = ecCorrectFrames * ecFrameTicks // 33
	ecMoveSpeed       = 0.9
	// The error scene completes on its 59th tick and the 24-tick block wipe
	// finishes at tick 83; the correction scene then runs while the path moves.
	ecCorrectStart = (ecErrorTicks - 1) + ecBlockTicks             // 83 ticks after activation
	ecSettleTicks  = 20                                            // block-end ticks before the final scene
	ecPairCount    = ecCorrectStart + ecSettleTicks + ecFinalTicks // 136
	ecGradientStep = 12
)

var (
	ecDefaultStops = [3]tarang.Color{
		tarang.MustHex("#8A008A"),
		tarang.MustHex("#00D1FF"),
		tarang.MustHex("#FFFFFF"),
	}
	ecBlockStart = [ecBlockStartCount]rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	ecBlockEnd   = [ecBlockEndCount]rune{'▇', '▆', '▅', '▄', '▃', '▂', '▁'}
	ecFixedFlash = tarang.MustHex("#45bf55")
)

type ecParticle struct {
	paired   bool
	homeX    int
	homeY    int
	startX   int
	startY   int
	dist     float64
	steps    int
	pairTick int
	colors   [ecFinalFrames]tarang.Color
}

// ErrorCorrect starts with seeded glyph pairs swapped, then slides each pair
// home through error, block-wipe, and correction scenes.
func ErrorCorrect(opts ...ErrorCorrectOption) tarang.Effect {
	cfg := errorCorrectConfig{
		gradient: tarang.NewGradient(
			ecDefaultStops[0],
			ecDefaultStops[1],
			ecDefaultStops[2],
		),
		ratio:      0.1,
		errorColor: tarang.MustHex("#e74c3c"),
		fixedColor: ecFixedFlash,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &errorCorrect{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		ratio:          cfg.ratio,
		errorColor:     cfg.errorColor,
		fixedColor:     cfg.fixedColor,
	}
}

type errorCorrect struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	ratio          float64
	errorColor     tarang.Color
	fixedColor     tarang.Color

	target    tarang.Target
	unstyled  bool
	spectrum  []tarang.Color
	correct   []tarang.Color
	particles []ecParticle
	totalTick int

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init chooses the swapped pairs from seed and precomputes every scene color.
func (e *errorCorrect) Init(target tarang.Target, seed uint64) {
	e.target = target
	e.spectrum = e.spectrum[:0]
	e.correct = e.correct[:0]
	e.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		e.Reset()
		return
	}

	e.unstyled = e.customGradient && len(e.gradient.Stops) == 0

	var stops []tarang.Color
	if e.customGradient {
		stops = e.gradient.Stops
	} else {
		stops = ecDefaultStops[:]
	}
	steps := [1]int{ecGradientStep}
	e.spectrum = tteBuildSpectrum(e.spectrum, stops, steps[:])

	correctSteps := [1]int{ecCorrectSteps}
	correctStops := [2]tarang.Color{e.errorColor, e.fixedColor}
	e.correct = tteBuildSpectrum(e.correct, correctStops[:], correctSteps[:])

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	rowSpan := maxY - minY

	e.particles = make([]ecParticle, n)
	var ramp [ecFinalFrames]tarang.Color
	finalSteps := [1]int{ecCorrectSteps}
	for i, g := range target.Glyphs {
		p := &e.particles[i]
		p.homeX, p.homeY = g.X, g.Y
		if !e.unstyled {
			frac := 0.0
			if rowSpan > 0 {
				// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
				frac = float64(maxY-g.Y) / float64(rowSpan)
			}
			final := tteSpectrumAt(e.spectrum, frac)
			pair := [2]tarang.Color{e.fixedColor, final}
			copy(p.colors[:], tteBuildSpectrum(ramp[:0], pair[:], finalSteps[:]))
		}
	}

	// Choose pairs in the same order terminaltexteffects does.
	remaining := make([]int, n)
	for i := range remaining {
		remaining[i] = i
	}
	ratio := e.ratio
	if math.IsNaN(ratio) {
		ratio = 0.1
	}
	rng := newTTEPythonRand(seed)
	maxPairs := n / 2
	pairCount := min(maxPairs, int(ratio*float64(n)/2+0.5))
	if ratio > 0 && maxPairs > 0 {
		pairCount = max(1, pairCount)
	}
	for pair := range pairCount {
		if len(remaining) < 2 {
			break
		}
		ai := rng.below(len(remaining))
		a := remaining[ai]
		remaining = append(remaining[:ai], remaining[ai+1:]...)
		bi := rng.below(len(remaining))
		b := remaining[bi]
		remaining = append(remaining[:bi], remaining[bi+1:]...)

		activation := 1 + (ecSwapDelay+1)*pair
		e.linkPair(a, b, activation)
		e.linkPair(b, a, activation)
	}

	e.totalTick = 1
	for i := range e.particles {
		p := &e.particles[i]
		if !p.paired {
			continue
		}
		if end := p.pairTick + ecPairCount + max(1, p.steps); end > e.totalTick {
			e.totalTick = end
		}
	}

	if e.duration > 0 {
		e.Reset()
		const maxDryTicks = 20000
		for !e.done && e.tick < maxDryTicks {
			e.advanceTick()
		}
		e.totalTick = e.tick
	}
	e.Reset()
}

// linkPair points one character at its partner's input cell and its own home.
func (e *errorCorrect) linkPair(from, to, activation int) {
	p := &e.particles[from]
	other := &e.particles[to]
	p.paired = true
	p.pairTick = activation
	p.startX, p.startY = other.homeX, other.homeY
	dx := p.homeX - p.startX
	dy := p.homeY - p.startY
	p.dist = math.Sqrt(float64(dx*dx + (dy*2)*(dy*2)))
	p.steps = int(math.RoundToEven(p.dist / ecMoveSpeed))
}

// Reset rewinds the correction pass, keeping the target and options.
func (e *errorCorrect) Reset() {
	e.tick = 0
	e.elapsed = 0
	e.drawnInitial = false
	e.done = len(e.particles) == 0
}

// Step advances the correction pass by dt and draws the current frame.
func (e *errorCorrect) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(e.particles) == 0 {
		if e.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		e.drawnInitial = true
		e.done = true
		return true, true
	}

	if e.done && e.drawnInitial {
		return false, true
	}

	if dt > 0 {
		e.elapsed += dt
	}

	targetTick := e.targetTick()

	if !e.drawnInitial {
		if e.duration > 0 && e.totalTick <= 1 && e.elapsed < e.duration {
			e.drawnInitial = true
			e.render(dst)
			return true, false
		}
		e.advanceTick()
		e.drawnInitial = true
		for e.tick < targetTick && !e.done {
			e.advanceTick()
		}
		e.render(dst)
		return true, e.finished()
	}

	if e.duration > 0 && e.totalTick <= 1 && e.elapsed < e.duration {
		return false, false
	}

	if targetTick <= e.tick {
		return false, false
	}

	for e.tick < targetTick && !e.done {
		e.advanceTick()
	}
	e.render(dst)
	return true, e.finished()
}

func (e *errorCorrect) finished() bool {
	return e.done && e.duration > 0
}

func (e *errorCorrect) targetTick() int {
	if e.duration > 0 {
		return tteScaleTargetTick(e.elapsed, e.duration, e.totalTick) + 1
	}
	return tteScaleTargetTick(e.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

func (e *errorCorrect) advanceTick() {
	e.tick++
	if e.tick >= e.totalTick {
		e.done = true
	}
}

// layer reports the painter layer for a particle at tick.
func (e *errorCorrect) layer(p *ecParticle, tick int) uint8 {
	if !p.paired {
		return 0
	}
	start := p.pairTick + ecCorrectStart
	end := start + max(1, p.steps)
	if tick >= start && tick < end {
		return 1
	}
	return 0
}

func (e *errorCorrect) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range e.particles {
		if e.layer(&e.particles[i], e.tick) == 0 {
			e.draw(dst, i)
		}
	}
	for i := range e.particles {
		if e.layer(&e.particles[i], e.tick) == 1 {
			e.draw(dst, i)
		}
	}
}

func (e *errorCorrect) draw(dst *tarang.Frame, i int) {
	p := &e.particles[i]
	g := e.target.Glyphs[i]
	if !p.paired {
		var st tarang.Style
		if !e.unstyled {
			st.FG = p.colors[ecFinalFrames-1]
		}
		dst.SetGlyph(g.X, g.Y, g, st)
		return
	}

	tick := e.tick
	d := tick - p.pairTick
	if d < 0 {
		dst.SetGlyph(p.startX, p.startY, g, e.errorStyle())
		return
	}
	if d < ecErrorTicks-1 {
		if (d/ecFrameTicks)%2 == 0 {
			dst.SetRune(p.startX, p.startY, '▓', e.errorStyle())
			return
		}
		dst.SetGlyph(p.startX, p.startY, g, e.flashStyle())
		return
	}
	if d < ecCorrectStart {
		frame := 0
		if d >= ecErrorTicks {
			frame = (d - ecErrorTicks) / ecFrameTicks
		}
		dst.SetRune(p.startX, p.startY, ecBlockStart[frame], e.errorStyle())
		return
	}

	correctEnd := p.pairTick + ecCorrectStart + max(1, p.steps)
	if tick < correctEnd {
		frame := 0
		x, y := p.startX, p.startY
		k := d - ecCorrectStart
		if k > 0 && p.steps > 0 {
			factor := float64(k) / float64(p.steps)
			progress := factor
			if p.dist > 0 {
				progress = float64(factor*p.dist) / p.dist
			}
			frame = int(math.RoundToEven(float64(ecCorrectFrames-1) * progress))
			frame = min(max(frame, 0), ecCorrectFrames-1)
			x = tteRoundColumn(p.startX, p.homeX, progress)
			y = tteRoundRow(p.startY, p.homeY, e.target.Height, progress)
		}
		dst.SetRune(x, y, '█', tarang.Style{FG: e.correct[frame]})
		return
	}

	settleEnd := correctEnd + ecSettleTicks
	if tick < settleEnd {
		frame := min((tick-correctEnd)/ecFrameTicks, ecBlockEndCount-1)
		var st tarang.Style
		if !e.unstyled {
			st.FG = e.fixedColor
		}
		dst.SetRune(p.homeX, p.homeY, ecBlockEnd[frame], st)
		return
	}

	frame := (tick - settleEnd - 1) / ecFrameTicks
	frame = min(max(frame, 0), ecFinalFrames-1)
	var st tarang.Style
	if !e.unstyled {
		st.FG = p.colors[frame]
	}
	dst.SetGlyph(p.homeX, p.homeY, g, st)
}

func (e *errorCorrect) errorStyle() tarang.Style {
	return tarang.Style{FG: e.errorColor}
}

func (e *errorCorrect) flashStyle() tarang.Style {
	return tarang.Style{FG: printHeadColor}
}

// tteRoundColumn rounds an interpolated cell column in terminaltexteffects'
// 1-based column space, then returns the 0-based column.
func tteRoundColumn(fromX, toX int, t float64) int {
	u := 1 - t
	a := float64(fromX + 1)
	b := float64(toX + 1)
	return int(math.RoundToEven(float64(u*a)+float64(t*b))) - 1
}

// tteRoundRow rounds an interpolated row in terminaltexteffects' bottom-up row
// space, then returns the 0-based top-down row.
func tteRoundRow(fromY, toY, height int, t float64) int {
	u := 1 - t
	a := float64(height - fromY)
	b := float64(height - toY)
	row := int(math.RoundToEven(float64(u*a) + float64(t*b)))
	return height - row
}

// ttePythonRand reproduces CPython's Mersenne Twister stream. terminaltexteffects
// draws its random character choices and shuffles from Python's global random
// module, so replaying that stream makes a seeded Tarang effect match it tick
// for tick.
type ttePythonRand struct {
	mt  [624]uint32
	idx int
}

func newTTEPythonRand(seed uint64) ttePythonRand {
	var r ttePythonRand
	var key [2]uint32
	n := 0
	for v := seed; v != 0; v >>= 32 {
		key[n] = uint32(v)
		n++
	}
	if n == 0 {
		n = 1
	}
	r.initByArray(key[:n])
	return r
}

func (r *ttePythonRand) initGenrand(s uint32) {
	r.mt[0] = s
	for i := 1; i < len(r.mt); i++ {
		r.mt[i] = 1812433253*(r.mt[i-1]^(r.mt[i-1]>>30)) + uint32(i)
	}
	r.idx = len(r.mt)
}

func (r *ttePythonRand) initByArray(key []uint32) {
	r.initGenrand(19650218)
	i, j := 1, 0
	k := max(len(r.mt), len(key))
	for ; k > 0; k-- {
		r.mt[i] = (r.mt[i] ^ ((r.mt[i-1] ^ (r.mt[i-1] >> 30)) * 1664525)) + key[j] + uint32(j)
		i++
		j++
		if i >= len(r.mt) {
			r.mt[0] = r.mt[len(r.mt)-1]
			i = 1
		}
		if j >= len(key) {
			j = 0
		}
	}
	for k := len(r.mt) - 1; k > 0; k-- {
		r.mt[i] = (r.mt[i] ^ ((r.mt[i-1] ^ (r.mt[i-1] >> 30)) * 1566083941)) - uint32(i)
		i++
		if i >= len(r.mt) {
			r.mt[0] = r.mt[len(r.mt)-1]
			i = 1
		}
	}
	r.mt[0] = 0x80000000
	r.idx = len(r.mt)
}

func (r *ttePythonRand) uint32() uint32 {
	const n = 624
	if r.idx >= n {
		for i := range n {
			y := (r.mt[i] & 0x80000000) | (r.mt[(i+1)%n] & 0x7fffffff)
			r.mt[i] = r.mt[(i+397)%n] ^ (y >> 1)
			if y&1 != 0 {
				r.mt[i] ^= 0x9908b0df
			}
		}
		r.idx = 0
	}
	y := r.mt[r.idx]
	r.idx++
	y ^= y >> 11
	y ^= (y << 7) & 0x9d2c5680
	y ^= (y << 15) & 0xefc60000
	y ^= y >> 18
	return y
}

func (r *ttePythonRand) getrandbits(k uint) uint32 {
	return r.uint32() >> (32 - k)
}

// below returns a uniform integer in [0, n), matching CPython's _randbelow.
func (r *ttePythonRand) below(n int) int {
	k := uint(0)
	for v := n; v > 0; v >>= 1 {
		k++
	}
	for {
		v := int(r.getrandbits(k))
		if v < n {
			return v
		}
	}
}

// shuffle permutes s in place with CPython's random.shuffle algorithm.
func (r *ttePythonRand) shuffle(s []int) {
	for i := len(s) - 1; i > 0; i-- {
		j := r.below(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}
