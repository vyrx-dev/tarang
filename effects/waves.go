package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// WavesOption configures a [Waves] effect.
type WavesOption func(*wavesConfig)

type wavesConfig struct {
	duration           time.Duration
	count              int
	waveGradient       tarang.Gradient
	customWaveGradient bool
	gradient           tarang.Gradient
	customGradient     bool
}

// WithWavesDuration scales the wave and settle animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithWavesDuration(d time.Duration) WavesOption {
	return func(c *wavesConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithWavesCount sets how many wave cycles each glyph plays before settling.
//
// Values below 1 are clamped to 1.
func WithWavesCount(n int) WavesOption {
	return func(c *wavesConfig) {
		c.count = max(1, n)
	}
}

// WithWavesWaveGradient sets the color ramp applied across each wave cycle.
//
// An empty gradient renders wave symbols unstyled.
func WithWavesWaveGradient(g tarang.Gradient) WavesOption {
	return func(c *wavesConfig) {
		c.waveGradient = g
		c.customWaveGradient = true
	}
}

// WithWavesGradient sets the diagonal color ramp applied to settled glyphs.
//
// An empty gradient renders settled glyphs unstyled.
func WithWavesGradient(g tarang.Gradient) WavesOption {
	return func(c *wavesConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE WavesConfig defaults.
const (
	wavesDefaultCount   = 7
	wavesWaveLength     = 2
	wavesWaveGradSteps  = 6
	wavesFinalGradSteps = 12
	wavesFinalFrames    = wavesFinalGradSteps + 1
	wavesFinalFrameDur  = 10
	wavesFinalTotal     = wavesFinalFrames * wavesFinalFrameDur
	wavesRowScale       = 2.0
)

var (
	wavesDefaultSymbols = [15]rune{
		'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█', '▇', '▆', '▅', '▄', '▃', '▂', '▁',
	}
	wavesDefaultWaveStops = [5]tarang.Color{
		tarang.MustHex("#f0ff65"),
		tarang.MustHex("#ffb102"),
		tarang.MustHex("#31a0d4"),
		tarang.MustHex("#ffb102"),
		tarang.MustHex("#f0ff65"),
	}
	wavesDefaultFinalStops = [3]tarang.Color{
		tarang.MustHex("#ffb102"),
		tarang.MustHex("#31a0d4"),
		tarang.MustHex("#f0ff65"),
	}
)

type waveRecipeEntry struct {
	sym   rune
	color tarang.Color
}

type waveGlyph struct {
	startTick   int
	finalColor  tarang.Color
	transColors [wavesFinalFrames]tarang.Color
}

// Waves ripples animated block waves outward in terminal-adjusted circles from
// the center of the text, easing each glyph through repeated wave cycles before
// transitioning into the diagonal final gradient.
func Waves(opts ...WavesOption) tarang.Effect {
	cfg := wavesConfig{
		count: wavesDefaultCount,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &waves{
		duration:           cfg.duration,
		count:              cfg.count,
		waveGradient:       cfg.waveGradient,
		customWaveGradient: cfg.customWaveGradient,
		gradient:           cfg.gradient,
		customGradient:     cfg.customGradient,
	}
}

type waves struct {
	duration           time.Duration
	count              int
	waveGradient       tarang.Gradient
	customWaveGradient bool
	gradient           tarang.Gradient
	customGradient     bool

	target          tarang.Target
	unstyled        bool
	waveUnstyled    bool
	waveTotalSteps  int
	totalTicks      int
	recipe          []waveRecipeEntry
	glyphs          []waveGlyph
	radiiScratch    []int
	uniqueScratch   []int
	spectrumScratch []tarang.Color
	waveSpecScratch []tarang.Color

	elapsed      time.Duration
	lastTick     int
	drawnInitial bool
	done         bool
}

// Init precomputes circular activation rings, the wave symbol/color recipe,
// and each glyph's settling transition gradient.
func (w *waves) Init(target tarang.Target, _ uint64) {
	w.target = target
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		w.glyphs = w.glyphs[:0]
		w.recipe = w.recipe[:0]
		w.waveTotalSteps = 0
		w.totalTicks = 0
		w.Reset()
		return
	}

	w.unstyled = w.customGradient && len(w.gradient.Stops) == 0
	w.waveUnstyled = w.customWaveGradient && len(w.waveGradient.Stops) == 0

	// Build wave color spectrum and cyclic symbol-color recipe matching TTE's
	// Scene.apply_gradient_to_symbols.
	var waveStops []tarang.Color
	if w.customWaveGradient {
		waveStops = w.waveGradient.Stops
	} else {
		waveStops = wavesDefaultWaveStops[:]
	}
	waveSteps := [1]int{wavesWaveGradSteps}
	w.waveSpecScratch = tteBuildSpectrum(w.waveSpecScratch, waveStops, waveSteps[:])
	w.buildRecipe(w.waveSpecScratch)
	w.waveTotalSteps = w.count * len(w.recipe) * wavesWaveLength

	// Build diagonal final gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if w.customGradient {
		finalStops = w.gradient.Stops
	} else {
		finalStops = wavesDefaultFinalStops[:]
	}
	finalSteps := [1]int{wavesFinalGradSteps}
	w.spectrumScratch = tteBuildSpectrum(w.spectrumScratch, finalStops, finalSteps[:])

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if ex := g.X + int(g.Width) - 1; ex > maxX {
			maxX = ex
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	centerX := float64(minX+maxX) / 2.0
	centerY := float64(minY+maxY) / 2.0
	diagSpan := (maxY-minY)*int(wavesRowScale) + (maxX - minX)

	// Group glyphs by terminal-adjusted circular rings from center to outside.
	w.radiiScratch = resizeInts(w.radiiScratch, n)
	w.uniqueScratch = resizeInts(w.uniqueScratch, n)
	for i, g := range target.Glyphs {
		r := int(math.Ceil(math.Hypot(
			float64(g.X)-centerX,
			(float64(g.Y)-centerY)*wavesRowScale,
		)))
		w.radiiScratch[i] = r
		w.uniqueScratch[i] = r
	}
	slices.Sort(w.uniqueScratch)
	w.uniqueScratch = slices.Compact(w.uniqueScratch)

	if cap(w.glyphs) < n {
		w.glyphs = make([]waveGlyph, n)
	} else {
		w.glyphs = w.glyphs[:n]
	}

	var waveEndColor tarang.Color
	if len(w.waveSpecScratch) > 0 {
		waveEndColor = w.waveSpecScratch[len(w.waveSpecScratch)-1]
	}

	var transTmp [wavesFinalFrames]tarang.Color
	transSteps := [1]int{wavesFinalGradSteps}
	maxStartTick := max(0, len(w.uniqueScratch)-1)

	for i, g := range target.Glyphs {
		rank, _ := slices.BinarySearch(w.uniqueScratch, w.radiiScratch[i])
		wg := &w.glyphs[i]
		wg.startTick = rank
		wg.finalColor = tarang.Color{}

		if !w.unstyled {
			frac := 0.0
			if diagSpan > 0 {
				frac = float64((maxY-g.Y)*int(wavesRowScale)+(g.X-minX)) / float64(diagSpan)
			}
			fc := tteSpectrumAt(w.spectrumScratch, frac)
			wg.finalColor = fc
			if waveEndColor.Set {
				pair := [2]tarang.Color{waveEndColor, fc}
				ramp := tteBuildSpectrum(transTmp[:0], pair[:], transSteps[:])
				copy(wg.transColors[:], ramp)
			} else {
				for k := range wg.transColors {
					wg.transColors[k] = fc
				}
			}
		} else {
			for k := range wg.transColors {
				wg.transColors[k] = tarang.Color{}
			}
		}
	}

	w.totalTicks = maxStartTick + w.waveTotalSteps + wavesFinalTotal
	w.Reset()
}

// buildRecipe mirrors TTE's Scene.apply_gradient_to_symbols cyclic distribution.
func (w *waves) buildRecipe(colors []tarang.Color) {
	w.recipe = w.recipe[:0]
	syms := wavesDefaultSymbols[:]
	if len(colors) == 0 {
		for _, sym := range syms {
			w.recipe = append(w.recipe, waveRecipeEntry{sym: sym})
		}
		return
	}

	if len(syms) >= len(colors) {
		repeatFactor := len(syms) / len(colors)
		overflowCount := len(syms) % len(colors)
		overflowUsed := false
		smallIdx := 0
		curRepeat := 0
		for _, sym := range syms {
			if curRepeat >= repeatFactor {
				if overflowCount > 0 {
					if overflowUsed {
						smallIdx++
						curRepeat = 0
						overflowUsed = false
					} else {
						overflowUsed = true
						overflowCount--
					}
				} else {
					smallIdx++
					curRepeat = 0
				}
			}
			curRepeat++
			w.recipe = append(w.recipe, waveRecipeEntry{sym: sym, color: colors[smallIdx]})
		}
		return
	}

	repeatFactor := len(colors) / len(syms)
	overflowCount := len(colors) % len(syms)
	overflowUsed := false
	smallIdx := 0
	curRepeat := 0
	for _, col := range colors {
		if curRepeat >= repeatFactor {
			if overflowCount > 0 {
				if overflowUsed {
					smallIdx++
					curRepeat = 0
					overflowUsed = false
				} else {
					overflowUsed = true
					overflowCount--
				}
			} else {
				smallIdx++
				curRepeat = 0
			}
		}
		curRepeat++
		w.recipe = append(w.recipe, waveRecipeEntry{sym: syms[smallIdx], color: col})
	}
}

// Reset rewinds the wave animation to tick 0 without reallocating.
func (w *waves) Reset() {
	w.elapsed = 0
	w.lastTick = -1
	w.drawnInitial = false
	w.done = len(w.glyphs) == 0
}

// Step advances the wave animation by dt and draws the current frame.
func (w *waves) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(w.glyphs) == 0 {
		if w.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		w.drawnInitial = true
		w.done = true
		return true, true
	}

	if w.done && w.drawnInitial {
		return false, true
	}

	if dt > 0 {
		w.elapsed += dt
	}

	targetTick := tteScaleTargetTick(w.elapsed, w.duration, w.totalTicks)
	lastValidTick := w.totalTicks - 1
	if targetTick > lastValidTick {
		targetTick = lastValidTick
	}

	if w.drawnInitial && targetTick <= w.lastTick {
		return false, w.done
	}

	w.drawnInitial = true
	w.lastTick = targetTick
	w.done = targetTick >= lastValidTick

	w.render(dst, targetTick)
	return true, w.done
}

func (w *waves) waveRecipeIndex(step int) int {
	total := w.waveTotalSteps
	denom := max(total-1, 1)
	ratio := float64(step) / float64(denom)
	eased := -(math.Cos(math.Pi*ratio) - 1.0) / 2.0
	finalStep := max(total-1, 0)
	frameIdx := int(math.RoundToEven(eased * float64(finalStep)))
	if frameIdx < 0 {
		frameIdx = 0
	} else if frameIdx > finalStep {
		frameIdx = finalStep
	}
	framePos := frameIdx / wavesWaveLength
	return framePos % len(w.recipe)
}

func (w *waves) render(dst *tarang.Frame, tick int) {
	dst.Clear(tarang.Style{})
	for i := range w.glyphs {
		wg := &w.glyphs[i]
		if tick < wg.startTick {
			continue
		}
		g := w.target.Glyphs[i]
		age := tick - wg.startTick
		if age < w.waveTotalSteps-1 {
			entry := w.recipe[w.waveRecipeIndex(age)]
			var st tarang.Style
			if !w.waveUnstyled {
				st.FG = entry.color
			}
			dst.SetRune(g.X, g.Y, entry.sym, st)
			continue
		}
		if age == w.waveTotalSteps-1 {
			// TTE completes wave_scn and immediately activates final_scn frame 0 on this tick.
			var st tarang.Style
			if !w.unstyled {
				st.FG = wg.transColors[0]
			}
			dst.SetGlyph(g.X, g.Y, g, st)
			continue
		}
		finalTick := age - w.waveTotalSteps
		if finalTick < wavesFinalTotal {
			var st tarang.Style
			if !w.unstyled {
				st.FG = wg.transColors[finalTick/wavesFinalFrameDur]
			}
			dst.SetGlyph(g.X, g.Y, g, st)
			continue
		}
		var st tarang.Style
		if !w.unstyled {
			st.FG = wg.finalColor
		}
		dst.SetGlyph(g.X, g.Y, g, st)
	}
}
