package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// FireworksOption configures a [Fireworks] effect.
type FireworksOption func(*fireworksConfig)

type fireworksConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	shells   int
}

// WithFireworksDuration sets how long the display runs.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithFireworksDuration(d time.Duration) FireworksOption {
	return func(c *fireworksConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithFireworksGradient sets the color ramp the glyphs settle into.
//
// An empty gradient renders the sparks and final text unstyled.
func WithFireworksGradient(g tarang.Gradient) FireworksOption {
	return func(c *fireworksConfig) {
		c.gradient = g
	}
}

// WithFireworksShells sets how many firework shells share the glyphs.
//
// Values below 1 are clamped to 1.
func WithFireworksShells(n int) FireworksOption {
	return func(c *fireworksConfig) {
		c.shells = max(1, n)
	}
}

// Fireworks launches shells from the bottom edge, bursts them near each glyph
// cluster's centroid, and settles every glyph back into place.
func Fireworks(opts ...FireworksOption) tarang.Effect {
	cfg := fireworksConfig{
		duration: 1800 * time.Millisecond,
		gradient: defaultGradient(),
		shells:   4,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &fireworks{
		duration: cfg.duration,
		gradient: cfg.gradient,
		shells:   cfg.shells,
	}
}

type fireworks struct {
	duration time.Duration
	gradient tarang.Gradient
	shells   int
	target   tarang.Target

	glyphShell []int
	dirX       []float64
	dirY       []float64
	radius     []float64
	endX       []float64
	endY       []float64
	colors     []tarang.Color

	shellStart []time.Duration
	launchEnd  []time.Duration
	burstEnd   []time.Duration
	apexX      []float64
	apexY      []float64
	sumX       []float64
	sumY       []float64
	counts     []int

	elapsed time.Duration
	done    bool
}

// Init partitions the glyphs into shells and precomputes each burst.
func (f *fireworks) Init(target tarang.Target, seed uint64) {
	f.target = target

	n := len(target.Glyphs)
	if cap(f.glyphShell) < n {
		f.glyphShell = make([]int, n)
		f.dirX = make([]float64, n)
		f.dirY = make([]float64, n)
		f.radius = make([]float64, n)
		f.endX = make([]float64, n)
		f.endY = make([]float64, n)
		f.colors = make([]tarang.Color, n)
	} else {
		f.glyphShell = f.glyphShell[:n]
		f.dirX = f.dirX[:n]
		f.dirY = f.dirY[:n]
		f.radius = f.radius[:n]
		f.endX = f.endX[:n]
		f.endY = f.endY[:n]
		f.colors = f.colors[:n]
	}

	s := max(1, min(f.shells, n))
	if cap(f.shellStart) < s {
		f.shellStart = make([]time.Duration, s)
		f.launchEnd = make([]time.Duration, s)
		f.burstEnd = make([]time.Duration, s)
		f.apexX = make([]float64, s)
		f.apexY = make([]float64, s)
		f.sumX = make([]float64, s)
		f.sumY = make([]float64, s)
		f.counts = make([]int, s)
	} else {
		f.shellStart = f.shellStart[:s]
		f.launchEnd = f.launchEnd[:s]
		f.burstEnd = f.burstEnd[:s]
		f.apexX = f.apexX[:s]
		f.apexY = f.apexY[:s]
		f.sumX = f.sumX[:s]
		f.sumY = f.sumY[:s]
		f.counts = f.counts[:s]
	}

	for k := range s {
		f.sumX[k] = 0
		f.sumY[k] = 0
		f.counts[k] = 0
	}
	for i, g := range target.Glyphs {
		shell := i * s / n
		f.glyphShell[i] = shell
		f.sumX[shell] += float64(g.X)
		f.sumY[shell] += float64(g.Y)
		f.counts[shell]++
	}
	centerX := float64(max(0, target.Width-1)) / 2
	centerY := float64(max(0, target.Height-1)) / 2
	for k := range s {
		if f.counts[k] > 0 {
			f.apexX[k] = f.sumX[k] / float64(f.counts[k])
			f.apexY[k] = f.sumY[k] / float64(f.counts[k])
			continue
		}
		f.apexX[k] = centerX
		f.apexY[k] = centerY
	}

	stagger := time.Duration(0)
	if s > 1 {
		stagger = f.duration * 12 / 100
	}
	launch := f.duration * 22 / 100
	burst := f.duration * 28 / 100
	for k := range s {
		start := time.Duration(0)
		if s > 1 {
			start = time.Duration(int64(stagger) * int64(k) / int64(s-1))
		}
		f.shellStart[k] = start
		f.launchEnd[k] = start + launch
		f.burstEnd[k] = min(start+launch+burst, f.duration)
	}

	rng := newRNG(seed)
	for i, g := range target.Glyphs {
		shell := f.glyphShell[i]
		f.colors[i] = finalColor(f.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)

		dx := float64(g.X) - f.apexX[shell]
		dy := float64(g.Y) - f.apexY[shell]
		dist := math.Hypot(dx, dy)
		if dist < 0.5 {
			angle := rng.Float64() * 2 * math.Pi
			dx = math.Cos(angle)
			dy = math.Sin(angle)
			dist = 1
		}
		f.dirX[i] = dx / dist
		f.dirY[i] = dy / dist
		f.radius[i] = math.Max(2, dist*1.5)
		f.endX[i] = f.apexX[shell] + f.dirX[i]*f.radius[i]
		f.endY[i] = f.apexY[shell] + f.dirY[i]*f.radius[i]
	}
	f.Reset()
}

// Reset rewinds the display, keeping the target and shell layout.
func (f *fireworks) Reset() {
	f.elapsed = 0
	f.done = false
}

// Step advances the display by dt and draws the current frame.
func (f *fireworks) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(f.target.Glyphs) == 0 {
		if f.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		f.done = true
		return true, true
	}

	if dt > 0 {
		f.elapsed += dt
	}
	done := f.elapsed >= f.duration

	dst.Clear(tarang.Style{})
	unstyled := len(f.gradient.Stops) == 0
	bright := tarang.RGB(255, 240, 190)
	spark := tarang.RGB(255, 250, 220)

	if !done {
		for k := range len(f.shellStart) {
			if f.elapsed < f.shellStart[k] || f.elapsed >= f.launchEnd[k] {
				continue
			}
			u := 1.0
			if span := f.launchEnd[k] - f.shellStart[k]; span > 0 {
				u = clamp01(float64(f.elapsed-f.shellStart[k]) / float64(span))
			}
			y := int(math.Round(float64(f.target.Height-1) + (f.apexY[k]-float64(f.target.Height-1))*ease.OutCubic(u)))
			symbol := '│'
			if u > 0.6 {
				symbol = '*'
			}
			style := tarang.Style{}
			if !unstyled {
				style.FG = spark
			}
			dst.SetRune(int(math.Round(f.apexX[k])), y, symbol, style)
		}
	}

	for i, g := range f.target.Glyphs {
		fc := f.colors[i]
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}

		shell := f.glyphShell[i]
		if f.elapsed < f.launchEnd[shell] {
			continue
		}
		if f.elapsed < f.burstEnd[shell] {
			e := 1.0
			if span := f.burstEnd[shell] - f.launchEnd[shell]; span > 0 {
				e = clamp01(float64(f.elapsed-f.launchEnd[shell]) / float64(span))
			}
			reach := ease.OutCubic(e)
			x := f.apexX[shell] + f.dirX[i]*f.radius[i]*reach
			y := f.apexY[shell] + f.dirY[i]*f.radius[i]*reach + 0.25*float64(f.target.Height)*e*e
			style := tarang.Style{}
			if !unstyled {
				style.FG = fc.Lerp(bright, 1-e)
			}
			dst.SetRune(int(math.Round(x)), int(math.Round(y)), burstSymbol(e), style)
			continue
		}

		t := 1.0
		if span := f.duration - f.burstEnd[shell]; span > 0 {
			t = ease.OutCubic(clamp01(float64(f.elapsed-f.burstEnd[shell]) / float64(span)))
		}
		x := lerpRound(int(math.Round(f.endX[i])), g.X, t)
		y := lerpRound(int(math.Round(f.endY[i])), g.Y, t)
		style := tarang.Style{}
		if !unstyled {
			style.FG = bright.Lerp(fc, t)
		}
		dst.SetGlyph(x, y, g, style)
	}

	f.done = done
	return true, done
}

// burstSymbol cycles the spark glyph as a burst expands.
func burstSymbol(t float64) rune {
	switch {
	case t < 0.35:
		return '*'
	case t < 0.7:
		return '+'
	default:
		return '·'
	}
}
