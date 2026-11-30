package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SmokeOption configures a [Smoke] effect.
type SmokeOption func(*smokeConfig)

type smokeConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
}

// WithSmokeDuration sets how long the smoke front takes to cross the canvas.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithSmokeDuration(d time.Duration) SmokeOption {
	return func(c *smokeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSmokeGradient sets the color ramp glyphs emerge in.
//
// An empty gradient renders emerged glyphs unstyled.
func WithSmokeGradient(g tarang.Gradient) SmokeOption {
	return func(c *smokeConfig) {
		c.gradient = g
	}
}

// WithSmokeColor sets the base color of billowing smoke glyphs.
//
// An unset color renders smoke glyphs unstyled.
func WithSmokeColor(c tarang.Color) SmokeOption {
	return func(cfg *smokeConfig) {
		cfg.color = c
	}
}

// smokeSymbols is the density ramp a billowing cell cycles through.
var smokeSymbols = [3]rune{'▓', '▒', '░'}

// Smoke expands a billowing smoke front from a seeded origin, revealing glyphs
// as the smoke clears behind the wavefront.
func Smoke(opts ...SmokeOption) tarang.Effect {
	cfg := smokeConfig{
		duration: 1600 * time.Millisecond,
		gradient: defaultGradient(),
		color:    tarang.MustHex("#94a3b8"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &smoke{
		duration: cfg.duration,
		gradient: cfg.gradient,
		color:    cfg.color,
	}
}

type smoke struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	target   tarang.Target
	arrive   []time.Duration
	clearDur []time.Duration
	noise    []float64
	dist     []float64
	colors   []tarang.Color
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes the organic wavefront timing from a seeded origin.
func (s *smoke) Init(target tarang.Target, seed uint64) {
	s.target = target
	n := len(target.Glyphs)
	s.arrive = resizeDurations(s.arrive, n)
	s.clearDur = resizeDurations(s.clearDur, n)
	s.noise = resizeFloats(s.noise, n)
	s.dist = resizeFloats(s.dist, n)
	s.colors = resizeColors(s.colors, n)

	rng := newRNG(seed)
	ox := rng.Float64() * float64(max(1, target.Width-1))
	oy := rng.Float64() * float64(max(1, target.Height-1))

	maxDist := 0.0
	for i, g := range target.Glyphs {
		dx := float64(g.X) - ox
		dy := float64(g.Y) - oy
		angle := math.Atan2(dy, dx)
		noise := rng.Float64() * 2 * math.Pi
		s.noise[i] = noise
		dist := math.Hypot(dx, dy) * (1 + 0.18*math.Sin(3*angle+noise))
		if dist < 0 {
			dist = 0
		}
		s.dist[i] = dist
		if dist > maxDist {
			maxDist = dist
		}
	}
	if maxDist <= 0 {
		maxDist = 1
	}

	spread := time.Duration(float64(s.duration) * 0.65)
	base := time.Duration(float64(s.duration) * 0.10)
	clear := time.Duration(float64(s.duration) * 0.18)
	for i, g := range target.Glyphs {
		s.arrive[i] = base + time.Duration(float64(spread)*(s.dist[i]/maxDist))
		s.clearDur[i] = clear
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	s.Reset()
}

// Reset rewinds the smoke front, keeping the target and options.
func (s *smoke) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the smoke front by dt and draws the current frame.
func (s *smoke) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
	done := s.elapsed >= s.duration

	dst.Clear(tarang.Style{})
	for i, g := range s.target.Glyphs {
		if done || s.elapsed >= s.arrive[i]+s.clearDur[i] {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: s.colors[i]})
			continue
		}
		if s.elapsed < s.arrive[i] {
			continue
		}

		local := float64(s.elapsed-s.arrive[i]) / float64(s.clearDur[i])
		idx := min(len(smokeSymbols)-1, int(local*float64(len(smokeSymbols))))
		dst.SetRune(g.X, g.Y, smokeSymbols[idx], tarang.Style{
			FG: shadeColor(s.color, 1-0.55*local),
		})
	}
	return true, done
}

// shadeColor scales c's channels by f, returning the zero color when c is
// unset so unset colors stay unstyled.
func shadeColor(c tarang.Color, f float64) tarang.Color {
	if !c.Set {
		return tarang.Color{}
	}
	return tarang.RGB(
		clampByte(float64(c.R)*f),
		clampByte(float64(c.G)*f),
		clampByte(float64(c.B)*f),
	)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
