package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
)

// RandomSequenceOption configures a [RandomSequence] effect.
type RandomSequenceOption func(*randomSequenceConfig)

type randomSequenceConfig struct {
	duration  time.Duration
	gradient  tarang.Gradient
	highlight tarang.Color
}

// WithRandomSequenceDuration sets how long the reveal takes.
//
// Non-positive durations are ignored, keeping the 1100ms default.
func WithRandomSequenceDuration(d time.Duration) RandomSequenceOption {
	return func(c *randomSequenceConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithRandomSequenceGradient sets the color ramp applied to settled glyphs.
//
// An empty gradient renders settled glyphs unstyled.
func WithRandomSequenceGradient(g tarang.Gradient) RandomSequenceOption {
	return func(c *randomSequenceConfig) {
		c.gradient = g
	}
}

// WithRandomSequenceHighlight sets the flash color of newly revealed glyphs.
func WithRandomSequenceHighlight(c tarang.Color) RandomSequenceOption {
	return func(cfg *randomSequenceConfig) {
		cfg.highlight = c
	}
}

// RandomSequence reveals glyphs one at a time in a seeded random order.
//
// Each glyph flashes the highlight color and fades into its final gradient
// color.
func RandomSequence(opts ...RandomSequenceOption) tarang.Effect {
	cfg := randomSequenceConfig{
		duration:  1100 * time.Millisecond,
		gradient:  defaultGradient(),
		highlight: tarang.MustHex("#ffffff"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &randomSequence{
		duration:  cfg.duration,
		gradient:  cfg.gradient,
		highlight: cfg.highlight,
	}
}

type randomSequence struct {
	duration  time.Duration
	gradient  tarang.Gradient
	highlight tarang.Color
	target    tarang.Target
	order     []int
	revealAt  []time.Duration
	colors    []tarang.Color
	flash     time.Duration
	elapsed   time.Duration
	cleared   bool
}

// Init prepares the effect for target and shuffles the reveal order from seed.
func (r *randomSequence) Init(target tarang.Target, seed uint64) {
	r.target = target
	n := len(target.Glyphs)
	r.order = resizeInts(r.order, n)
	r.revealAt = resizeDurations(r.revealAt, n)
	r.colors = resizeColors(r.colors, n)

	for i, g := range target.Glyphs {
		r.order[i] = i
		r.colors[i] = finalColor(r.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	rng := newRNG(seed)
	for i := n - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		r.order[i], r.order[j] = r.order[j], r.order[i]
	}
	for k, idx := range r.order {
		r.revealAt[idx] = time.Duration(float64(r.duration) * float64(k) / float64(n))
	}

	r.flash = min(r.duration/4, 250*time.Millisecond)
	r.flash = max(r.flash, time.Nanosecond)
	r.Reset()
}

// Reset rewinds the reveal, keeping the target and options.
func (r *randomSequence) Reset() {
	r.elapsed = 0
	r.cleared = false
}

// Step advances the reveal by dt and draws the current frame.
func (r *randomSequence) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(r.target.Glyphs) == 0 {
		if r.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		r.cleared = true
		return true, true
	}

	if dt > 0 {
		r.elapsed += dt
	}
	done := r.elapsed >= r.duration
	dst.Clear(tarang.Style{})

	unstyled := len(r.gradient.Stops) == 0
	for i, g := range r.target.Glyphs {
		if !done && r.elapsed < r.revealAt[i] {
			continue
		}
		style := tarang.Style{}
		switch {
		case done:
			style.FG = r.colors[i]
		case unstyled:
			if r.highlight.Set {
				style.FG = r.highlight
			}
		default:
			t := clamp01(float64(r.elapsed-r.revealAt[i]) / float64(r.flash))
			t = t * t * (3 - 2*t)
			switch {
			case t >= 1:
				style.FG = r.colors[i]
			case r.highlight.Set:
				style.FG = r.highlight.Lerp(r.colors[i], t)
			default:
				style.FG = r.colors[i]
			}
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
	return true, done
}

func resizeColors(s []tarang.Color, n int) []tarang.Color {
	if cap(s) < n {
		return make([]tarang.Color, n)
	}
	return s[:n]
}
