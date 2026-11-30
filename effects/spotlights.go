package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SpotlightsOption configures a [Spotlights] effect.
type SpotlightsOption func(*spotlightsConfig)

type spotlightsConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	count    int
}

// WithSpotlightsDuration sets how long the spotlights roam.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithSpotlightsDuration(d time.Duration) SpotlightsOption {
	return func(c *spotlightsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSpotlightsGradient sets the color ramp the lights reveal.
//
// An empty gradient leaves the lit text unstyled.
func WithSpotlightsGradient(g tarang.Gradient) SpotlightsOption {
	return func(c *spotlightsConfig) {
		c.gradient = g
	}
}

// WithSpotlightsCount sets how many spotlights roam the canvas.
//
// Values below 1 clamp to 1.
func WithSpotlightsCount(n int) SpotlightsOption {
	return func(c *spotlightsConfig) {
		c.count = max(1, n)
	}
}

// spotlightDim is the unlit glyph color: a dark slate gray that keeps the text
// legible before a spotlight reaches it.
var spotlightDim = tarang.RGB(38, 44, 56)

// spotlightAmplitude keeps the roaming centers away from the canvas edges.
const spotlightAmplitude = 0.38

// spotlightConverge is the fraction of the duration after which the lights
// begin converging on the center.
const spotlightConverge = 0.7

// Spotlights roams several soft circular lights over dimmed text.
//
// Each light follows a deterministic seeded Lissajous path. During the final
// 30% of the duration the lights converge on the center and widen until the
// whole canvas is lit.
func Spotlights(opts ...SpotlightsOption) tarang.Effect {
	cfg := spotlightsConfig{
		duration: 1800 * time.Millisecond,
		gradient: defaultGradient(),
		count:    3,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &spotlights{
		duration: cfg.duration,
		gradient: cfg.gradient,
		count:    cfg.count,
	}
}

type spotlights struct {
	duration time.Duration
	gradient tarang.Gradient
	count    int
	target   tarang.Target
	colors   []tarang.Color
	freqX    []float64
	freqY    []float64
	phaseX   []float64
	phaseY   []float64
	baseR    []float64
	cx       []float64
	cy       []float64
	radius   []float64
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes final colors and the seeded path of every spotlight.
func (s *spotlights) Init(target tarang.Target, seed uint64) {
	s.target = target
	n := len(target.Glyphs)
	if cap(s.colors) < n {
		s.colors = make([]tarang.Color, n)
	} else {
		s.colors = s.colors[:n]
	}
	for i, g := range target.Glyphs {
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}

	s.resizeSpots()
	rng := newRNG(seed)
	for k := range s.count {
		s.freqX[k] = float64(1 + rng.IntN(3))
		s.freqY[k] = float64(1 + rng.IntN(3))
		s.phaseX[k] = rng.Float64()
		s.phaseY[k] = rng.Float64()
		s.baseR[k] = 0.16 + 0.06*rng.Float64()
	}
	s.Reset()
}

// resizeSpots sizes the per-spotlight parameter slices, reusing capacity.
func (s *spotlights) resizeSpots() {
	if cap(s.freqX) < s.count {
		s.freqX = make([]float64, s.count)
		s.freqY = make([]float64, s.count)
		s.phaseX = make([]float64, s.count)
		s.phaseY = make([]float64, s.count)
		s.baseR = make([]float64, s.count)
		s.cx = make([]float64, s.count)
		s.cy = make([]float64, s.count)
		s.radius = make([]float64, s.count)
		return
	}
	s.freqX = s.freqX[:s.count]
	s.freqY = s.freqY[:s.count]
	s.phaseX = s.phaseX[:s.count]
	s.phaseY = s.phaseY[:s.count]
	s.baseR = s.baseR[:s.count]
	s.cx = s.cx[:s.count]
	s.cy = s.cy[:s.count]
	s.radius = s.radius[:s.count]
}

// Reset rewinds the roam, keeping the target and options.
func (s *spotlights) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the spotlights by dt and draws the current frame.
func (s *spotlights) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
		if s.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.cleared = true
		return true, true
	}

	if dt > 0 {
		s.elapsed += dt
	}
	progress := 1.0
	if s.duration > 0 {
		progress = math.Min(1, float64(s.elapsed)/float64(s.duration))
	}
	done := progress >= 1

	dst.Clear(tarang.Style{})
	unstyled := len(s.gradient.Stops) == 0
	if done {
		for i, g := range s.target.Glyphs {
			style := tarang.Style{}
			if !unstyled {
				style.FG = s.colors[i]
			}
			dst.SetGlyph(g.X, g.Y, g, style)
		}
		return true, true
	}

	w, h := s.target.Width, s.target.Height
	if w <= 0 || h <= 0 {
		return true, false
	}

	// Radius is measured in cells so the lights stay circular on wide canvases.
	radiusScale := max(6.0, float64(min(w, h)))
	centerX := float64(w-1) / 2
	centerY := float64(h-1) / 2
	coverR := math.Hypot(float64(w)/2, float64(h)/2)
	converge := clamp01((progress - spotlightConverge) / (1 - spotlightConverge))
	lit := tarang.RGB(235, 242, 255)

	// Advance every light once per step instead of once per glyph.
	for k := range s.count {
		cx := (0.5 + spotlightAmplitude*math.Sin(2*math.Pi*(s.freqX[k]*progress+s.phaseX[k]))) * float64(w-1)
		cy := (0.5 + spotlightAmplitude*math.Cos(2*math.Pi*(s.freqY[k]*progress+s.phaseY[k]))) * float64(h-1)
		s.cx[k] = cx + (centerX-cx)*converge
		s.cy[k] = cy + (centerY-cy)*converge

		base := s.baseR[k] * radiusScale
		s.radius[k] = base + (coverR-base)*converge
	}

	for i, g := range s.target.Glyphs {
		best := 0.0
		for k := range s.count {
			dx := float64(g.X) - s.cx[k]
			dy := float64(g.Y) - s.cy[k]
			d := math.Sqrt(dx*dx + dy*dy)
			if r := s.radius[k]; d < r {
				t := 1 - d/r
				t = t * t * (3 - 2*t)
				if t > best {
					best = t
				}
			}
		}

		fc := s.colors[i]
		if unstyled {
			fc = lit
		}
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: spotlightDim.Lerp(fc, best)})
	}
	return true, false
}
