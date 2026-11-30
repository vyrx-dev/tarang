package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SynthGridOption configures a [SynthGrid] effect.
type SynthGridOption func(*synthGridConfig)

type synthGridConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	gridColor tarang.Color
}

// WithSynthGridDuration sets how long the grid builds, fills, and dissolves.
//
// Non-positive durations are ignored, keeping the 1700ms default.
func WithSynthGridDuration(d time.Duration) SynthGridOption {
	return func(c *synthGridConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSynthGridGradient sets the color ramp revealed glyphs settle into.
//
// An empty gradient renders revealed glyphs unstyled.
func WithSynthGridGradient(g tarang.Gradient) SynthGridOption {
	return func(c *synthGridConfig) {
		c.gradient = g
	}
}

// WithSynthGridGridColor sets the color of the wireframe and its placeholders.
func WithSynthGridGridColor(c tarang.Color) SynthGridOption {
	return func(cfg *synthGridConfig) {
		cfg.gridColor = c
	}
}

const (
	synthGridSpacingX = 4
	synthGridSpacingY = 3
	synthGridExpand   = 0.35
	synthGridFill     = 0.30
	synthGridDissolve = 0.55
)

// SynthGrid expands a synthwave wireframe grid, fills it with glowing
// placeholders, then dissolves the grid while revealing the text inside it.
func SynthGrid(opts ...SynthGridOption) tarang.Effect {
	cfg := synthGridConfig{
		duration:  1700 * time.Millisecond,
		gradient:  defaultGradient(),
		gridColor: tarang.MustHex("#e879f9"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &synthGrid{
		duration:  cfg.duration,
		gradient:  cfg.gradient,
		gridColor: cfg.gridColor,
	}
}

type synthGrid struct {
	duration  time.Duration
	gradient  tarang.Gradient
	gridColor tarang.Color
	target    tarang.Target
	revealAt  []float64
	elapsed   time.Duration
	done      bool
}

// Init prepares the per-glyph reveal schedule for target.
func (s *synthGrid) Init(target tarang.Target, _ uint64) {
	s.target = target
	n := len(target.Glyphs)
	s.revealAt = resizeFloats(s.revealAt, n)
	for i := range n {
		s.revealAt[i] = 0.55 + 0.35*float64(i)/float64(max(1, n-1))
	}
	s.Reset()
}

// Reset rewinds the grid, keeping the target and options.
func (s *synthGrid) Reset() {
	s.elapsed = 0
	s.done = false
}

// Step advances the grid by dt and draws the current frame.
func (s *synthGrid) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
		if s.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.done = true
		return true, true
	}
	if s.done {
		return false, true
	}

	if dt > 0 {
		s.elapsed += dt
	}
	progress := 1.0
	if s.duration > 0 {
		progress = clamp01(float64(s.elapsed) / float64(s.duration))
	}

	w, h := s.target.Width, s.target.Height
	dst.Clear(tarang.Style{})
	if progress < 1 {
		s.drawGrid(dst, w, h, progress)
	}

	unstyled := len(s.gradient.Stops) == 0
	for i, g := range s.target.Glyphs {
		reveal := s.revealAt[i]
		if progress < reveal {
			continue
		}
		style := tarang.Style{
			FG: finalColor(s.gradient, g.X, g.Y, w, h, LeftToRight),
		}
		if !unstyled {
			fade := clamp01((progress - reveal) / (1 - reveal))
			if fade < 1 {
				style.FG = s.gridColor.Lerp(style.FG, fade)
			}
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}

	done := progress >= 1
	s.done = done
	return true, done
}

// drawGrid paints the expanding wireframe, its placeholders, and the dissolve.
func (s *synthGrid) drawGrid(dst *tarang.Frame, w, h int, progress float64) {
	expand := clamp01(progress / synthGridExpand)
	fill := clamp01((progress - synthGridFill) / (synthGridDissolve - synthGridFill))
	dissolve := 0.0
	if progress >= synthGridDissolve {
		dissolve = clamp01((progress - synthGridDissolve) / (1 - synthGridDissolve))
	}

	cx := float64(w-1) / 2
	cy := float64(h-1) / 2
	xr := max(1.0, cx)
	yr := max(1.0, cy)
	dotColor := fadeColor(s.gridColor, 0.55)

	for y := range h {
		for x := range w {
			if dissolve > 0 && synthNoise(x, y, 7) < dissolve {
				continue
			}
			if synthNorm(x, y, cx, cy, xr, yr) > expand {
				continue
			}

			onX := x%synthGridSpacingX == 0
			onY := y%synthGridSpacingY == 0
			var sym rune
			switch {
			case onX && onY:
				sym = '┼'
			case onX:
				sym = '│'
			case onY:
				sym = '─'
			default:
				if fill <= 0 || synthNoise(x, y, 3) >= fill {
					continue
				}
				dst.SetRune(x, y, '·', tarang.Style{FG: dotColor})
				continue
			}
			dst.SetRune(x, y, sym, tarang.Style{FG: s.gridColor})
		}
	}
}

// synthNorm maps a cell to a normalized radial distance in [0, 1].
func synthNorm(x, y int, cx, cy, xr, yr float64) float64 {
	dx := (float64(x) - cx) / xr
	dy := (float64(y) - cy) / yr
	return math.Hypot(dx, dy) / math.Sqrt2
}

// synthNoise returns a deterministic fraction in [0, 1) for a cell.
func synthNoise(x, y, salt int) float64 {
	return float64(mixHash(x, y, salt)%1000) / 1000
}
