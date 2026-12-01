package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SprayOption configures a [Spray] effect.
type SprayOption func(*sprayConfig)

type sprayConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	easeFn   ease.Func
	dir      Direction
	custom   bool
}

// WithSprayDuration scales the spray animation to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithSprayDuration(d time.Duration) SprayOption {
	return func(c *sprayConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSprayGradient sets the color ramp sprayed glyphs settle into.
//
// An empty gradient renders the spray and final text unstyled.
func WithSprayGradient(g tarang.Gradient) SprayOption {
	return func(c *sprayConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithSprayEase sets the easing curve applied to each glyph's flight.
//
// A nil function is ignored, keeping terminaltexteffects' out_expo default.
func WithSprayEase(fn ease.Func) SprayOption {
	return func(c *sprayConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithSprayDirection sets the edge the spray nozzle sits on.
//
// LeftToRight places the nozzle on the left edge, RightToLeft on the right
// edge, TopToBottom on the top edge, and BottomToTop on the bottom edge.
// Diagonal places it at the top-left corner.
func WithSprayDirection(dir Direction) SprayOption {
	return func(c *sprayConfig) {
		c.dir = dir
	}
}

// TTE SprayConfig defaults.
const (
	sprayGradientSteps = 12
	sprayTransition    = 7
	sprayFramesPerStep = 20
	spraySceneTicks    = (sprayTransition + 1) * sprayFramesPerStep
	spraySpeedMin      = 0.6
	spraySpeedMax      = 1.4
	sprayVolume        = 0.005
)

var sprayDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

// Spray fires glyphs from a single edge point in terminaltexteffects' seeded
// order, tinting each from a random gradient color into its final color.
//
// The per-glyph speeds, start colors, release shuffle, and release counts all
// replay terminaltexteffects' Mersenne Twister stream, so a seeded Tarang run
// matches TTE tick for tick.
func Spray(opts ...SprayOption) tarang.Effect {
	cfg := sprayConfig{
		gradient: tarang.NewGradient(sprayDefaultStops[0], sprayDefaultStops[1], sprayDefaultStops[2]),
		easeFn:   sprayOutExpo,
		dir:      RightToLeft,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &spray{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
		easeFn:         cfg.easeFn,
		dir:            cfg.dir,
	}
}

type spray struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool
	easeFn         ease.Func
	dir            Direction

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	final         []tarang.Color
	start         []tarang.Color
	startCol      []float64
	startRow      []float64
	targetCol     []int
	targetRow     []int
	dist          []float64
	maxSteps      []int
	pending       []int

	released    []bool
	active      []bool
	pathDone    []bool
	layer1      []bool
	step        []int
	sceneTick   []int
	posCol      []int
	posRow      []int
	pendingLen  int
	activeCount int
	volume      int

	rng          ttePythonRand
	rngStart     ttePythonRand
	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' build RNG for speeds, start colors, and the
// release shuffle, then dry-runs the timeline so an explicit duration maps its
// last tick.
func (s *spray) Init(target tarang.Target, seed uint64) {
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
		stops = sprayDefaultStops[:]
	}
	s.spectrum = tteBuildSpectrum(s.spectrum[:0], stops, []int{sprayGradientSteps})

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
	}

	s.final = resizeColors(s.final, n)
	s.start = resizeColors(s.start, n)
	s.startCol = resizeFloats(s.startCol, n)
	s.startRow = resizeFloats(s.startRow, n)
	s.targetCol = resizeInts(s.targetCol, n)
	s.targetRow = resizeInts(s.targetRow, n)
	s.dist = resizeFloats(s.dist, n)
	s.maxSteps = resizeInts(s.maxSteps, n)
	s.pending = resizeInts(s.pending, n)
	s.released = resizeBools(s.released, n)
	s.active = resizeBools(s.active, n)
	s.pathDone = resizeBools(s.pathDone, n)
	s.layer1 = resizeBools(s.layer1, n)
	s.step = resizeInts(s.step, n)
	s.sceneTick = resizeInts(s.sceneTick, n)
	s.posCol = resizeInts(s.posCol, n)
	s.posRow = resizeInts(s.posRow, n)

	originCol, originRow := s.origin()

	rng := newTTEPythonRand(seed)
	minSpeed, maxSpeed := float64(spraySpeedMin), float64(spraySpeedMax)
	for i, g := range target.Glyphs {
		s.targetCol[i] = g.X + 1
		s.targetRow[i] = s.height - g.Y
		if s.unstyled {
			s.final[i] = tarang.Color{}
		} else {
			s.final[i] = tteVerticalColor(s.spectrum, g.Y, minY, maxY)
		}
		speed := minSpeed + float64((maxSpeed-minSpeed)*rng.float64())
		s.startCol[i] = float64(originCol)
		s.startRow[i] = float64(originRow)
		s.dist[i] = tteHypot(
			float64(s.targetCol[i]-originCol),
			float64((s.targetRow[i]-originRow)*2),
		)
		s.maxSteps[i] = int(math.RoundToEven(s.dist[i] / speed))
		if s.unstyled || len(s.spectrum) == 0 {
			s.start[i] = tarang.Color{}
		} else {
			s.start[i] = s.spectrum[rng.below(len(s.spectrum))]
		}
		s.pending[i] = i
	}
	rng.shuffle(s.pending)
	s.volume = max(int(float64(n)*sprayVolume), 1)
	s.rngStart = rng

	s.Reset()
	for {
		s.advanceTick()
		if s.pendingLen == 0 && s.activeCount == 0 {
			break
		}
	}
	s.totalTick = s.tick
	s.Reset()
}

// origin returns the 1-based TTE coordinate the nozzle sprays from.
func (s *spray) origin() (int, int) {
	centerColumn := 1 + (s.width-1)/2
	centerRow := 1 + (s.height-1)/2
	switch s.dir {
	case LeftToRight:
		return 1, centerRow
	case TopToBottom:
		return centerColumn, s.height
	case BottomToTop:
		return centerColumn, 1
	case Diagonal:
		return 1, s.height
	default:
		return s.width - 1, centerRow
	}
}

// Reset rewinds the spray, keeping the built target and timing.
func (s *spray) Reset() {
	s.rng = s.rngStart
	s.pendingLen = len(s.pending)
	s.activeCount = 0
	s.tick = 0
	s.elapsed = 0
	s.drawnInitial = false
	s.done = len(s.target.Glyphs) == 0
	for i := range s.released {
		s.released[i] = false
		s.active[i] = false
		s.pathDone[i] = false
		s.layer1[i] = true
		s.step[i] = 0
		s.sceneTick[i] = 0
		s.posCol[i] = int(s.startCol[i])
		s.posRow[i] = int(s.startRow[i])
	}
}

// advanceTick releases the next randomized batch, then steps every active
// glyph's motion and color scene once.
func (s *spray) advanceTick() {
	s.tick++
	if s.totalTick > 0 && s.tick >= s.totalTick {
		s.done = true
	}

	if s.pendingLen > 0 {
		count := 1 + s.rng.below(s.volume)
		for range count {
			if s.pendingLen == 0 {
				break
			}
			gi := s.pending[s.pendingLen-1]
			s.pendingLen--
			s.released[gi] = true
			s.active[gi] = true
			s.activeCount++
			s.pathDone[gi] = false
			s.layer1[gi] = true
			s.step[gi] = 0
			s.sceneTick[gi] = 0
		}
	}

	for i := range s.target.Glyphs {
		if !s.active[i] {
			continue
		}
		if !s.pathDone[i] {
			ms := s.maxSteps[i]
			if ms == 0 {
				s.pathDone[i] = true
				s.posCol[i] = s.targetCol[i]
				s.posRow[i] = s.targetRow[i]
			} else {
				s.step[i]++
				s.posCol[i], s.posRow[i] = s.pathPosition(i, s.step[i], ms)
				if s.step[i] >= ms {
					s.pathDone[i] = true
				}
			}
			if s.pathDone[i] {
				s.layer1[i] = false
			}
		}
		if s.sceneTick[i] < spraySceneTicks {
			s.sceneTick[i]++
		}
		if s.pathDone[i] && s.sceneTick[i] >= spraySceneTicks {
			s.active[i] = false
			s.activeCount--
		}
	}
}

// pathPosition returns the rounded cell at one eased step of a glyph's flight.
func (s *spray) pathPosition(gi, step, maxSteps int) (int, int) {
	dist := s.dist[gi]
	factor := s.easeFn(float64(step) / float64(maxSteps))
	travel := float64(factor * dist)
	f := travel / dist
	u := 1 - f
	targetCol := float64(s.targetCol[gi])
	targetRow := float64(s.targetRow[gi])
	col := int(math.RoundToEven(float64(u*s.startCol[gi]) + float64(f*targetCol)))
	row := int(math.RoundToEven(float64(u*s.startRow[gi]) + float64(f*targetRow)))
	return col, row
}

// Step advances the spray by dt and draws the current frame.
func (s *spray) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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

// targetTick maps elapsed time to the 1-based simulation tick.
func (s *spray) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints layer 0 (arrived) glyphs before layer 1 (in-flight) ones.
func (s *spray) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for layer := range 2 {
		layer1 := layer == 1
		for i := range s.target.Glyphs {
			if !s.released[i] || s.layer1[i] != layer1 {
				continue
			}
			x := s.posCol[i] - 1
			y := s.height - s.posRow[i]
			if x < 0 || x >= s.width || y < 0 || y >= s.height {
				continue
			}
			style := tarang.Style{}
			if !s.unstyled {
				index := 0
				if s.sceneTick[i] > 0 {
					index = (s.sceneTick[i] - 1) / sprayFramesPerStep
				}
				index = min(max(index, 0), sprayTransition)
				style.FG = tteLerpColor(s.start[i], s.final[i], float64(index)/float64(sprayTransition))
			}
			dst.SetGlyph(x, y, s.target.Glyphs[i], style)
		}
	}
}

// sprayOutExpo mirrors terminaltexteffects' out_expo easing.
func sprayOutExpo(t float64) float64 {
	if t == 1 {
		return 1
	}
	return 1 - math.Pow(2, -10*t)
}
