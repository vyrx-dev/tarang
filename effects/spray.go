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
}

// WithSprayDuration sets how long each glyph takes to reach its home cell.
//
// Non-positive durations are ignored, keeping the 1300ms default.
func WithSprayDuration(d time.Duration) SprayOption {
	return func(c *sprayConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSprayGradient sets the color ramp the sprayed glyphs settle into.
//
// An empty gradient renders the spray and final text unstyled.
func WithSprayGradient(g tarang.Gradient) SprayOption {
	return func(c *sprayConfig) {
		c.gradient = g
	}
}

// WithSprayEase sets the easing curve applied to each glyph's arc.
//
// A nil function is ignored, keeping [ease.OutCubic].
func WithSprayEase(fn ease.Func) SprayOption {
	return func(c *sprayConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithSprayDirection sets the edge the spray nozzle sits on.
//
// LeftToRight, RightToLeft, TopToBottom, and BottomToTop select the matching
// edge; Diagonal places the nozzle at the top-left corner.
func WithSprayDirection(dir Direction) SprayOption {
	return func(c *sprayConfig) {
		c.dir = dir
	}
}

// Spray fires glyphs from a single nozzle on one edge along curved arcs into
// their target cells.
func Spray(opts ...SprayOption) tarang.Effect {
	cfg := sprayConfig{
		duration: 1300 * time.Millisecond,
		gradient: defaultGradient(),
		easeFn:   ease.OutCubic,
		dir:      LeftToRight,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &spray{
		duration: cfg.duration,
		gradient: cfg.gradient,
		easeFn:   cfg.easeFn,
		dir:      cfg.dir,
	}
}

type spray struct {
	duration time.Duration
	gradient tarang.Gradient
	easeFn   ease.Func
	dir      Direction
	target   tarang.Target

	delay  []time.Duration
	travel []time.Duration
	startX []int
	startY []int
	ctrlX  []float64
	ctrlY  []float64
	colors []tarang.Color
	order  []int

	elapsed time.Duration
	done    bool
}

// Init precomputes each glyph's nozzle start, arc control point, and timing.
func (s *spray) Init(target tarang.Target, seed uint64) {
	s.target = target

	n := len(target.Glyphs)
	if cap(s.delay) < n {
		s.delay = make([]time.Duration, n)
		s.travel = make([]time.Duration, n)
		s.startX = make([]int, n)
		s.startY = make([]int, n)
		s.ctrlX = make([]float64, n)
		s.ctrlY = make([]float64, n)
		s.colors = make([]tarang.Color, n)
	} else {
		s.delay = s.delay[:n]
		s.travel = s.travel[:n]
		s.startX = s.startX[:n]
		s.startY = s.startY[:n]
		s.ctrlX = s.ctrlX[:n]
		s.ctrlY = s.ctrlY[:n]
		s.colors = s.colors[:n]
	}
	if cap(s.order) < n {
		s.order = make([]int, n)
	} else {
		s.order = s.order[:n]
	}

	rng := newRNG(seed)
	for i := range n {
		s.order[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		s.order[i], s.order[j] = s.order[j], s.order[i]
	}

	nx, ny := sprayNozzle(s.dir, target.Width, target.Height)
	stagger := s.duration * 40 / 100
	jitter := s.duration * 5 / 100
	travelBase := s.duration * 50 / 100
	travelJitter := s.duration * 5 / 100
	for k, idx := range s.order {
		g := target.Glyphs[idx]
		s.startX[idx] = nx
		s.startY[idx] = ny
		s.colors[idx] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)

		var delay time.Duration
		if stagger > 0 {
			delay = time.Duration(int64(stagger) * int64(k) / int64(max(1, n)))
		}
		if jitter > 0 {
			delay += time.Duration(rng.Int64N(int64(jitter) + 1))
		}
		travel := travelBase
		if travelJitter > 0 {
			travel += time.Duration(rng.Int64N(int64(travelJitter) + 1))
		}
		if delay+travel > s.duration {
			travel = s.duration - delay
		}
		if travel < time.Nanosecond {
			travel = time.Nanosecond
		}
		s.delay[idx] = delay
		s.travel[idx] = travel

		mx := (float64(nx) + float64(g.X)) / 2
		my := (float64(ny) + float64(g.Y)) / 2
		dx := float64(g.X - nx)
		dy := float64(g.Y - ny)
		length := math.Hypot(dx, dy)
		if length < 1e-9 {
			s.ctrlX[idx] = mx
			s.ctrlY[idx] = my
			continue
		}
		bow := (rng.Float64()*2 - 1) * math.Min(4, length*0.25)
		s.ctrlX[idx] = mx - dy/length*bow
		s.ctrlY[idx] = my + dx/length*bow
	}
	s.Reset()
}

// Reset rewinds the spray, keeping the target and arcs.
func (s *spray) Reset() {
	s.elapsed = 0
	s.done = false
}

// Step advances the spray by dt and draws the current frame.
func (s *spray) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
		if s.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.done = true
		return true, true
	}

	if dt > 0 {
		s.elapsed += dt
	}
	done := s.elapsed >= s.duration

	dst.Clear(tarang.Style{})
	unstyled := len(s.gradient.Stops) == 0
	bright := tarang.RGB(210, 245, 255)
	for i, g := range s.target.Glyphs {
		fc := s.colors[i]
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}
		if s.elapsed < s.delay[i] {
			continue
		}

		t := clamp01(float64(s.elapsed-s.delay[i]) / float64(s.travel[i]))
		if t >= 1 {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}

		eased := s.easeFn(t)
		x := sprayBezier(float64(s.startX[i]), s.ctrlX[i], float64(g.X), eased)
		y := sprayBezier(float64(s.startY[i]), s.ctrlY[i], float64(g.Y), eased)
		style := tarang.Style{}
		if !unstyled {
			style.FG = bright.Lerp(fc, t)
		}
		dst.SetGlyph(int(math.Round(x)), int(math.Round(y)), g, style)
	}

	s.done = done
	return true, done
}

// sprayNozzle returns the nozzle cell for a spray direction.
func sprayNozzle(dir Direction, w, h int) (int, int) {
	switch dir {
	case RightToLeft:
		return max(0, w-1), h / 2
	case TopToBottom:
		return w / 2, 0
	case BottomToTop:
		return w / 2, max(0, h-1)
	case Diagonal:
		return 0, 0
	default:
		return 0, h / 2
	}
}

// sprayBezier samples a quadratic Bezier curve at t.
func sprayBezier(a, c, b, t float64) float64 {
	u := 1 - t
	return u*u*a + 2*u*t*c + t*t*b
}
