package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// TypewriterOption configures a [Typewriter] effect.
type TypewriterOption func(*typewriterConfig)

type typewriterConfig struct {
	duration time.Duration
	cursor   rune
	gradient tarang.Gradient
}

// WithTypewriterDuration sets how long the reveal takes.
//
// Non-positive durations are ignored, keeping the 800ms default.
func WithTypewriterDuration(d time.Duration) TypewriterOption {
	return func(c *typewriterConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithTypewriterCursor sets the glyph shown at the reveal head.
//
// A zero rune disables the cursor.
func WithTypewriterCursor(r rune) TypewriterOption {
	return func(c *typewriterConfig) {
		c.cursor = r
	}
}

// WithTypewriterGradient sets the color ramp applied across revealed glyphs.
//
// An empty gradient renders unstyled text.
func WithTypewriterGradient(g tarang.Gradient) TypewriterOption {
	return func(c *typewriterConfig) {
		c.gradient = g
	}
}

// Typewriter reveals text one glyph at a time in reading order.
//
// The reveal head shows an optional cursor until every glyph is visible.
func Typewriter(opts ...TypewriterOption) tarang.Effect {
	cfg := typewriterConfig{
		duration: 800 * time.Millisecond,
		cursor:   '▌',
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &typewriter{
		duration:     cfg.duration,
		cursor:       cfg.cursor,
		gradient:     cfg.gradient,
		lastRevealed: -1,
	}
}

type typewriter struct {
	duration     time.Duration
	cursor       rune
	gradient     tarang.Gradient
	target       tarang.Target
	elapsed      time.Duration
	lastRevealed int
	cleared      bool
}

// Init prepares the effect for target and rewinds the reveal.
func (tw *typewriter) Init(target tarang.Target, _ uint64) {
	tw.target = target
	tw.Reset()
}

// Reset rewinds the reveal, keeping the target and options.
func (tw *typewriter) Reset() {
	tw.elapsed = 0
	tw.lastRevealed = -1
	tw.cleared = false
}

// Step advances the reveal by dt and draws the current frame.
func (tw *typewriter) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	n := len(tw.target.Glyphs)
	if n == 0 {
		if tw.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		tw.cleared = true
		return true, true
	}

	if dt > 0 {
		tw.elapsed += dt
	}
	progress := 1.0
	if tw.duration > 0 {
		progress = math.Min(1, float64(tw.elapsed)/float64(tw.duration))
	}
	done := progress >= 1
	revealed := int(math.Floor(progress * float64(n)))
	if done {
		revealed = n
	}
	if !done && revealed == tw.lastRevealed {
		return false, false
	}
	tw.lastRevealed = revealed

	dst.Clear(tarang.Style{})
	denom := float64(max(1, n-1))
	for i := range revealed {
		g := tw.target.Glyphs[i]
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: tw.gradient.At(float64(g.Index) / denom)})
	}
	if done {
		return true, true
	}
	if tw.cursor != 0 {
		g := tw.target.Glyphs[revealed]
		dst.SetRune(g.X, g.Y, tw.cursor, tarang.Style{FG: tw.gradient.At(float64(revealed) / denom)})
	}
	return true, false
}
