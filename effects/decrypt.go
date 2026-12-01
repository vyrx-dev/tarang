package effects

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/vyrx-dev/tarang"
)

// DecryptOption configures a [Decrypt] effect.
type DecryptOption func(*decryptConfig)

type decryptConfig struct {
	duration       time.Duration
	symbols        []rune
	rate           time.Duration
	gradient       tarang.Gradient
	customGradient bool
}

// WithDecryptDuration scales the typing and decryption phases to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithDecryptDuration(d time.Duration) DecryptOption {
	return func(c *decryptConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithDecryptSymbols sets the glyph pool used for scrambled ciphertext.
//
// An empty pool is ignored, keeping the default TTE symbol set.
func WithDecryptSymbols(symbols []rune) DecryptOption {
	return func(c *decryptConfig) {
		if len(symbols) > 0 {
			c.symbols = symbols
		}
	}
}

// WithDecryptRate sets how long each fast-decrypt ciphertext frame lasts.
//
// Non-positive rates are ignored, keeping the native 2-tick TTE cadence.
func WithDecryptRate(d time.Duration) DecryptOption {
	return func(c *decryptConfig) {
		if d > 0 {
			c.rate = d
		}
	}
}

// WithDecryptGradient sets the vertical color ramp applied to decrypted glyphs.
//
// An empty gradient renders glyphs unstyled.
func WithDecryptGradient(g tarang.Gradient) DecryptOption {
	return func(c *decryptConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE DecryptConfig defaults.
const (
	decryptTypingSpeed      = 2
	decryptTypingChance     = 75 // random.randint(0, 100) <= 75
	decryptTypingBlockDur   = 2
	decryptTypingFrames     = 5
	decryptFastFrames       = 80
	decryptDefaultFastDur   = 2
	decryptSlowMaxFrames    = 15
	decryptSlowLongChance   = 30 // random.randint(0, 100) <= 30
	decryptSlowLongMin      = 35
	decryptSlowLongSpan     = 25 // randrange(35, 60)
	decryptSlowShortMin     = 3
	decryptSlowShortSpan    = 3 // randrange(3, 6)
	decryptDiscoveredSteps  = 10
	decryptDiscoveredFrames = decryptDiscoveredSteps + 1
	decryptDiscoveredDur    = 5
	decryptFinalGradSteps   = 12
)

var (
	decryptTypingBlocks = [4]rune{'▉', '▓', '▒', '░'}
	decryptCipherColors = [3]tarang.Color{
		tarang.MustHex("#008000"),
		tarang.MustHex("#00cb00"),
		tarang.MustHex("#00ff00"),
	}
	decryptDefaultFinal   = [1]tarang.Color{tarang.MustHex("#eda000")}
	decryptWhite          = tarang.RGB(255, 255, 255)
	decryptDefaultSymbols = buildDecryptDefaultSymbols()
)

func buildDecryptDefaultSymbols() []rune {
	// Matches TTE DecryptIterator._DecryptChars:
	// keyboard: 33..126, blocks: 9608..9631, box_drawing: 9472..9598, misc: 174..451.
	syms := make([]rune, 0, (127-33)+(9632-9608)+(9599-9472)+(452-174))
	for r := rune(33); r < 127; r++ {
		syms = append(syms, r)
	}
	for r := rune(9608); r < 9632; r++ {
		syms = append(syms, r)
	}
	for r := rune(9472); r < 9599; r++ {
		syms = append(syms, r)
	}
	for r := rune(174); r < 452; r++ {
		syms = append(syms, r)
	}
	return syms
}

type decryptPhase uint8

const (
	decryptPhaseTyping decryptPhase = iota
	decryptPhaseDecrypting
)

type decryptScene uint8

const (
	decryptSceneNone decryptScene = iota
	decryptSceneTyping
	decryptSceneFast
	decryptSceneSlow
	decryptSceneDiscovered
	decryptSceneSettled
)

type decryptGlyph struct {
	x, y             int
	typingColors     [decryptTypingFrames]tarang.Color
	typingFinalSym   rune
	cipherColor      tarang.Color
	fastStart        int
	slowStart        int
	slowLen          int
	finalColor       tarang.Color
	discoveredColors [decryptDiscoveredFrames]tarang.Color

	// Mutable simulation state (rewound in Reset).
	visible    bool
	scene      decryptScene
	sceneFrame int
	sceneTicks int
	drawScene  decryptScene
	drawFrame  int
}

// Decrypt types encrypted ciphertext onto the screen, rapidly scrambles all
// symbols, decelerates per character, and flashes white into the final gradient.
func Decrypt(opts ...DecryptOption) tarang.Effect {
	cfg := decryptConfig{
		symbols: decryptDefaultSymbols,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &decrypt{
		duration:       cfg.duration,
		symbols:        cfg.symbols,
		rate:           cfg.rate,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type decrypt struct {
	duration       time.Duration
	symbols        []rune
	rate           time.Duration
	gradient       tarang.Gradient
	customGradient bool

	target         tarang.Target
	seed           uint64
	unstyled       bool
	fastFrameTicks int
	totalTicks     int // computed only when duration > 0

	glyphs          []decryptGlyph
	fastSyms        []rune
	slowSyms        []rune
	slowDurs        []uint8
	active          []int
	spectrumScratch []tarang.Color

	rngPCG *rand.PCG
	rng    *rand.Rand

	// Mutable simulation state (rewound in Reset).
	phase        decryptPhase
	typingHead   int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes typing, fast-decrypt, slow-decrypt, and discovered scenes
// for every glyph from seed.
func (d *decrypt) Init(target tarang.Target, seed uint64) {
	d.target = target
	d.seed = seed
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		d.glyphs = d.glyphs[:0]
		d.active = d.active[:0]
		d.totalTicks = 0
		d.Reset()
		return
	}

	d.unstyled = d.customGradient && len(d.gradient.Stops) == 0
	d.fastFrameTicks = decryptDefaultFastDur
	if d.rate > 0 {
		d.fastFrameTicks = max(1, int(math.Round(float64(d.rate)*tteTickRate/float64(time.Second))))
	}

	// Build vertical final gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if d.customGradient {
		finalStops = d.gradient.Stops
	} else {
		finalStops = decryptDefaultFinal[:]
	}
	finalSteps := [1]int{decryptFinalGradSteps}
	d.spectrumScratch = tteBuildSpectrum(d.spectrumScratch, finalStops, finalSteps[:])

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}
	rowSpan := maxY - minY

	if cap(d.glyphs) < n {
		d.glyphs = make([]decryptGlyph, n)
	} else {
		d.glyphs = d.glyphs[:n]
	}

	fastTotal := n * decryptFastFrames
	d.fastSyms = resizeRunes(d.fastSyms, fastTotal)
	d.slowSyms = d.slowSyms[:0]
	d.slowDurs = d.slowDurs[:0]

	initRNG := newRNG(seed)
	syms := d.symbols
	if len(syms) == 0 {
		syms = decryptDefaultSymbols
	}

	var discTmp [decryptDiscoveredFrames]tarang.Color
	discSteps := [1]int{decryptDiscoveredSteps}

	for i, g := range target.Glyphs {
		dg := &d.glyphs[i]
		*dg = decryptGlyph{
			x:         g.X,
			y:         g.Y,
			fastStart: i * decryptFastFrames,
		}

		// Final color and discovered white->final ramp.
		if !d.unstyled {
			frac := 0.0
			if rowSpan > 0 {
				// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
				frac = float64(maxY-g.Y) / float64(rowSpan)
			}
			fc := tteSpectrumAt(d.spectrumScratch, frac)
			dg.finalColor = fc
			pair := [2]tarang.Color{decryptWhite, fc}
			ramp := tteBuildSpectrum(discTmp[:0], pair[:], discSteps[:])
			copy(dg.discoveredColors[:], ramp)
		}

		// Typing scene: 4 block frames (dur 2) + 1 random encrypted symbol (dur 1).
		for k := range decryptTypingFrames {
			dg.typingColors[k] = decryptCipherColors[initRNG.IntN(len(decryptCipherColors))]
		}
		dg.typingFinalSym = syms[initRNG.IntN(len(syms))]

		// Cipher color shared across fast_decrypt and slow_decrypt.
		dg.cipherColor = decryptCipherColors[initRNG.IntN(len(decryptCipherColors))]

		// Fast decrypt: 80 random encrypted symbols.
		fastBase := dg.fastStart
		for k := range decryptFastFrames {
			d.fastSyms[fastBase+k] = syms[initRNG.IntN(len(syms))]
		}

		// Slow decrypt: 1..15 frames, 30% chance of 35..59 ticks else 3..5 ticks.
		slowCount := 1 + initRNG.IntN(decryptSlowMaxFrames)
		dg.slowStart = len(d.slowSyms)
		dg.slowLen = slowCount
		for range slowCount {
			d.slowSyms = append(d.slowSyms, syms[initRNG.IntN(len(syms))])
			var dur uint8
			if initRNG.IntN(101) <= decryptSlowLongChance {
				dur = uint8(decryptSlowLongMin + initRNG.IntN(decryptSlowLongSpan))
			} else {
				dur = uint8(decryptSlowShortMin + initRNG.IntN(decryptSlowShortSpan))
			}
			d.slowDurs = append(d.slowDurs, dur)
		}
	}

	if cap(d.active) < n {
		d.active = make([]int, 0, n)
	} else {
		d.active = d.active[:0]
	}

	if d.rng == nil {
		d.rngPCG = rand.NewPCG(0, 0)
		d.rng = rand.New(d.rngPCG)
	}

	d.totalTicks = 0
	if d.duration > 0 {
		d.Reset()
		const maxDryTicks = 20000
		for !d.done && d.tick < maxDryTicks {
			d.advanceTick()
		}
		d.totalTicks = d.tick
	}
	d.Reset()
}

// Reset rewinds the decryption simulation to frame 0 without reallocating.
func (d *decrypt) Reset() {
	if d.rngPCG != nil {
		d.rngPCG.Seed(d.seed^0x5555555555555555, d.seed^0x9e3779b97f4a7c15)
	}
	d.phase = decryptPhaseTyping
	d.typingHead = 0
	d.tick = 0
	d.elapsed = 0
	d.drawnInitial = false
	d.done = len(d.glyphs) == 0
	d.active = d.active[:0]

	for i := range d.glyphs {
		g := &d.glyphs[i]
		g.visible = false
		g.scene = decryptSceneNone
		g.sceneFrame = 0
		g.sceneTicks = 0
		g.drawScene = decryptSceneNone
		g.drawFrame = 0
	}
}

// Step advances the decryption simulation by dt and draws the current frame.
func (d *decrypt) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(d.glyphs) == 0 {
		if d.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		d.drawnInitial = true
		d.done = true
		return true, true
	}

	if d.done && d.drawnInitial {
		return false, true
	}

	if dt > 0 {
		d.elapsed += dt
	}

	targetTick := tteScaleTargetTick(d.elapsed, d.duration, d.totalTicks)

	if !d.drawnInitial {
		d.advanceTick()
		d.drawnInitial = true
		for d.tick <= targetTick && !d.done {
			d.advanceTick()
		}
		d.render(dst)
		return true, d.done
	}

	if targetTick < d.tick {
		return false, false
	}

	for d.tick <= targetTick && !d.done {
		d.advanceTick()
	}
	d.render(dst)
	return true, d.done
}

func (d *decrypt) advanceTick() {
	d.tick++

	if d.phase == decryptPhaseTyping {
		if d.typingHead < len(d.glyphs) || len(d.active) > 0 {
			if d.typingHead < len(d.glyphs) && d.rng.IntN(101) <= decryptTypingChance {
				for range decryptTypingSpeed {
					if d.typingHead >= len(d.glyphs) {
						break
					}
					idx := d.typingHead
					d.typingHead++
					g := &d.glyphs[idx]
					g.visible = true
					g.scene = decryptSceneTyping
					g.sceneFrame = 0
					g.sceneTicks = 0
					g.drawScene = decryptSceneTyping
					g.drawFrame = 0
					d.active = append(d.active, idx)
				}
			}

			kept := 0
			for _, idx := range d.active {
				g := &d.glyphs[idx]
				g.drawScene = decryptSceneTyping
				g.drawFrame = g.sceneFrame

				dur := decryptTypingBlockDur
				if g.sceneFrame == decryptTypingFrames-1 {
					dur = 1
				}
				g.sceneTicks++
				if g.sceneTicks >= dur {
					g.sceneTicks = 0
					g.sceneFrame++
					if g.sceneFrame >= decryptTypingFrames {
						g.scene = decryptSceneNone
						g.sceneFrame = 0
						continue
					}
				}
				d.active[kept] = idx
				kept++
			}
			d.active = d.active[:kept]
			return
		}

		// Transition immediately to decrypting phase on the same tick (matching TTE).
		d.phase = decryptPhaseDecrypting
		d.active = d.active[:0]
		for i := range d.glyphs {
			g := &d.glyphs[i]
			g.visible = true
			g.scene = decryptSceneFast
			g.sceneFrame = 0
			g.sceneTicks = 0
			g.drawScene = decryptSceneFast
			g.drawFrame = 0
			d.active = append(d.active, i)
		}
	}

	// Phase 2: fast_decrypt -> slow_decrypt -> discovered -> settled.
	kept := 0
	for _, idx := range d.active {
		g := &d.glyphs[idx]
		g.drawScene = g.scene
		g.drawFrame = g.sceneFrame

		var dur int
		switch g.scene {
		case decryptSceneFast:
			dur = d.fastFrameTicks
		case decryptSceneSlow:
			dur = int(d.slowDurs[g.slowStart+g.sceneFrame])
		case decryptSceneDiscovered:
			dur = decryptDiscoveredDur
		default:
			continue
		}

		g.sceneTicks++
		if g.sceneTicks >= dur {
			g.sceneTicks = 0
			g.sceneFrame++
			switch g.scene {
			case decryptSceneFast:
				if g.sceneFrame >= decryptFastFrames {
					g.scene = decryptSceneSlow
					g.sceneFrame = 0
					g.sceneTicks = 0
					g.drawScene = decryptSceneSlow
					g.drawFrame = 0
				}
			case decryptSceneSlow:
				if g.sceneFrame >= g.slowLen {
					g.scene = decryptSceneDiscovered
					g.sceneFrame = 0
					g.sceneTicks = 0
					g.drawScene = decryptSceneDiscovered
					g.drawFrame = 0
				}
			case decryptSceneDiscovered:
				if g.sceneFrame >= decryptDiscoveredFrames {
					g.scene = decryptSceneSettled
					g.sceneFrame = 0
					g.sceneTicks = 0
					g.drawScene = decryptSceneSettled
					g.drawFrame = 0
					continue
				}
			}
		}
		d.active[kept] = idx
		kept++
	}
	d.active = d.active[:kept]

	if len(d.active) == 0 {
		d.done = true
	}
}

func (d *decrypt) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range d.glyphs {
		dg := &d.glyphs[i]
		if !dg.visible {
			continue
		}
		switch dg.drawScene {
		case decryptSceneTyping:
			var sym rune
			if dg.drawFrame < len(decryptTypingBlocks) {
				sym = decryptTypingBlocks[dg.drawFrame]
			} else {
				sym = dg.typingFinalSym
			}
			var st tarang.Style
			if !d.unstyled {
				st.FG = dg.typingColors[dg.drawFrame]
			}
			dst.SetRune(dg.x, dg.y, sym, st)
		case decryptSceneFast:
			var st tarang.Style
			if !d.unstyled {
				st.FG = dg.cipherColor
			}
			dst.SetRune(dg.x, dg.y, d.fastSyms[dg.fastStart+dg.drawFrame], st)
		case decryptSceneSlow:
			var st tarang.Style
			if !d.unstyled {
				st.FG = dg.cipherColor
			}
			dst.SetRune(dg.x, dg.y, d.slowSyms[dg.slowStart+dg.drawFrame], st)
		case decryptSceneDiscovered:
			var st tarang.Style
			if !d.unstyled {
				st.FG = dg.discoveredColors[dg.drawFrame]
			}
			dst.SetGlyph(dg.x, dg.y, d.target.Glyphs[i], st)
		case decryptSceneSettled:
			var st tarang.Style
			if !d.unstyled {
				st.FG = dg.finalColor
			}
			dst.SetGlyph(dg.x, dg.y, d.target.Glyphs[i], st)
		}
	}
}
