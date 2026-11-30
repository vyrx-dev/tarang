package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// BouncyBallsOption configures a [BouncyBalls] effect.
type BouncyBallsOption func(*bouncyBallsConfig)

type bouncyBallsConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	symbol   rune
}

// WithBouncyBallsDuration sets how long the balls take to drop and settle.
//
// Non-positive durations are ignored, keeping the 1400ms default.
func WithBouncyBallsDuration(d time.Duration) BouncyBallsOption {
	return func(c *bouncyBallsConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBouncyBallsGradient sets the color ramp the balls settle into.
//
// An empty gradient renders the balls and final text unstyled.
func WithBouncyBallsGradient(g tarang.Gradient) BouncyBallsOption {
	return func(c *bouncyBallsConfig) {
		c.gradient = g
	}
}

// WithBouncyBallsSymbol sets the rune drawn while a ball is in flight.
//
// A zero rune is ignored, keeping the default '●'.
func WithBouncyBallsSymbol(r rune) BouncyBallsOption {
	return func(c *bouncyBallsConfig) {
		if r != 0 {
			c.symbol = r
		}
	}
}

// BouncyBalls drops glyphs from above the top edge as bouncing balls that
// morph back into their target glyphs on landing.
func BouncyBalls(opts ...BouncyBallsOption) tarang.Effect {
	cfg := bouncyBallsConfig{
		duration: 1400 * time.Millisecond,
		gradient: defaultGradient(),
		symbol:   '●',
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &bouncyBalls{
		duration: cfg.duration,
		gradient: cfg.gradient,
		symbol:   cfg.symbol,
	}
}

type bouncyBalls struct {
	duration time.Duration
	gradient tarang.Gradient
	symbol   rune
	target   tarang.Target
	delay    []time.Duration
	fallDur  []time.Duration
	colors   []tarang.Color
	elapsed  time.Duration
	done     bool
}

// Init prepares the effect for target, staggering each ball's drop from seed.
func (b *bouncyBalls) Init(target tarang.Target, seed uint64) {
	b.target = target

	n := len(target.Glyphs)
	if cap(b.delay) < n {
		b.delay = make([]time.Duration, n)
		b.fallDur = make([]time.Duration, n)
		b.colors = make([]tarang.Color, n)
	} else {
		b.delay = b.delay[:n]
		b.fallDur = b.fallDur[:n]
		b.colors = b.colors[:n]
	}

	rng := newRNG(seed)
	delaySpan := b.duration * 35 / 100
	fallBase := b.duration * 55 / 100
	fallJitter := b.duration * 10 / 100
	for i, g := range target.Glyphs {
		b.colors[i] = finalColor(b.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)

		var delay time.Duration
		if delaySpan > 0 {
			delay = time.Duration(rng.Int64N(int64(delaySpan) + 1))
		}
		fall := fallBase
		if fallJitter > 0 {
			fall += time.Duration(rng.Int64N(int64(fallJitter) + 1))
		}
		if delay+fall > b.duration {
			fall = b.duration - delay
		}
		if fall < time.Nanosecond {
			fall = time.Nanosecond
		}
		b.delay[i] = delay
		b.fallDur[i] = fall
	}
	b.Reset()
}

// Reset rewinds the drops, keeping the target and timing.
func (b *bouncyBalls) Reset() {
	b.elapsed = 0
	b.done = false
}

// Step advances the drops by dt and draws the current frame.
func (b *bouncyBalls) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.done = true
		return true, true
	}

	if dt > 0 {
		b.elapsed += dt
	}
	done := b.elapsed >= b.duration

	dst.Clear(tarang.Style{})
	unstyled := len(b.gradient.Stops) == 0
	for i, g := range b.target.Glyphs {
		fc := b.colors[i]
		if done {
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}
		if b.elapsed < b.delay[i] {
			continue
		}

		t := clamp01(float64(b.elapsed-b.delay[i]) / float64(b.fallDur[i]))
		if t >= 0.92 {
			// The last part of the bounce is the landing, so swap the ball for
			// its glyph as soon as it reaches the target row.
			dst.SetGlyph(g.X, g.Y, g, tarang.Style{FG: fc})
			continue
		}

		y := int(math.Round(-1 + ease.OutBounce(t)*float64(g.Y+1)))
		style := tarang.Style{}
		if !unstyled {
			style.FG = tarang.RGB(255, 255, 255).Lerp(fc, clamp01(t*2))
		}
		dst.SetRune(g.X, y, b.symbol, style)
	}

	b.done = done
	return true, done
}
