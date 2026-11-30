package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// MatrixOption configures a [Matrix] effect.
type MatrixOption func(*matrixConfig)

type matrixConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	rainColor tarang.Color
	headColor tarang.Color
}

// WithMatrixDuration sets how long the digital rain runs before every glyph
// has resolved.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithMatrixDuration(d time.Duration) MatrixOption {
	return func(c *matrixConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithMatrixGradient sets the color ramp resolved glyphs settle into.
//
// An empty gradient renders resolved glyphs unstyled.
func WithMatrixGradient(g tarang.Gradient) MatrixOption {
	return func(c *matrixConfig) {
		c.gradient = g
	}
}

// WithMatrixRainColor sets the color of the fading rain tails.
func WithMatrixRainColor(c tarang.Color) MatrixOption {
	return func(cfg *matrixConfig) {
		cfg.rainColor = c
	}
}

// WithMatrixHeadColor sets the color of each rain stream's leading head.
func WithMatrixHeadColor(c tarang.Color) MatrixOption {
	return func(cfg *matrixConfig) {
		cfg.headColor = c
	}
}

// matrixSymbols is the half-width katakana and digit pool the rain cycles
// through.
var matrixSymbols = []rune("ｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿ0123456789")

const matrixFrameStep = 60 * time.Millisecond

// Matrix renders falling streams of digital rain that resolve into the target
// text in the second half of its duration.
func Matrix(opts ...MatrixOption) tarang.Effect {
	cfg := matrixConfig{
		duration:  1800 * time.Millisecond,
		gradient:  defaultGradient(),
		rainColor: tarang.MustHex("#22c55e"),
		headColor: tarang.MustHex("#ecfdf5"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &matrix{
		duration:  cfg.duration,
		gradient:  cfg.gradient,
		rainColor: cfg.rainColor,
		headColor: cfg.headColor,
	}
}

type matrix struct {
	duration  time.Duration
	gradient  tarang.Gradient
	rainColor tarang.Color
	headColor tarang.Color
	target    tarang.Target
	colSpeed  []float64
	colPhase  []float64
	colLen    []int
	resolveAt []float64
	elapsed   time.Duration
	done      bool
}

// Init prepares the rain streams for target from seed.
func (m *matrix) Init(target tarang.Target, seed uint64) {
	m.target = target
	w := target.Width
	m.colSpeed = resizeFloats(m.colSpeed, w)
	m.colPhase = resizeFloats(m.colPhase, w)
	m.colLen = resizeInts(m.colLen, w)
	m.resolveAt = resizeFloats(m.resolveAt, w)

	rng := newRNG(seed)
	maxTrail := max(1, target.Height/2)
	for x := range w {
		m.colSpeed[x] = 1 + 1.5*rng.Float64()
		m.colPhase[x] = rng.Float64()
		m.colLen[x] = max(2, target.Height/4+rng.IntN(maxTrail))
		m.resolveAt[x] = 0.5 + 0.5*float64(x)/float64(max(1, w))
	}
	m.Reset()
}

// Reset rewinds the rain, keeping the target and options.
func (m *matrix) Reset() {
	m.elapsed = 0
	m.done = false
}

// Step advances the rain by dt and draws the current frame.
func (m *matrix) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(m.target.Glyphs) == 0 {
		if m.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		m.done = true
		return true, true
	}
	if m.done {
		return false, true
	}

	if dt > 0 {
		m.elapsed += dt
	}
	progress := 1.0
	if m.duration > 0 {
		progress = clamp01(float64(m.elapsed) / float64(m.duration))
	}

	w, h := m.target.Width, m.target.Height
	dst.Clear(tarang.Style{})
	frame := int(m.elapsed / matrixFrameStep)

	for x := range w {
		if progress >= m.resolveAt[x] {
			continue
		}
		m.drawStream(dst, x, progress, frame, h)
	}

	unstyled := len(m.gradient.Stops) == 0
	for _, g := range m.target.Glyphs {
		resolve := m.resolveAt[g.X]
		if progress < resolve {
			continue
		}
		style := tarang.Style{
			FG: finalColor(m.gradient, g.X, g.Y, w, h, LeftToRight),
		}
		if !unstyled {
			fade := clamp01((progress - resolve) / (1 - resolve))
			if fade < 1 {
				style.FG = m.rainColor.Lerp(style.FG, fade)
			}
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}

	done := progress >= 1
	m.done = done
	return true, done
}

// drawStream paints one column's falling head and fading tail.
func (m *matrix) drawStream(dst *tarang.Frame, x int, progress float64, frame, h int) {
	trail := m.colLen[x]
	span := float64(h + trail)
	head := math.Mod(m.colPhase[x]*span+progress*m.colSpeed[x]*span, span) - float64(trail)
	headRow := int(math.Floor(head))

	for d := range trail {
		y := headRow - d
		if y < 0 || y >= h {
			continue
		}
		style := tarang.Style{}
		if d == 0 {
			style.FG = m.headColor
		} else {
			fade := 1 - float64(d)/float64(trail)
			style.FG = fadeColor(m.rainColor, 0.25+0.75*fade)
		}
		sym := matrixSymbols[int(mixHash(x, y, frame)%uint64(len(matrixSymbols)))]
		dst.SetRune(x, y, sym, style)
	}
}

// resizeFloats returns a float slice of length n, reusing s when it has enough
// capacity.
func resizeFloats(s []float64, n int) []float64 {
	if cap(s) < n {
		return make([]float64, n)
	}
	return s[:n]
}

// resizeInts returns an int slice of length n, reusing s when it has enough
// capacity.
func resizeInts(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// fadeColor scales c toward black by f, clamped to [0, 1].
func fadeColor(c tarang.Color, f float64) tarang.Color {
	if !c.Set {
		return c
	}
	return tarang.RGB(0, 0, 0).Lerp(c, clamp01(f))
}

// mixHash returns a deterministic 64-bit hash of three integers.
func mixHash(a, b, c int) uint64 {
	h := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xc2b2ae3d27d4eb4f ^ uint64(c)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}
