package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// WavesOption configures a [Waves] effect.
type WavesOption func(*wavesConfig)

type wavesConfig struct {
	duration     time.Duration
	count        int
	waveGradient tarang.Gradient
	gradient     tarang.Gradient
}

// WithWavesDuration sets how long the crest takes to cross the text.
//
// Non-positive durations are ignored, keeping the 1200ms default.
func WithWavesDuration(d time.Duration) WavesOption {
	return func(c *wavesConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithWavesCount sets how many crests the block wave shows.
//
// Values below 1 are clamped to 1.
func WithWavesCount(n int) WavesOption {
	return func(c *wavesConfig) {
		c.count = max(1, n)
	}
}

// WithWavesWaveGradient sets the color ramp applied along the moving crest.
//
// An empty gradient renders crest symbols unstyled.
func WithWavesWaveGradient(g tarang.Gradient) WavesOption {
	return func(c *wavesConfig) {
		c.waveGradient = g
	}
}

// WithWavesGradient sets the color ramp applied to settled glyphs.
//
// An empty gradient renders settled glyphs unstyled.
func WithWavesGradient(g tarang.Gradient) WavesOption {
	return func(c *wavesConfig) {
		c.gradient = g
	}
}

// waveSymbols is the block ramp the crest cycles through, low to high.
var waveSymbols = [7]rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇'}

// waveWindow is the fraction of the sweep each column spends rippling.
const waveWindow = 0.45

// Waves sweeps a sinusoidal block-wave crest across the text, leaving settled
// glyphs in its wake.
//
// Multi-line text ripples diagonally because the crest position rises with the
// row. Every glyph ends in the final text once the duration elapses.
func Waves(opts ...WavesOption) tarang.Effect {
	cfg := wavesConfig{
		duration: 1200 * time.Millisecond,
		count:    2,
		waveGradient: tarang.NewGradient(
			tarang.MustHex("#facc15"),
			tarang.MustHex("#38bdf8"),
			tarang.MustHex("#818cf8"),
		),
		gradient: defaultGradient(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &waves{
		duration:     cfg.duration,
		count:        cfg.count,
		waveGradient: cfg.waveGradient,
		gradient:     cfg.gradient,
	}
}

type waves struct {
	duration     time.Duration
	count        int
	waveGradient tarang.Gradient
	gradient     tarang.Gradient
	target       tarang.Target
	colNorm      []float64
	elapsed      time.Duration
	cleared      bool
}

// Init prepares the effect for target and rewinds the sweep.
func (w *waves) Init(target tarang.Target, _ uint64) {
	w.target = target
	n := len(target.Glyphs)
	if cap(w.colNorm) < n {
		w.colNorm = make([]float64, n)
	} else {
		w.colNorm = w.colNorm[:n]
	}

	// Each row starts slightly further along so multi-line text ripples on a
	// diagonal instead of revealing every row at once.
	xNorm := float64(max(1, target.Width-1))
	yNorm := float64(max(1, target.Height-1))
	for i, g := range target.Glyphs {
		w.colNorm[i] = clamp01(float64(g.X)/xNorm + 0.08*float64(g.Y)/yNorm)
	}
	w.Reset()
}

// Reset rewinds the sweep, keeping the target and options.
func (w *waves) Reset() {
	w.elapsed = 0
	w.cleared = false
}

// Step advances the sweep by dt and draws the current frame.
func (w *waves) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(w.target.Glyphs) == 0 {
		if w.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		w.cleared = true
		return true, true
	}

	if dt > 0 {
		w.elapsed += dt
	}
	progress := 1.0
	if w.duration > 0 {
		progress = math.Min(1, float64(w.elapsed)/float64(w.duration))
	}
	done := progress >= 1

	dst.Clear(tarang.Style{})
	for i, g := range w.target.Glyphs {
		if !done {
			local := (progress*(1+waveWindow) - w.colNorm[i]) / waveWindow
			if local <= 0 {
				// The crest has not reached this column yet; leave it blank.
				continue
			}
			if local < 1 {
				amp := 0.5 * (1 - math.Cos(2*math.Pi*float64(w.count)*local))
				idx := min(len(waveSymbols)-1, int(amp*float64(len(waveSymbols))))
				style := tarang.Style{}
				if len(w.waveGradient.Stops) > 0 {
					style.FG = w.waveGradient.At(local)
				}
				dst.SetRune(g.X, g.Y, waveSymbols[idx], style)
				continue
			}
		}
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{
			FG: finalColor(w.gradient, g.X, g.Y, w.target.Width, w.target.Height, LeftToRight),
		})
	}
	return true, done
}
