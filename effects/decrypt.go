package effects

import (
	"math/rand/v2"
	"time"

	"github.com/vyrx-dev/tarang"
)

// DecryptOption configures a [Decrypt] effect.
type DecryptOption func(*decryptConfig)

type decryptConfig struct {
	duration time.Duration
	symbols  []rune
	rate     time.Duration
	gradient tarang.Gradient
}

// WithDecryptDuration sets how long the scramble runs before every glyph locks.
//
// Non-positive durations are ignored, keeping the 1200ms default.
func WithDecryptDuration(d time.Duration) DecryptOption {
	return func(c *decryptConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithDecryptSymbols sets the glyph pool used for scrambled characters.
//
// An empty pool is ignored, keeping the default symbol set.
func WithDecryptSymbols(symbols []rune) DecryptOption {
	return func(c *decryptConfig) {
		if len(symbols) > 0 {
			c.symbols = symbols
		}
	}
}

// WithDecryptRate sets how often unlocked glyphs pick a new symbol.
//
// Non-positive rates are ignored, keeping the 45ms default.
func WithDecryptRate(d time.Duration) DecryptOption {
	return func(c *decryptConfig) {
		if d > 0 {
			c.rate = d
		}
	}
}

// WithDecryptGradient sets the color ramp applied to locked glyphs.
//
// An empty gradient renders locked glyphs unstyled.
func WithDecryptGradient(g tarang.Gradient) DecryptOption {
	return func(c *decryptConfig) {
		c.gradient = g
	}
}

// Decrypt scrambles text with random symbols and progressively locks glyphs
// into the target, in shuffled reading order.
func Decrypt(opts ...DecryptOption) tarang.Effect {
	cfg := decryptConfig{
		duration: 1200 * time.Millisecond,
		symbols:  []rune("!@#$%^&*0123456789ABCDEFabcdef<>?/"),
		rate:     45 * time.Millisecond,
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &decrypt{
		duration: cfg.duration,
		symbols:  cfg.symbols,
		rate:     cfg.rate,
		gradient: cfg.gradient,
	}
}

type decrypt struct {
	duration      time.Duration
	symbols       []rune
	rate          time.Duration
	gradient      tarang.Gradient
	target        tarang.Target
	seed          uint64
	lockAt        []time.Duration
	curSym        []rune
	scramblePCG   *rand.PCG
	scrambleRNG   *rand.Rand
	elapsed       time.Duration
	scrambleAccum time.Duration
	done          bool
}

// Init prepares the effect for target, shuffling the lock order from seed.
func (d *decrypt) Init(target tarang.Target, seed uint64) {
	d.target = target
	d.seed = seed

	n := len(target.Glyphs)
	d.lockAt = resizeDurations(d.lockAt, n)
	d.curSym = resizeRunes(d.curSym, n)

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	lockRNG := newRNG(seed)
	for i := n - 1; i > 0; i-- {
		j := lockRNG.IntN(i + 1)
		order[i], order[j] = order[j], order[i]
	}

	if n == 1 {
		d.lockAt[0] = d.duration
	} else if n > 1 {
		span := float64(d.duration * 3 / 4)
		for k, idx := range order {
			d.lockAt[idx] = d.duration/4 + time.Duration(span*float64(k)/float64(n-1))
		}
	}

	d.scramblePCG = rand.NewPCG(0, 0)
	d.scrambleRNG = rand.New(d.scramblePCG)
	d.Reset()
}

// Reset rewinds the scramble and reseeds its source in place.
func (d *decrypt) Reset() {
	if d.scrambleRNG == nil {
		d.scramblePCG = rand.NewPCG(0, 0)
		d.scrambleRNG = rand.New(d.scramblePCG)
	}
	d.scramblePCG.Seed(d.seed^0x5555555555555555, d.seed^0x9e3779b97f4a7c15)
	d.elapsed = 0
	d.scrambleAccum = 0
	d.done = false
	for i := range d.curSym {
		d.curSym[i] = d.symbols[d.scrambleRNG.IntN(len(d.symbols))]
	}
}

// Step advances the scramble by dt and draws the current frame.
func (d *decrypt) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(d.target.Glyphs) == 0 {
		if d.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		d.done = true
		return true, true
	}

	if dt > 0 {
		d.elapsed += dt
		d.scrambleAccum += dt
	}
	for d.scrambleAccum >= d.rate && d.elapsed < d.duration {
		d.scrambleAccum -= d.rate
		for i := range d.target.Glyphs {
			if d.elapsed < d.lockAt[i] {
				d.curSym[i] = d.symbols[d.scrambleRNG.IntN(len(d.symbols))]
			}
		}
	}

	dst.Clear(tarang.Style{})
	unstyled := len(d.gradient.Stops) == 0
	for i, g := range d.target.Glyphs {
		if d.elapsed < d.lockAt[i] {
			style := tarang.Style{}
			if !unstyled {
				style.FG = tarang.RGB(100, 120, 140)
			}
			dst.SetRune(g.X, g.Y, d.curSym[i], style)
			continue
		}
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{
			FG: finalColor(d.gradient, g.X, g.Y, d.target.Width, d.target.Height, LeftToRight),
		})
	}

	d.done = d.elapsed >= d.duration
	return true, d.done
}

func resizeDurations(s []time.Duration, n int) []time.Duration {
	if cap(s) < n {
		return make([]time.Duration, n)
	}
	return s[:n]
}

func resizeRunes(s []rune, n int) []rune {
	if cap(s) < n {
		return make([]rune, n)
	}
	return s[:n]
}
