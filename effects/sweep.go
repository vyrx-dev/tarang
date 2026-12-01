package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SweepOption configures a [Sweep] effect.
type SweepOption func(*sweepConfig)

type sweepConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	dir            Direction
}

// WithSweepDuration scales the full two-pass sweep to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithSweepDuration(d time.Duration) SweepOption {
	return func(c *sweepConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSweepGradient sets the color ramp painted during the second pass.
//
// An empty gradient leaves the swept text unstyled.
func WithSweepGradient(g tarang.Gradient) SweepOption {
	return func(c *sweepConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithSweepDirection sets the traversal order of the first pass.
//
// The second pass runs back along the opposite order. The default matches
// terminaltexteffects: right-to-left columns, then left-to-right columns.
func WithSweepDirection(dir Direction) SweepOption {
	return func(c *sweepConfig) {
		c.dir = dir
	}
}

// TTE SweepConfig defaults.
const (
	sweepSteps        = 100
	sweepSymbolTicks  = 5
	sweepFinalTicks   = 1
	sweepSceneTicks   = 4*sweepSymbolTicks + sweepFinalTicks // 21
	sweepGradientStep = 8
	sweepSearchFrames = sweepSteps * 2      // both easing passes
	sweepTailFrames   = sweepSceneTicks - 1 // final scene plays out
)

var (
	sweepDefaultStops = [3]tarang.Color{
		tarang.MustHex("#8A008A"),
		tarang.MustHex("#00D1FF"),
		tarang.MustHex("#FFFFFF"),
	}
	sweepSymbols = [4]rune{'█', '▓', '▒', '░'}
	sweepShades  = [5]tarang.Color{
		tarang.MustHex("#A0A0A0"),
		tarang.MustHex("#808080"),
		tarang.MustHex("#404040"),
		tarang.MustHex("#202020"),
		tarang.MustHex("#101010"),
	}
	sweepFinalGray = tarang.MustHex("#808080")
	sweepFillBlack = tarang.RGB(0, 0, 0)
)

type sweepCell struct {
	x, y     int
	glyph    tarang.Glyph
	hasGlyph bool
	input    rune
	group    int32
	group2   int32
	final    tarang.Color
	initial  [4]tarang.Color
	second   [4]tarang.Color
}

// Sweep reveals text in two passes, sweeping across the whole canvas.
//
// The first pass draws sweep symbols across every canvas cell before settling
// on gray input symbols. The second pass runs back the other way, painting each
// glyph into its final vertical gradient.
func Sweep(opts ...SweepOption) tarang.Effect {
	cfg := sweepConfig{
		gradient: tarang.NewGradient(
			sweepDefaultStops[0],
			sweepDefaultStops[1],
			sweepDefaultStops[2],
		),
		dir: RightToLeft,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &sweep{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		dir:            cfg.dir,
	}
}

type sweep struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	dir            Direction

	target    tarang.Target
	unstyled  bool
	cells     []sweepCell
	actFirst  []int
	actSecond []int
	totalTick int

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init builds the full canvas character list, its two-pass group schedule, and
// every cell's sweep scenes.
func (s *sweep) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.cells = s.cells[:0]
	s.actFirst = s.actFirst[:0]
	s.actSecond = s.actSecond[:0]
	s.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		s.Reset()
		return
	}

	s.unstyled = s.customGradient && len(s.gradient.Stops) == 0

	var stops []tarang.Color
	if s.customGradient {
		stops = s.gradient.Stops
	} else {
		stops = sweepDefaultStops[:]
	}
	steps := []int{sweepGradientStep}
	spectrum := tteBuildSpectrum(nil, stops, steps)
	if len(spectrum) == 0 {
		spectrum = []tarang.Color{{}}
	}

	width, height := target.Width, target.Height
	occupied := make([]bool, width*height)
	lead := make([]bool, width*height)
	glyphAt := make([]int, width*height)
	for i := range glyphAt {
		glyphAt[i] = -1
	}
	for i, g := range target.Glyphs {
		if g.X < 0 || g.X >= width || g.Y < 0 || g.Y >= height {
			continue
		}
		occupied[g.Y*width+g.X] = true
		lead[g.Y*width+g.X] = true
		glyphAt[g.Y*width+g.X] = i
		if g.Width == 2 && g.X+1 < width {
			occupied[g.Y*width+g.X+1] = true
			glyphAt[g.Y*width+g.X+1] = i
		}
	}

	// Text bounds for the final vertical gradient.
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

	rng := newTTEPythonRand(seed)
	s.cells = make([]sweepCell, 0, width*height)
	keys := make([]int, 0, width)
	seen := make(map[int]bool)
	for y := range height {
		for x := range width {
			idx := y*width + x
			if occupied[idx] && !lead[idx] {
				// Continuation cell of a wide glyph.
				continue
			}
			c := sweepCell{x: x, y: y, input: ' '}
			if gi := glyphAt[idx]; gi >= 0 {
				c.hasGlyph = true
				c.glyph = target.Glyphs[gi]
				c.input = c.glyph.Rune
				if c.glyph.Extra != "" {
					c.input = ' '
				}
			}

			for k := range 4 {
				c.initial[k] = sweepShades[rng.below(len(sweepShades))]
			}
			for k := range 4 {
				c.second[k] = spectrum[rng.below(len(spectrum))]
			}

			if c.hasGlyph {
				frac := 0.0
				if maxY > minY {
					frac = float64(maxY-c.glyph.Y) / float64(maxY-minY)
				}
				c.final = tteSpectrumAt(spectrum, frac)
			} else {
				c.final = sweepFillBlack
			}
			if s.unstyled {
				c.final = tarang.Color{}
			}

			key := sweepGroupKey(s.dir, x, y)
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
			s.cells = append(s.cells, c)
		}
	}

	numGroups := len(keys)
	if numGroups == 0 {
		s.Reset()
		return
	}
	slices.Sort(keys)
	switch s.dir {
	case RightToLeft, BottomToTop:
		slices.Reverse(keys)
	}
	groupPos := make(map[int]int, numGroups)
	for i, key := range keys {
		groupPos[key] = i
	}
	for i := range s.cells {
		c := &s.cells[i]
		c.group = int32(groupPos[sweepGroupKey(s.dir, c.x, c.y)])
		c.group2 = int32(numGroups-1) - c.group
	}

	s.actFirst = make([]int, numGroups)
	s.actSecond = make([]int, numGroups)
	lengths := sweepEaseLengths(numGroups)
	prev := 0
	for step, length := range lengths {
		for g := prev; g < length; g++ {
			s.actFirst[g] = step
		}
		prev = length
	}
	prev = 0
	for step, length := range lengths {
		for g := prev; g < length; g++ {
			s.actSecond[g] = sweepSteps + step
		}
		prev = length
	}

	// Dry-run the timeline once so an explicit duration maps its final tick.
	s.totalTick = sweepSearchFrames + sweepTailFrames
	s.Reset()
	for !s.done {
		s.advanceTick()
	}
	s.totalTick = s.tick
	s.Reset()
}

// sweepGroupKey returns the traversal group for a cell along dir.
func sweepGroupKey(dir Direction, x, y int) int {
	switch dir {
	case TopToBottom, BottomToTop:
		return y
	case Diagonal:
		return x + y
	default:
		return x
	}
}

// sweepEaseLengths returns the number of sequence elements revealed at each of
// terminaltexteffects' 100 in-out-circ easing steps.
func sweepEaseLengths(size int) []int {
	lengths := make([]int, sweepSteps)
	for step := 1; step <= sweepSteps; step++ {
		ratio := float64(step) / float64(sweepSteps)
		eased := clamp01(sweepInOutCirc(ratio))
		length := int(eased * float64(size))
		if step == sweepSteps {
			length = size
		}
		lengths[step-1] = length
	}
	return lengths
}

// sweepInOutCirc mirrors terminaltexteffects' in_out_circ easing.
func sweepInOutCirc(t float64) float64 {
	if t < 0.5 {
		d := 2 * t
		return (1 - math.Sqrt(1-float64(d*d))) / 2
	}
	d := -2*t + 2
	return (math.Sqrt(1-float64(d*d)) + 1) / 2
}

// Reset rewinds both passes, keeping the target and options.
func (s *sweep) Reset() {
	s.tick = 0
	s.elapsed = 0
	s.drawnInitial = false
	s.done = len(s.cells) == 0
}

// Step advances the sweep by dt and draws the current frame.
func (s *sweep) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.cells) == 0 {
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

	targetTick := s.targetTick()

	if !s.drawnInitial {
		if s.duration > 0 && s.totalTick <= 1 && s.elapsed < s.duration {
			s.drawnInitial = true
			s.render(dst)
			return true, false
		}
		s.advanceTick()
		s.drawnInitial = true
		for s.tick < targetTick && !s.done {
			s.advanceTick()
		}
		s.render(dst)
		return true, s.finished()
	}

	if s.duration > 0 && s.totalTick <= 1 && s.elapsed < s.duration {
		return false, false
	}

	if targetTick <= s.tick {
		return false, false
	}

	for s.tick < targetTick && !s.done {
		s.advanceTick()
	}
	s.render(dst)
	return true, s.finished()
}

// finished reports whether an explicitly timed sweep has completed.
func (s *sweep) finished() bool {
	return s.done && s.duration > 0
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (s *sweep) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

func (s *sweep) advanceTick() {
	s.tick++
	if s.tick >= s.totalTick {
		s.done = true
	}
}

func (s *sweep) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	frame := max(s.tick-1, 0)
	if frame >= s.totalTick {
		frame = s.totalTick - 1
	}
	for i := range s.cells {
		c := &s.cells[i]
		g := c.group
		f1 := s.actFirst[g]
		if frame < f1 {
			continue
		}
		f2 := s.actSecond[c.group2]

		showInput := false
		r := c.input
		var st tarang.Style
		if frame < f2 {
			d := frame - f1
			if d < 4*sweepSymbolTicks {
				k := d / sweepSymbolTicks
				r = sweepSymbols[k]
				if !s.unstyled {
					st.FG = c.initial[k]
				}
			} else {
				showInput = true
				if !s.unstyled {
					st.FG = sweepFinalGray
				}
			}
		} else {
			d := frame - f2
			if d < 4*sweepSymbolTicks {
				k := d / sweepSymbolTicks
				r = sweepSymbols[k]
				if !s.unstyled {
					st.FG = c.second[k]
				}
			} else {
				showInput = true
				if !s.unstyled {
					st.FG = c.final
				}
			}
		}

		if c.hasGlyph && showInput {
			dst.SetGlyph(c.x, c.y, c.glyph, st)
			continue
		}
		dst.SetRune(c.x, c.y, r, st)
	}
}
