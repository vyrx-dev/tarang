package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// ScatteredOption configures a [Scattered] effect.
type ScatteredOption func(*scatteredConfig)

type scatteredConfig struct {
	duration time.Duration
	easeFn   ease.Func
	gradient tarang.Gradient
	custom   bool
}

// WithScatteredDuration scales the convergence to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithScatteredDuration(d time.Duration) ScatteredOption {
	return func(c *scatteredConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithScatteredEase sets the easing curve applied to each glyph's trajectory.
//
// A nil function is ignored, keeping terminaltexteffects' in_out_back default.
func WithScatteredEase(fn ease.Func) ScatteredOption {
	return func(c *scatteredConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithScatteredGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders glyphs unstyled.
func WithScatteredGradient(g tarang.Gradient) ScatteredOption {
	return func(c *scatteredConfig) {
		c.gradient = g
		c.custom = true
	}
}

// TTE ScatteredConfig defaults.
const (
	scatteredGradientSteps = 12
	scatteredTransition    = 10
	scatteredHoldFrames    = 25
	scatteredSpeed         = 0.5
)

var scatteredDefaultStops = [3]tarang.Color{
	tarang.MustHex("#ff9048"),
	tarang.MustHex("#ab9dff"),
	tarang.MustHex("#bdffea"),
}

// Scattered places every glyph at a seeded random cell and glides it into its
// target with terminaltexteffects' distance-synced color ramp.
//
// Start coordinates and the easing trajectory replay terminaltexteffects'
// seeded Mersenne Twister stream and in_out_back curve, so a seeded Tarang run
// matches TTE tick for tick.
func Scattered(opts ...ScatteredOption) tarang.Effect {
	cfg := scatteredConfig{
		easeFn:   scatteredInOutBack,
		gradient: tarang.NewGradient(scatteredDefaultStops[0], scatteredDefaultStops[1], scatteredDefaultStops[2]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &scattered{
		duration:       cfg.duration,
		easeFn:         cfg.easeFn,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
	}
}

type scattered struct {
	duration       time.Duration
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	final         []tarang.Color
	startCol      []float64
	startRow      []float64
	targetCol     []int
	targetRow     []int
	dist          []float64
	maxSteps      []int

	active      []bool
	layer1      []bool
	pathDone    []bool
	step        []int
	posCol      []int
	posRow      []int
	colorIdx    []int
	activeCount int
	hold        int

	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' seeded start coordinates, then dry-runs the
// timeline so an explicit duration maps its last frame.
func (s *scattered) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.width, s.height = target.Width, target.Height
	s.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || s.width <= 0 || s.height <= 0 {
		s.Reset()
		return
	}

	var stops []tarang.Color
	if s.customGradient {
		stops = s.gradient.Stops
	} else {
		stops = scatteredDefaultStops[:]
	}
	s.spectrum = tteBuildSpectrum(s.spectrum[:0], stops, []int{scatteredGradientSteps})

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}

	s.final = resizeColors(s.final, n)
	s.startCol = resizeFloats(s.startCol, n)
	s.startRow = resizeFloats(s.startRow, n)
	s.targetCol = resizeInts(s.targetCol, n)
	s.targetRow = resizeInts(s.targetRow, n)
	s.dist = resizeFloats(s.dist, n)
	s.maxSteps = resizeInts(s.maxSteps, n)
	s.active = resizeBools(s.active, n)
	s.layer1 = resizeBools(s.layer1, n)
	s.pathDone = resizeBools(s.pathDone, n)
	s.step = resizeInts(s.step, n)
	s.posCol = resizeInts(s.posCol, n)
	s.posRow = resizeInts(s.posRow, n)
	s.colorIdx = resizeInts(s.colorIdx, n)

	rng := newTTEPythonRand(seed)
	fixed := s.width < 2 || s.height < 2
	for i, g := range target.Glyphs {
		s.targetCol[i] = g.X + 1
		s.targetRow[i] = s.height - g.Y
		if s.unstyled {
			s.final[i] = tarang.Color{}
		} else {
			s.final[i] = tteVerticalColor(s.spectrum, g.Y, minY, maxY)
		}
		if fixed {
			s.startCol[i], s.startRow[i] = 1, 1
		} else {
			s.startCol[i] = float64(1 + rng.below(s.width))
			s.startRow[i] = float64(1 + rng.below(s.height))
		}
		s.dist[i] = tteHypot(
			float64(s.targetCol[i]-int(s.startCol[i])),
			float64((s.targetRow[i]-int(s.startRow[i]))*2),
		)
		s.maxSteps[i] = int(math.RoundToEven(s.dist[i] / scatteredSpeed))
	}

	s.Reset()
	for {
		s.advanceTick()
		if s.hold == 0 && s.activeCount == 0 {
			break
		}
	}
	s.totalTick = s.tick
	s.Reset()
}

// Reset rewinds the convergence, keeping the target and precomputed paths.
func (s *scattered) Reset() {
	s.hold = scatteredHoldFrames
	s.activeCount = len(s.target.Glyphs)
	s.tick = 0
	s.elapsed = 0
	s.drawnInitial = false
	s.done = len(s.target.Glyphs) == 0
	for i := range s.active {
		s.active[i] = true
		s.layer1[i] = true
		s.pathDone[i] = false
		s.step[i] = 0
		s.colorIdx[i] = 0
		s.posCol[i] = int(s.startCol[i])
		s.posRow[i] = int(s.startRow[i])
	}
}

// advanceTick produces one terminaltexteffects frame: the opening hold leaves
// the scattered glyphs untouched, then every glyph steps along its path.
func (s *scattered) advanceTick() {
	s.tick++
	if s.totalTick > 0 && s.tick >= s.totalTick {
		s.done = true
	}
	if s.hold > 0 {
		s.hold--
		return
	}

	for i := range s.target.Glyphs {
		if !s.active[i] {
			continue
		}
		if !s.pathDone[i] {
			ms := s.maxSteps[i]
			if ms == 0 {
				s.pathDone[i] = true
				s.layer1[i] = false
			} else {
				s.step[i]++
				s.posCol[i], s.posRow[i] = s.pathPosition(i, s.step[i], ms)
				if s.step[i] >= ms {
					s.pathDone[i] = true
					s.layer1[i] = false
				}
			}
			if s.pathDone[i] {
				s.posCol[i] = s.targetCol[i]
				s.posRow[i] = s.targetRow[i]
				s.colorIdx[i] = scatteredTransition
			}
		}
		if s.pathDone[i] {
			s.active[i] = false
			s.activeCount--
		}
	}
}

// pathPosition returns the rounded cell at one eased step of a glyph's path and
// advances the distance-synced color index by the same progress.
func (s *scattered) pathPosition(gi, step, maxSteps int) (int, int) {
	dist := s.dist[gi]
	factor := s.easeFn(float64(step) / float64(maxSteps))
	travel := float64(factor * dist)
	f := travel / dist
	progress := clamp01(f)
	index := int(math.RoundToEven(float64(scatteredTransition) * progress))
	s.colorIdx[gi] = min(max(index, 0), scatteredTransition)
	u := 1 - f
	targetCol := float64(s.targetCol[gi])
	targetRow := float64(s.targetRow[gi])
	col := int(math.RoundToEven(float64(u*s.startCol[gi]) + float64(f*targetCol)))
	row := int(math.RoundToEven(float64(u*s.startRow[gi]) + float64(f*targetRow)))
	return col, row
}

// Step advances the convergence by dt and draws the current frame.
func (s *scattered) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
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
		s.advanceTick()
		s.drawnInitial = true
		for s.tick < targetTick && !s.done {
			s.advanceTick()
		}
		s.render(dst)
		return true, s.done
	}

	if targetTick <= s.tick {
		return false, false
	}
	for s.tick < targetTick && !s.done {
		s.advanceTick()
	}
	s.render(dst)
	return true, s.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (s *scattered) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints layer 0 (arrived) glyphs before layer 1 (moving) ones.
func (s *scattered) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for layer := range 2 {
		layer1 := layer == 1
		for i := range s.target.Glyphs {
			if s.layer1[i] != layer1 {
				continue
			}
			x := s.posCol[i] - 1
			y := s.height - s.posRow[i]
			if x < 0 || x >= s.width || y < 0 || y >= s.height {
				continue
			}
			style := tarang.Style{}
			if !s.unstyled {
				style.FG = tteLerpColor(s.spectrum[0], s.final[i], float64(s.colorIdx[i])/float64(scatteredTransition))
			}
			dst.SetGlyph(x, y, s.target.Glyphs[i], style)
		}
	}
}

// scatteredInOutBack mirrors terminaltexteffects' in_out_back easing.
//
// The coefficient is a variable, not a constant, so Go evaluates c2 = c1*1.525
// in float64 exactly as CPython does instead of folding it at higher precision.
var (
	scatteredC1 = 1.70158
	scatteredC2 = scatteredC1 * 1.525
)

func scatteredInOutBack(t float64) float64 {
	if t < 0.5 {
		u := 2 * t
		u2 := float64(u * u)
		term := float64((scatteredC2+1)*2*t) - scatteredC2
		return float64(u2*term) / 2
	}
	u := 2*t - 2
	u2 := float64(u * u)
	v := t*2 - 2
	term := float64((scatteredC2+1)*v) + scatteredC2
	return (float64(u2*term) + 2) / 2
}
