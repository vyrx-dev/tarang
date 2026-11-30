package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SwarmOption configures a [Swarm] effect.
type SwarmOption func(*swarmConfig)

type swarmConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
}

// WithSwarmDuration sets how long the swarms take to cross the canvas.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithSwarmDuration(d time.Duration) SwarmOption {
	return func(c *swarmConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSwarmGradient sets the color ramp glyphs land in.
//
// An empty gradient renders landed glyphs unstyled.
func WithSwarmGradient(g tarang.Gradient) SwarmOption {
	return func(c *swarmConfig) {
		c.gradient = g
	}
}

// WithSwarmColor sets the color of glyphs while they ride a swarm.
func WithSwarmColor(c tarang.Color) SwarmOption {
	return func(cfg *swarmConfig) {
		cfg.color = c
	}
}

// Swarm splits the text into small swarms that fly in from the edges along
// seeded curves, peeling glyphs off into their home cells as they pass.
func Swarm(opts ...SwarmOption) tarang.Effect {
	cfg := swarmConfig{
		duration: 1600 * time.Millisecond,
		gradient: defaultGradient(),
		color:    tarang.MustHex("#facc15"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &swarm{
		duration: cfg.duration,
		gradient: cfg.gradient,
		color:    cfg.color,
	}
}

type swarm struct {
	duration   time.Duration
	gradient   tarang.Gradient
	color      tarang.Color
	target     tarang.Target
	count      int
	group      []int
	peelAt     []time.Duration
	peelX      []int
	peelY      []int
	pathJitter []float64
	orbitAmp   []float64
	orbitPhase []float64
	colors     []tarang.Color
	ctrlX      []float64
	ctrlY      []float64
	startAt    []time.Duration
	groupCount []int
	groupSeen  []int
	elapsed    time.Duration
	cleared    bool
}

// Init assigns glyphs to swarms and lays out each swarm's flight curve.
func (s *swarm) Init(target tarang.Target, seed uint64) {
	s.target = target
	n := len(target.Glyphs)
	s.group = resizeInts(s.group, n)
	s.peelAt = resizeDurations(s.peelAt, n)
	s.peelX = resizeInts(s.peelX, n)
	s.peelY = resizeInts(s.peelY, n)
	s.pathJitter = resizeFloats(s.pathJitter, n)
	s.orbitAmp = resizeFloats(s.orbitAmp, n)
	s.orbitPhase = resizeFloats(s.orbitPhase, n)
	s.colors = resizeColors(s.colors, n)

	rng := newRNG(seed)
	s.count = 2 + rng.IntN(3)
	s.ctrlX = resizeFloats(s.ctrlX, s.count*4)
	s.ctrlY = resizeFloats(s.ctrlY, s.count*4)
	s.startAt = resizeDurations(s.startAt, s.count)
	s.groupCount = resizeInts(s.groupCount, s.count)
	s.groupSeen = resizeInts(s.groupSeen, s.count)

	w := float64(max(1, target.Width))
	h := float64(max(1, target.Height))
	for k := range s.count {
		base := k * 4
		switch rng.IntN(4) {
		case 0:
			s.ctrlX[base], s.ctrlY[base] = -2, rng.Float64()*h
		case 1:
			s.ctrlX[base], s.ctrlY[base] = w+2, rng.Float64()*h
		case 2:
			s.ctrlX[base], s.ctrlY[base] = rng.Float64()*w, -2
		default:
			s.ctrlX[base], s.ctrlY[base] = rng.Float64()*w, h+2
		}
		s.ctrlX[base+1], s.ctrlY[base+1] = rng.Float64()*w, rng.Float64()*h
		s.ctrlX[base+2], s.ctrlY[base+2] = rng.Float64()*w, rng.Float64()*h
		s.ctrlX[base+3] = w/2 + (rng.Float64()-0.5)*w*0.2
		s.ctrlY[base+3] = h/2 + (rng.Float64()-0.5)*h*0.2
		s.startAt[k] = time.Duration(float64(s.duration) * 0.15 * float64(k) / float64(max(1, s.count-1)))
	}

	for i := range s.groupCount {
		s.groupCount[i] = 0
	}
	for i, g := range target.Glyphs {
		gi := g.X * s.count / max(1, target.Width)
		gi = min(s.count-1, max(0, gi))
		s.group[i] = gi
		s.groupCount[gi]++
	}
	for i := range s.groupSeen {
		s.groupSeen[i] = 0
	}

	travel := s.duration * 55 / 100
	for i, g := range target.Glyphs {
		gi := s.group[i]
		size := s.groupCount[gi]
		frac := 0.5
		if size > 1 {
			frac = float64(s.groupSeen[gi]) / float64(size-1)
		}
		s.groupSeen[gi]++
		s.pathJitter[i] = (rng.Float64() - 0.5) * 0.08
		s.orbitAmp[i] = 1 + rng.Float64()*1.5
		s.orbitPhase[i] = rng.Float64() * 2 * math.Pi

		tPeel := clamp01(0.30 + 0.50*frac + s.pathJitter[i])
		s.peelAt[i] = s.startAt[gi] + time.Duration(float64(travel)*tPeel)
		px, py := s.pathPos(gi, tPeel, i)
		s.peelX[i] = int(math.Round(px))
		s.peelY[i] = int(math.Round(py))
		s.colors[i] = finalColor(s.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	s.Reset()
}

// Reset rewinds the swarms, keeping the target and options.
func (s *swarm) Reset() {
	s.elapsed = 0
	s.cleared = false
}

// Step advances the swarms by dt and draws the current frame.
func (s *swarm) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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
	travel := s.duration * 55 / 100

	dst.Clear(tarang.Style{})
	for i, g := range s.target.Glyphs {
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: s.colors[i]})
			continue
		}
		if s.elapsed < s.peelAt[i] {
			pt := 1.0
			if travel > 0 {
				pt = clamp01(float64(s.elapsed-s.startAt[s.group[i]]) / float64(travel))
			}
			x, y := s.pathPos(s.group[i], pt, i)
			dst.SetGlyph(int(math.Round(x)), int(math.Round(y)), g, tarang.Style{FG: s.color})
			continue
		}

		glideDur := s.duration - s.peelAt[i]
		if glideDur <= 0 {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: s.colors[i]})
			continue
		}
		t := ease.OutCubic(clamp01(float64(s.elapsed-s.peelAt[i]) / float64(glideDur)))
		color := s.colors[i]
		if s.color.Set {
			color = s.color.Lerp(s.colors[i], t)
		}
		dst.SetGlyph(
			lerpRound(s.peelX[i], g.X, t),
			lerpRound(s.peelY[i], g.Y, t),
			g,
			tarang.Style{FG: color},
		)
	}
	return true, done
}

// pathPos evaluates swarm gi's curve at normalized time t with glyph i's
// individual wobble applied.
func (s *swarm) pathPos(gi int, t float64, i int) (float64, float64) {
	t = clamp01(t)
	base := gi * 4
	x := bezier(s.ctrlX[base:base+4], t)
	y := bezier(s.ctrlY[base:base+4], t)
	wob := 2*math.Pi*2*t + s.orbitPhase[i]
	return x + s.orbitAmp[i]*math.Cos(wob), y + s.orbitAmp[i]*math.Sin(wob)
}

func bezier(p []float64, t float64) float64 {
	u := 1 - t
	return u*u*u*p[0] + 3*u*u*t*p[1] + 3*u*t*t*p[2] + t*t*t*p[3]
}
