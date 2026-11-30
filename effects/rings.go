package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// RingsOption configures a [Rings] effect.
type RingsOption func(*ringsConfig)

type ringsConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	count    int
}

// WithRingsDuration sets how long the disperse, spin, and release take.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithRingsDuration(d time.Duration) RingsOption {
	return func(c *ringsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithRingsGradient sets the color ramp the released glyphs settle into.
//
// An empty gradient renders the glyphs unstyled.
func WithRingsGradient(g tarang.Gradient) RingsOption {
	return func(c *ringsConfig) {
		c.gradient = g
	}
}

// WithRingsCount sets how many concentric rings the glyphs spread across.
//
// Values below 1 are clamped to 1.
func WithRingsCount(n int) RingsOption {
	return func(c *ringsConfig) {
		c.count = max(1, n)
	}
}

const (
	ringsDisperse = 0.20
	ringsRelease  = 0.75
	ringsTurns    = 1.25
)

// Rings disperses glyphs into concentric rings, spins alternating rings in
// opposite directions, then releases every glyph to its target cell.
func Rings(opts ...RingsOption) tarang.Effect {
	cfg := ringsConfig{
		duration: 1800 * time.Millisecond,
		gradient: defaultGradient(),
		count:    3,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &rings{
		duration: cfg.duration,
		gradient: cfg.gradient,
		count:    cfg.count,
	}
}

type rings struct {
	duration   time.Duration
	gradient   tarang.Gradient
	count      int
	target     tarang.Target
	ringOf     []int
	theta0     []float64
	ringRadius []float64
	elapsed    time.Duration
	done       bool
}

// Init assigns each glyph a ring and its starting angle.
func (r *rings) Init(target tarang.Target, _ uint64) {
	r.target = target
	n := len(target.Glyphs)
	r.ringOf = resizeInts(r.ringOf, n)
	r.theta0 = resizeFloats(r.theta0, n)
	r.ringRadius = resizeFloats(r.ringRadius, r.count)

	w, h := target.Width, target.Height
	cx := float64(w-1) / 2
	cy := float64(h-1) / 2

	// A terminal cell is roughly twice as tall as it is wide, so a ring's
	// vertical radius is half its horizontal radius to look circular.
	maxR := math.Min(float64(w-1)/2, float64(h-1))
	if maxR < 0 {
		maxR = 0
	}
	for k := range r.count {
		r.ringRadius[k] = maxR * float64(k+1) / float64(r.count)
	}

	for i, g := range target.Glyphs {
		r.ringOf[i] = i % r.count
		dx := float64(g.X) - cx
		dy := (float64(g.Y) - cy) * 2
		r.theta0[i] = math.Atan2(dy, dx)
	}
	r.Reset()
}

// Reset rewinds the animation, keeping the target and options.
func (r *rings) Reset() {
	r.elapsed = 0
	r.done = false
}

// Step advances the animation by dt and draws the current frame.
func (r *rings) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(r.target.Glyphs) == 0 {
		if r.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		r.done = true
		return true, true
	}
	if r.done {
		return false, true
	}

	if dt > 0 {
		r.elapsed += dt
	}
	progress := 1.0
	if r.duration > 0 {
		progress = clamp01(float64(r.elapsed) / float64(r.duration))
	}

	w, h := r.target.Width, r.target.Height
	cx := float64(w-1) / 2
	cy := float64(h-1) / 2

	dst.Clear(tarang.Style{})
	for i, g := range r.target.Glyphs {
		ring := r.ringOf[i]
		radius := r.ringRadius[ring]
		theta := r.theta0[i]
		dir := 1.0
		if ring%2 == 1 {
			dir = -1
		}

		var x, y int
		switch {
		case progress < ringsDisperse:
			t := ease.OutCubic(progress / ringsDisperse)
			rx, ry := ringsPoint(cx, cy, radius, theta)
			x = lerpRound(g.X, rx, t)
			y = lerpRound(g.Y, ry, t)
		case progress < ringsRelease:
			spin := 2 * math.Pi * ringsTurns * ((progress - ringsDisperse) / (ringsRelease - ringsDisperse)) * dir
			x, y = ringsPoint(cx, cy, radius, theta+spin)
		default:
			spin := 2 * math.Pi * ringsTurns * dir
			rx, ry := ringsPoint(cx, cy, radius, theta+spin)
			t := ease.InOutCubic((progress - ringsRelease) / (1 - ringsRelease))
			x = lerpRound(rx, g.X, t)
			y = lerpRound(ry, g.Y, t)
		}

		dst.SetGlyph(x, y, g, tarang.Style{
			FG: finalColor(r.gradient, g.X, g.Y, w, h, LeftToRight),
		})
	}

	done := progress >= 1
	r.done = done
	return true, done
}

// ringsPoint returns the integer cell on a ring at the given angle.
func ringsPoint(cx, cy, radius, theta float64) (int, int) {
	x := int(math.Round(cx + radius*math.Cos(theta)))
	y := int(math.Round(cy + 0.5*radius*math.Sin(theta)))
	return x, y
}
