package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// LaserEtchOption configures a [LaserEtch] effect.
type LaserEtchOption func(*laserEtchConfig)

type laserEtchConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	beamColor tarang.Color
}

// WithLaserEtchDuration sets how long the etching takes.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithLaserEtchDuration(d time.Duration) LaserEtchOption {
	return func(c *laserEtchConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithLaserEtchGradient sets the color ramp etched glyphs cool into.
//
// An empty gradient renders cooled glyphs unstyled.
func WithLaserEtchGradient(g tarang.Gradient) LaserEtchOption {
	return func(c *laserEtchConfig) {
		c.gradient = g
	}
}

// WithLaserEtchBeamColor sets the color of the emitter beam.
func WithLaserEtchBeamColor(c tarang.Color) LaserEtchOption {
	return func(cfg *laserEtchConfig) {
		cfg.beamColor = c
	}
}

// LaserEtch etches glyphs in row-by-row order with a laser beam.
//
// The beam is drawn from a top-edge emitter to the current glyph. Newly etched
// glyphs show hot sparks that cool into their final gradient color.
func LaserEtch(opts ...LaserEtchOption) tarang.Effect {
	cfg := laserEtchConfig{
		duration:  1600 * time.Millisecond,
		gradient:  defaultGradient(),
		beamColor: tarang.MustHex("#ff3366"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &laserEtch{
		duration:  cfg.duration,
		gradient:  cfg.gradient,
		beamColor: cfg.beamColor,
	}
}

type laserEtch struct {
	duration  time.Duration
	gradient  tarang.Gradient
	beamColor tarang.Color
	target    tarang.Target
	etchAt    []time.Duration
	colors    []tarang.Color
	coolDur   time.Duration
	elapsed   time.Duration
	cleared   bool
}

// Init precomputes the row-by-row etch schedule and each glyph's final color.
func (l *laserEtch) Init(target tarang.Target, _ uint64) {
	l.target = target
	n := len(target.Glyphs)
	l.etchAt = resizeDurations(l.etchAt, n)
	if cap(l.colors) < n {
		l.colors = make([]tarang.Color, n)
	} else {
		l.colors = l.colors[:n]
	}

	start := l.duration * 5 / 100
	end := l.duration * 85 / 100
	span := end - start
	switch {
	case n == 1:
		l.etchAt[0] = start
	case n > 1:
		den := time.Duration(n - 1)
		for i := range n {
			l.etchAt[i] = start + span*time.Duration(i)/den
		}
	}
	l.coolDur = l.duration * 15 / 100
	for i, g := range target.Glyphs {
		l.colors[i] = finalColor(l.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	l.Reset()
}

// Reset rewinds the etch, keeping the target and options.
func (l *laserEtch) Reset() {
	l.elapsed = 0
	l.cleared = false
}

// Step advances the etch by dt and draws the current frame.
func (l *laserEtch) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	n := len(l.target.Glyphs)
	if n == 0 {
		if l.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		l.cleared = true
		return true, true
	}

	if dt > 0 {
		l.elapsed += dt
	}
	progress := 1.0
	if l.duration > 0 {
		progress = math.Min(1, float64(l.elapsed)/float64(l.duration))
	}
	done := progress >= 1

	dst.Clear(tarang.Style{})
	unstyled := len(l.gradient.Stops) == 0
	if done {
		for i, g := range l.target.Glyphs {
			style := tarang.Style{}
			if !unstyled {
				style.FG = l.colors[i]
			}
			dst.SetGlyph(g.X, g.Y, g, style)
		}
		return true, true
	}

	current := 0
	for i := 1; i < n; i++ {
		if l.etchAt[i] > l.elapsed {
			break
		}
		current = i
	}
	l.drawBeam(dst, l.target.Glyphs[current])

	for i, g := range l.target.Glyphs {
		age := l.elapsed - l.etchAt[i]
		if age < 0 {
			continue
		}
		if age < l.coolDur {
			cool := float64(age) / float64(l.coolDur)
			r := '*'
			hot := tarang.RGB(255, 255, 255)
			if cool >= 0.5 {
				r = '+'
				hot = tarang.RGB(255, 150, 40)
			}
			style := tarang.Style{FG: hot}
			if !unstyled {
				style.FG = hot.Lerp(l.colors[i], cool)
			}
			dst.SetRune(g.X, g.Y, r, style)
			continue
		}
		style := tarang.Style{}
		if !unstyled {
			style.FG = l.colors[i]
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, false
}

// drawBeam paints the emitter beam up to the current etch position.
func (l *laserEtch) drawBeam(dst *tarang.Frame, target tarang.Glyph) {
	w, h := dst.Width(), dst.Height()
	if w <= 0 || h <= 0 {
		return
	}
	ex := w / 2
	l.drawLine(dst, ex, 0, target.X, target.Y)
	dst.SetRune(ex, 0, '·', tarang.Style{FG: l.beamColor})
}

// drawLine rasterizes a beam segment with Bresenham's algorithm.
func (l *laserEtch) drawLine(dst *tarang.Frame, x0, y0, x1, y1 int) {
	w, h := dst.Width(), dst.Height()
	if w <= 0 || h <= 0 {
		return
	}

	dxs := x1 - x0
	dys := y1 - y0
	adx := absInt(dxs)
	ady := absInt(dys)
	r := laserRune(dxs, dys, adx, ady)
	style := tarang.Style{FG: l.beamColor}

	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	dx := adx
	dy := -ady
	err := dx + dy
	for {
		if x0 >= 0 && x0 < w && y0 >= 0 && y0 < h {
			dst.SetRune(x0, y0, r, style)
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

// laserRune picks a beam rune from the line's overall slope.
func laserRune(dxs, dys, adx, ady int) rune {
	switch {
	case adx == 0:
		return '|'
	case ady == 0:
		return '·'
	case ady*3 >= adx*4:
		return '|'
	case adx*3 >= ady*4:
		return '·'
	case (dxs > 0) == (dys > 0):
		return '\\'
	default:
		return '/'
	}
}
