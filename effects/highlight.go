package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// HighlightOption configures a [Highlight] effect.
type HighlightOption func(*highlightConfig)

type highlightConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	dir      Direction
	width    float64
}

// WithHighlightDuration sets how long the highlight takes to cross the text.
//
// Non-positive durations are ignored, keeping the 1200ms default.
func WithHighlightDuration(d time.Duration) HighlightOption {
	return func(c *highlightConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithHighlightGradient sets the color ramp applied to the settled text.
//
// An empty gradient renders the text unstyled outside the highlight band.
func WithHighlightGradient(g tarang.Gradient) HighlightOption {
	return func(c *highlightConfig) {
		c.gradient = g
	}
}

// WithHighlightColor sets the specular color inside the highlight band.
//
// An unset color disables the band.
func WithHighlightColor(c tarang.Color) HighlightOption {
	return func(cfg *highlightConfig) {
		cfg.color = c
	}
}

// WithHighlightDirection sets the axis the highlight sweeps along.
func WithHighlightDirection(dir Direction) HighlightOption {
	return func(c *highlightConfig) {
		c.dir = dir
	}
}

// WithHighlightWidth sets the normalized width of the specular band.
//
// Non-positive widths are ignored, keeping the 0.22 default. Widths above 1
// clamp to 1.
func WithHighlightWidth(w float64) HighlightOption {
	return func(c *highlightConfig) {
		if w > 0 {
			c.width = math.Min(w, 1)
		}
	}
}

// Highlight sweeps a bright specular band across text already drawn in its
// final gradient.
//
// Glyphs inside the band blend toward the highlight color and turn bold. Once
// the band passes, the frame settles back to the final gradient.
func Highlight(opts ...HighlightOption) tarang.Effect {
	cfg := highlightConfig{
		duration: 1200 * time.Millisecond,
		gradient: defaultGradient(),
		color:    tarang.MustHex("#ffffff"),
		dir:      Diagonal,
		width:    0.22,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &highlight{
		duration: cfg.duration,
		gradient: cfg.gradient,
		color:    cfg.color,
		dir:      cfg.dir,
		width:    cfg.width,
	}
}

type highlight struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	dir      Direction
	width    float64
	target   tarang.Target
	norms    []float64
	colors   []tarang.Color
	elapsed  time.Duration
	cleared  bool
}

// Init precomputes each glyph's sweep coordinate and final color.
func (h *highlight) Init(target tarang.Target, _ uint64) {
	h.target = target
	n := len(target.Glyphs)
	if cap(h.norms) < n {
		h.norms = make([]float64, n)
		h.colors = make([]tarang.Color, n)
	} else {
		h.norms = h.norms[:n]
		h.colors = h.colors[:n]
	}
	for i, g := range target.Glyphs {
		h.norms[i] = dirNorm(g.X, g.Y, target.Width, target.Height, h.dir)
		h.colors[i] = finalColor(h.gradient, g.X, g.Y, target.Width, target.Height, h.dir)
	}
	h.Reset()
}

// Reset rewinds the highlight, keeping the target and options.
func (h *highlight) Reset() {
	h.elapsed = 0
	h.cleared = false
}

// Step advances the highlight by dt and draws the current frame.
func (h *highlight) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(h.target.Glyphs) == 0 {
		if h.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		h.cleared = true
		return true, true
	}

	if dt > 0 {
		h.elapsed += dt
	}
	progress := 1.0
	if h.duration > 0 {
		progress = math.Min(1, float64(h.elapsed)/float64(h.duration))
	}
	done := progress >= 1

	half := h.width / 2
	center := progress*(1+2*half) - half
	band := h.color.Set && h.width > 0
	unstyled := len(h.gradient.Stops) == 0

	dst.Clear(tarang.Style{})
	for i, g := range h.target.Glyphs {
		style := tarang.Style{}
		if !unstyled {
			style.FG = h.colors[i]
		}
		if !done && band {
			distance := math.Abs(h.norms[i] - center)
			if distance < half {
				intensity := 1 - distance/half
				if unstyled {
					style.FG = h.color
				} else {
					style.FG = h.colors[i].Lerp(h.color, intensity)
				}
				style.Attr |= tarang.AttrBold
			}
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, done
}
