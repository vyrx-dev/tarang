package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// ErrorCorrectOption configures an [ErrorCorrect] effect.
type ErrorCorrectOption func(*errorCorrectConfig)

type errorCorrectConfig struct {
	duration   time.Duration
	gradient   tarang.Gradient
	ratio      float64
	errorColor tarang.Color
	fixedColor tarang.Color
}

// WithErrorCorrectDuration sets how long the correction pass takes.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithErrorCorrectDuration(d time.Duration) ErrorCorrectOption {
	return func(c *errorCorrectConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithErrorCorrectGradient sets the color ramp applied to corrected glyphs.
//
// An empty gradient renders corrected glyphs unstyled.
func WithErrorCorrectGradient(g tarang.Gradient) ErrorCorrectOption {
	return func(c *errorCorrectConfig) {
		c.gradient = g
	}
}

// WithErrorCorrectSwapRatio sets the fraction of glyphs that start swapped.
//
// Values are clamped to [0.05, 1.0]; NaN keeps the 0.35 default.
func WithErrorCorrectSwapRatio(ratio float64) ErrorCorrectOption {
	return func(c *errorCorrectConfig) {
		switch {
		case math.IsNaN(ratio):
			c.ratio = 0.35
		case ratio < 0.05:
			c.ratio = 0.05
		case ratio > 1:
			c.ratio = 1
		default:
			c.ratio = ratio
		}
	}
}

// WithErrorCorrectErrorColor sets the color of swapped glyphs before repair.
func WithErrorCorrectErrorColor(c tarang.Color) ErrorCorrectOption {
	return func(cfg *errorCorrectConfig) {
		cfg.errorColor = c
	}
}

// WithErrorCorrectFixedColor sets the flash color of glyphs that just landed.
func WithErrorCorrectFixedColor(c tarang.Color) ErrorCorrectOption {
	return func(cfg *errorCorrectConfig) {
		cfg.fixedColor = c
	}
}

// ErrorCorrect starts with seeded glyph pairs swapped, then slides each pair
// home and flashes it as corrected.
func ErrorCorrect(opts ...ErrorCorrectOption) tarang.Effect {
	cfg := errorCorrectConfig{
		duration:   1600 * time.Millisecond,
		gradient:   defaultGradient(),
		ratio:      0.35,
		errorColor: tarang.MustHex("#ef4444"),
		fixedColor: tarang.MustHex("#22c55e"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &errorCorrect{
		duration:   cfg.duration,
		gradient:   cfg.gradient,
		ratio:      cfg.ratio,
		errorColor: cfg.errorColor,
		fixedColor: cfg.fixedColor,
	}
}

type errorCorrect struct {
	duration   time.Duration
	gradient   tarang.Gradient
	ratio      float64
	errorColor tarang.Color
	fixedColor tarang.Color
	target     tarang.Target
	pairOf     []int
	perm       []int
	startX     []int
	startY     []int
	correctAt  []time.Duration
	moveDur    []time.Duration
	colors     []tarang.Color
	flash      time.Duration
	elapsed    time.Duration
	cleared    bool
}

// Init prepares the effect for target, choosing swapped pairs from seed.
func (e *errorCorrect) Init(target tarang.Target, seed uint64) {
	e.target = target
	n := len(target.Glyphs)
	e.pairOf = resizeInts(e.pairOf, n)
	e.perm = resizeInts(e.perm, n)
	e.startX = resizeInts(e.startX, n)
	e.startY = resizeInts(e.startY, n)
	e.correctAt = resizeDurations(e.correctAt, n)
	e.moveDur = resizeDurations(e.moveDur, n)
	e.colors = resizeColors(e.colors, n)

	for i, g := range target.Glyphs {
		e.pairOf[i] = -1
		e.perm[i] = i
		e.startX[i] = g.X
		e.startY[i] = g.Y
		e.colors[i] = finalColor(e.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}

	ratio := e.ratio
	if math.IsNaN(ratio) {
		ratio = 0.35
	}
	ratio = min(1, max(0.05, ratio))
	pairCount := 0
	if n >= 2 {
		pairCount = int(math.Round(ratio * float64(n) / 2))
		pairCount = max(1, min(n/2, pairCount))
	}

	rng := newRNG(seed)
	for i := n - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		e.perm[i], e.perm[j] = e.perm[j], e.perm[i]
	}

	span := e.duration * 65 / 100
	base := e.duration * 15 / 100
	slot := time.Duration(0)
	if pairCount > 0 {
		slot = span / time.Duration(pairCount)
	}
	move := slot
	if maxMove := e.duration / 5; move > maxMove {
		move = maxMove
	}
	if move < time.Nanosecond {
		move = time.Nanosecond
	}

	for k := range pairCount {
		a, b := e.perm[2*k], e.perm[2*k+1]
		e.pairOf[a], e.pairOf[b] = k, k
		e.startX[a], e.startY[a] = target.Glyphs[b].X, target.Glyphs[b].Y
		e.startX[b], e.startY[b] = target.Glyphs[a].X, target.Glyphs[a].Y
		at := base + time.Duration(k)*slot
		e.correctAt[a], e.correctAt[b] = at, at
		e.moveDur[a], e.moveDur[b] = move, move
	}

	e.flash = max(e.duration/8, time.Nanosecond)
	e.Reset()
}

// Reset rewinds the correction pass, keeping the target and options.
func (e *errorCorrect) Reset() {
	e.elapsed = 0
	e.cleared = false
}

// Step advances the correction pass by dt and draws the current frame.
func (e *errorCorrect) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(e.target.Glyphs) == 0 {
		if e.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		e.cleared = true
		return true, true
	}

	if dt > 0 {
		e.elapsed += dt
	}
	done := e.elapsed >= e.duration
	dst.Clear(tarang.Style{})

	unstyled := len(e.gradient.Stops) == 0
	errStyle := tarang.Style{}
	if !unstyled {
		errStyle.FG = e.errorColor
	}

	for i, g := range e.target.Glyphs {
		if e.pairOf[i] < 0 {
			style := tarang.Style{}
			if !unstyled {
				style.FG = e.colors[i]
			}
			dst.SetGlyph(g.X, g.Y, g, style)
			continue
		}

		at := e.correctAt[i]
		move := e.moveDur[i]
		if done || e.elapsed >= at+move {
			land := at + move
			t := 1.0
			if !done {
				t = clamp01(float64(e.elapsed-land) / float64(e.flash))
			}
			style := tarang.Style{}
			switch {
			case unstyled:
				if !done && t < 1 {
					style.FG = e.fixedColor
				}
			case t >= 1:
				style.FG = e.colors[i]
			default:
				style.FG = e.fixedColor.Lerp(e.colors[i], t)
			}
			dst.SetGlyph(g.X, g.Y, g, style)
			continue
		}

		if e.elapsed < at {
			x, y := e.startX[i], e.startY[i]
			switch (int(e.elapsed/(90*time.Millisecond)) + i) % 3 {
			case 1:
				dst.SetRune(x, y, '▒', errStyle)
			case 2:
				dst.SetRune(x, y, '!', errStyle)
			default:
				dst.SetGlyph(x, y, g, errStyle)
			}
			continue
		}

		t := 0.0
		if move > 0 {
			t = clamp01(float64(e.elapsed-at) / float64(move))
		}
		t = t * t * (3 - 2*t)
		style := tarang.Style{}
		if unstyled {
			style.FG = e.fixedColor
		} else {
			style.FG = e.errorColor.Lerp(e.fixedColor, t)
		}
		dst.SetGlyph(lerpRound(e.startX[i], g.X, t), lerpRound(e.startY[i], g.Y, t), g, style)
	}
	return true, done
}
