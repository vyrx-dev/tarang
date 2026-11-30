package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BeamsOption configures a [Beams] effect.
type BeamsOption func(*beamsConfig)

type beamsConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
}

// WithBeamsDuration sets how long the beams take to cross the canvas.
//
// Non-positive durations are ignored, keeping the 1400ms default.
func WithBeamsDuration(d time.Duration) BeamsOption {
	return func(c *beamsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBeamsGradient sets the color ramp settled glyphs fade into.
//
// An empty gradient renders settled glyphs unstyled.
func WithBeamsGradient(g tarang.Gradient) BeamsOption {
	return func(c *beamsConfig) {
		c.gradient = g
	}
}

// WithBeamsColor sets the color glyphs flash while a beam crosses them.
func WithBeamsColor(c tarang.Color) BeamsOption {
	return func(cfg *beamsConfig) {
		cfg.color = c
	}
}

// Beam geometry is normalized to the sweep coordinate so the effect behaves the
// same on any canvas size.
const (
	beamStagger    = 0.25
	beamTrail      = 0.35
	beamTrailCells = 2
)

// Beams sweeps staggered horizontal and vertical light beams across the text.
//
// A glyph flashes in the beam color when a beam crosses it, then fades into its
// final gradient color. Every glyph is revealed once the duration elapses.
func Beams(opts ...BeamsOption) tarang.Effect {
	cfg := beamsConfig{
		duration: 1400 * time.Millisecond,
		gradient: defaultGradient(),
		color:    tarang.MustHex("#ffffff"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &beams{
		duration: cfg.duration,
		gradient: cfg.gradient,
		color:    cfg.color,
	}
}

type beams struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	target   tarang.Target
	xNorm    []float64
	yNorm    []float64
	rowPhase []float64
	colPhase []float64
	colors   []tarang.Color
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's sweep coordinate, stagger phase, and final
// color.
func (b *beams) Init(target tarang.Target, _ uint64) {
	b.target = target
	n := len(target.Glyphs)
	if cap(b.xNorm) < n {
		b.xNorm = make([]float64, n)
		b.yNorm = make([]float64, n)
		b.rowPhase = make([]float64, n)
		b.colPhase = make([]float64, n)
		b.colors = make([]tarang.Color, n)
	} else {
		b.xNorm = b.xNorm[:n]
		b.yNorm = b.yNorm[:n]
		b.rowPhase = b.rowPhase[:n]
		b.colPhase = b.colPhase[:n]
		b.colors = b.colors[:n]
	}

	xDen := float64(max(1, target.Width-1))
	yDen := float64(max(1, target.Height-1))
	rowDen := float64(max(1, target.Height))
	colDen := float64(max(1, target.Width))
	for i, g := range target.Glyphs {
		b.xNorm[i] = clamp01(float64(g.X) / xDen)
		b.yNorm[i] = clamp01(float64(g.Y) / yDen)
		b.rowPhase[i] = beamStagger * float64(g.Y) / rowDen
		b.colPhase[i] = beamStagger * float64(g.X) / colDen
		b.colors[i] = finalColor(b.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	b.Reset()
}

// Reset rewinds the beams, keeping the target and options.
func (b *beams) Reset() {
	b.elapsed = 0
	b.cleared = false
}

// Step advances the beams by dt and draws the current frame.
func (b *beams) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.cleared = true
		return true, true
	}

	if dt > 0 {
		b.elapsed += dt
	}
	progress := 1.0
	if b.duration > 0 {
		progress = math.Min(1, float64(b.elapsed)/float64(b.duration))
	}
	done := progress >= 1

	dst.Clear(tarang.Style{})
	if !done {
		b.drawBeams(dst, progress)
	}

	w, h := b.target.Width, b.target.Height
	rowActive := w > 1 || h <= 1
	colActive := h > 1
	unstyled := len(b.gradient.Stops) == 0
	for i, g := range b.target.Glyphs {
		if done {
			style := tarang.Style{}
			if !unstyled {
				style.FG = b.colors[i]
			}
			dst.SetGlyph(g.X, g.Y, g, style)
			continue
		}

		glow := 0.0
		revealed := false
		if rowActive {
			front := progress*(1+beamStagger) - b.rowPhase[i]
			if front >= b.xNorm[i] {
				revealed = true
				glow = beamGlow(front-b.xNorm[i], glow)
			}
		}
		if colActive {
			front := progress*(1+beamStagger) - b.colPhase[i]
			if front >= b.yNorm[i] {
				revealed = true
				glow = beamGlow(front-b.yNorm[i], glow)
			}
		}
		if !revealed {
			continue
		}

		style := tarang.Style{}
		switch {
		case unstyled && glow > 0:
			style.FG = b.color
		case !unstyled:
			style.FG = b.color.Lerp(b.colors[i], 1-glow)
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, done
}

// beamGlow returns the brightest trail intensity for a glyph behind a beam.
func beamGlow(distance, current float64) float64 {
	if distance < 0 || distance >= beamTrail {
		return current
	}
	glow := 1 - distance/beamTrail
	if glow > current {
		return glow
	}
	return current
}

// drawBeams paints the leading edge and a short trail for every row and column
// beam. Glyphs are drawn afterwards so they stay readable under a beam.
func (b *beams) drawBeams(dst *tarang.Frame, progress float64) {
	w, h := dst.Width(), dst.Height()
	if w <= 0 || h <= 0 {
		return
	}
	style := tarang.Style{FG: b.color}

	if w > 1 {
		for y := range h {
			front := progress*(1+beamStagger) - beamStagger*float64(y)/float64(h)
			if front < 0 || front > 1+beamTrail {
				continue
			}
			x := int(math.Round(front * float64(w-1)))
			for k := 0; k <= beamTrailCells; k++ {
				xx := x - k
				if xx < 0 {
					break
				}
				if xx >= w {
					continue
				}
				r := '─'
				if k == 0 {
					r = '━'
				}
				dst.SetRune(xx, y, r, style)
			}
		}
	}

	if h > 1 {
		for x := range w {
			front := progress*(1+beamStagger) - beamStagger*float64(x)/float64(w)
			if front < 0 || front > 1+beamTrail {
				continue
			}
			y := int(math.Round(front * float64(h-1)))
			for k := 0; k <= beamTrailCells; k++ {
				yy := y - k
				if yy < 0 {
					break
				}
				if yy >= h {
					continue
				}
				r := '│'
				if k == 0 {
					r = '┃'
				}
				dst.SetRune(x, yy, r, style)
			}
		}
	}
}
