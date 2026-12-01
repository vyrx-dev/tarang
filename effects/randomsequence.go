package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
)

// RandomSequenceOption configures a [RandomSequence] effect.
type RandomSequenceOption func(*randomSequenceConfig)

type randomSequenceConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	highlight      tarang.Color
}

// WithRandomSequenceDuration scales the reveal to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithRandomSequenceDuration(d time.Duration) RandomSequenceOption {
	return func(c *randomSequenceConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithRandomSequenceGradient sets the color ramp applied to settled glyphs.
//
// An empty gradient renders settled glyphs unstyled.
func WithRandomSequenceGradient(g tarang.Gradient) RandomSequenceOption {
	return func(c *randomSequenceConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithRandomSequenceHighlight sets the color newly revealed glyphs fade in from.
//
// The default is the terminal background (#000000), matching
// terminaltexteffects' fade-in from the background color.
func WithRandomSequenceHighlight(c tarang.Color) RandomSequenceOption {
	return func(cfg *randomSequenceConfig) {
		cfg.highlight = c
	}
}

// TTE RandomSequenceConfig defaults.
const (
	randSequenceSpeed      = 0.007
	randSequenceGradSteps  = 12
	randSequenceFadeSteps  = 7
	randSequenceFrames     = randSequenceFadeSteps + 1 // 8 gradient frames per glyph
	randSequenceFrameTicks = 8
	randSequenceTicks      = randSequenceFrames * randSequenceFrameTicks // 64 ticks per glyph
)

var randSequenceDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

// randSequenceGlyph holds one glyph's fade-in spectrum.
type randSequenceGlyph struct {
	colors [randSequenceFrames]tarang.Color
}

// RandomSequence reveals glyphs one at a time in a seeded random order.
//
// Each glyph fades from the terminal background color into its final vertical
// gradient color over eight frames.
func RandomSequence(opts ...RandomSequenceOption) tarang.Effect {
	cfg := randomSequenceConfig{
		gradient: tarang.NewGradient(
			randSequenceDefaultStops[0],
			randSequenceDefaultStops[1],
			randSequenceDefaultStops[2],
		),
		highlight: tarang.MustHex("#000000"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &randomSequence{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		highlight:      cfg.highlight,
	}
}

type randomSequence struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	highlight      tarang.Color

	target    tarang.Target
	unstyled  bool
	spectrum  []tarang.Color
	order     []int
	revealAt  []int
	glyphs    []randSequenceGlyph
	perTick   int
	totalTick int

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init shuffles the reveal order from seed and precomputes each glyph's
// background-to-final fade.
func (r *randomSequence) Init(target tarang.Target, seed uint64) {
	r.target = target
	r.spectrum = r.spectrum[:0]
	r.order = r.order[:0]
	r.revealAt = r.revealAt[:0]
	r.glyphs = r.glyphs[:0]
	r.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		r.Reset()
		return
	}

	r.unstyled = r.customGradient && len(r.gradient.Stops) == 0

	var stops []tarang.Color
	if r.customGradient {
		stops = r.gradient.Stops
	} else {
		stops = randSequenceDefaultStops[:]
	}
	steps := [1]int{randSequenceGradSteps}
	r.spectrum = tteBuildSpectrum(r.spectrum, stops, steps[:])

	minY := target.Glyphs[0].Y
	maxY := target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	rowSpan := maxY - minY

	r.perTick = max(int(randSequenceSpeed*float64(n)), 1)

	r.order = resizeInts(r.order, n)
	for i := range r.order {
		r.order[i] = i
	}
	// terminaltexteffects shuffles with Python's global random module; replaying
	// its MT19937 stream makes the reveal order match for the same seed.
	rng := newTTEPythonRand(seed)
	rng.shuffle(r.order)

	r.revealAt = resizeInts(r.revealAt, n)
	if cap(r.glyphs) < n {
		r.glyphs = make([]randSequenceGlyph, n)
	} else {
		r.glyphs = r.glyphs[:n]
	}

	fadeSteps := [1]int{randSequenceFadeSteps}
	var ramp [randSequenceFrames]tarang.Color
	for k := range n {
		idx := r.order[n-1-k]
		r.revealAt[idx] = k/r.perTick + 1
	}
	for i, g := range target.Glyphs {
		if r.unstyled {
			r.glyphs[i].colors = [randSequenceFrames]tarang.Color{}
			continue
		}
		frac := 0.0
		if rowSpan > 0 {
			// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
			frac = float64(maxY-g.Y) / float64(rowSpan)
		}
		final := tteSpectrumAt(r.spectrum, frac)
		pair := [2]tarang.Color{r.highlight, final}
		copy(r.glyphs[i].colors[:], tteBuildSpectrum(ramp[:0], pair[:], fadeSteps[:]))
	}

	r.totalTick = (n+r.perTick-1)/r.perTick + randSequenceTicks - 1

	if r.duration > 0 {
		r.Reset()
		const maxDryTicks = 20000
		for !r.done && r.tick < maxDryTicks {
			r.advanceTick()
		}
		r.totalTick = r.tick
	}
	r.Reset()
}

// Reset rewinds the reveal, keeping the target and options.
func (r *randomSequence) Reset() {
	r.tick = 0
	r.elapsed = 0
	r.drawnInitial = false
	r.done = len(r.order) == 0
}

// Step advances the reveal by dt and draws the current frame.
func (r *randomSequence) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(r.order) == 0 {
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

	targetTick := r.targetTick()

	if !r.drawnInitial {
		if r.duration > 0 && r.totalTick <= 1 && r.elapsed < r.duration {
			r.drawnInitial = true
			r.render(dst)
			return true, false
		}
		r.advanceTick()
		r.drawnInitial = true
		for r.tick < targetTick && !r.done {
			r.advanceTick()
		}
		r.render(dst)
		return true, r.finished()
	}

	if r.duration > 0 && r.totalTick <= 1 && r.elapsed < r.duration {
		return false, false
	}

	if targetTick <= r.tick {
		return false, false
	}

	for r.tick < targetTick && !r.done {
		r.advanceTick()
	}
	r.render(dst)
	return true, r.finished()
}

func (r *randomSequence) finished() bool {
	return r.done && r.duration > 0
}

func (r *randomSequence) targetTick() int {
	if r.duration > 0 {
		return tteScaleTargetTick(r.elapsed, r.duration, r.totalTick) + 1
	}
	return tteScaleTargetTick(r.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

func (r *randomSequence) advanceTick() {
	r.tick++
	if r.tick >= r.totalTick {
		r.done = true
	}
}

func (r *randomSequence) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range r.glyphs {
		reveal := r.revealAt[i]
		if r.tick < reveal {
			continue
		}
		frame := (r.tick - reveal) / randSequenceFrameTicks
		if frame >= randSequenceFrames {
			frame = randSequenceFrames - 1
		}
		var st tarang.Style
		if !r.unstyled {
			st.FG = r.glyphs[i].colors[frame]
		}
		g := r.target.Glyphs[i]
		dst.SetGlyph(g.X, g.Y, g, st)
	}
}
