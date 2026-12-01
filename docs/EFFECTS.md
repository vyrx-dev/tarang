# Effects catalog

The `effects` package ships 38 built-in effects. Preview them in the [live showcase](https://vyrx-dev.github.io/tarang/#showcase), then pick a constructor below. Every constructor takes typed options, so `effects.Wipe(effects.WithWipeDirection(effects.LeftToRight))` changes the direction of a wipe.

Thirty-seven effects run on native 60 FPS timelines ported from terminaltexteffects, so their length depends on the text, the canvas, and the seed. `Typewriter` is the exception: it reveals over a fixed 800 ms. Passing a positive duration option scales a finite effect to that fixed length instead (in looping `ColorShift`, it sets the length of one cycle and keeps running). Non-positive durations are ignored and keep the current setting. See [duration and easing](STYLING-AND-TIMING.md#duration-and-easing) for how timing interacts with the host loop. Each constructor links to its Go source for the exact signature and palette.

## Registry and Composition

`effects.Names()` returns a fresh sorted slice of the canonical lowercase names listed below. `effects.ByName(name)` trims surrounding whitespace, ignores case, and returns a fresh effect with defaults. It returns `nil, false` for unknown names. Use a constructor when you need typed options. See the [CLI banner recipe](EXAMPLES.md#animate-a-cli-banner) for a lookup example and [composition](EXAMPLES.md#chain-and-replay-effects) for `Sequence` and `Parallel`.

```go
name := "matrix"
fx, ok := effects.ByName(name)
if !ok {
	return fmt.Errorf("unknown effect %q", name)
}
```

## Light and Sweeps

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Beams`](../effects/beams.go) / `beams` | Sweeps staggered horizontal and vertical light beams across the text | Native 60 FPS | `WithBeamsDuration`, `WithBeamsGradient`, `WithBeamsColor` |
| [`ColorShift`](../effects/colorshift.go) / `colorshift` | Cycles a gradient through glyphs held in place | Native 60 FPS | `WithColorShiftDuration`, `WithColorShiftLoop`, `WithColorShiftDirection`, `WithColorShiftGradient` |
| [`Highlight`](../effects/highlight.go) / `highlight` | Sweeps a bright band across the settled text | Native 60 FPS | `WithHighlightDuration`, `WithHighlightGradient`, `WithHighlightColor`, `WithHighlightDirection`, `WithHighlightWidth` |
| [`LaserEtch`](../effects/laseretch.go) / `laseretch` | Etches glyphs in a recursive-backtracker order with a laser beam | Native 60 FPS | `WithLaserEtchDuration`, `WithLaserEtchGradient`, `WithLaserEtchBeamColor` |
| [`Spotlights`](../effects/spotlights.go) / `spotlights` | Roams soft circular lights over dimmed text | Native 60 FPS | `WithSpotlightsDuration`, `WithSpotlightsGradient`, `WithSpotlightsCount` |
| [`Sweep`](../effects/sweep.go) / `sweep` | Reveals text in two passes with a directional sweep | Native 60 FPS | `WithSweepDuration`, `WithSweepGradient`, `WithSweepDirection` |
| [`Wipe`](../effects/wipe.go) / `wipe` | Reveals groups of glyphs behind a directional bright edge | Native 60 FPS | `WithWipeDuration`, `WithWipeDirection`, `WithWipeEase`, `WithWipeGradient` |

- **Beams**. Final stops `#8A008A`, `#00D1FF`, and `#FFFFFF`. The beam ramp cycles `#FFFFFF`, `#00D1FF`, and `#8A008A`. `WithBeamsColor` replaces that ramp with one flash color.
- **ColorShift**. Seven rainbow stops: `#e81416`, `#ffa500`, `#faeb36`, `#79c314`, `#487de7`, `#4b369d`, `#70369d`. The gradient travels radially from the text center unless you set a direction. Finite mode runs three cycles and a final fade; in loop mode, a positive duration sets the length of one cycle and the effect keeps running.
- **Highlight**. Diagonal groups from bottom-left to top-right. The band is 8 gradient steps per half and eases with in-out-circ. By default each glyph brightens its own base color by 1.75; `WithHighlightColor` replaces that derived peak.
- **LaserEtch**. Beam ramps from `#FFFFFF` to `#376cff`. Sparks use `#FFFFFF`, `#ffe680`, `#ff7b00`, and `#1a0900`, while cooling glyphs run `#ffe680` to `#ff7b00`. Etched glyphs settle into the vertical `#8A008A`, `#00D1FF`, `#FFFFFF` ramp. The scene carries 2000 pooled spark particles.
- **Spotlights**. 3 lights by default. Stops are `#ab48ff`, `#e7b2b2`, and `#fffebd`; unlit text sits at 20% brightness. Counts below 1 clamp to 1.
- **Sweep**. First pass runs right-to-left, second pass runs back the other way. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`; sweep symbols are `█`, `▓`, `▒`, `░`.
- **Wipe**. Diagonal from top-left to bottom-right with in-out-circ. Stops are `#833ab4`, `#fd1d1d`, and `#fcb045`.

```go
fx := effects.Beams(
	effects.WithBeamsGradient(tarang.NewGradient(
		tarang.MustHex("#1e293b"),
		tarang.MustHex("#7dd3fc"),
	)),
	effects.WithBeamsDuration(1200*time.Millisecond),
)
```

```go
fx := effects.Wipe(
	effects.WithWipeDirection(effects.LeftToRight),
	effects.WithWipeEase(ease.InOutCubic),
	effects.WithWipeDuration(900*time.Millisecond),
)
```

## Motion and Geometry

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Expand`](../effects/expand.go) / `expand` | Moves glyphs outward from the canvas center | Native 60 FPS | `WithExpandDuration`, `WithExpandEase`, `WithExpandGradient` |
| [`MiddleOut`](../effects/middleout.go) / `middleout` | Expands glyphs from the canvas center in two phases | Native 60 FPS | `WithMiddleOutDuration`, `WithMiddleOutEase`, `WithMiddleOutGradient`, `WithMiddleOutVertical` |
| [`OrbitingVolley`](../effects/orbitingvolley.go) / `orbitingvolley` | Fires glyphs inward from four perimeter launchers | Native 60 FPS | `WithOrbitingVolleyDuration`, `WithOrbitingVolleyGradient`, `WithOrbitingVolleyLauncherColor` |
| [`Overflow`](../effects/overflow.go) / `overflow` | Scrolls shuffled rows upward before settling the real rows | Native 60 FPS | `WithOverflowDuration`, `WithOverflowGradient`, `WithOverflowCycles` |
| [`Pour`](../effects/pour.go) / `pour` | Slides glyphs in from outside the canvas in a serpentine sweep | Native 60 FPS | `WithPourDuration`, `WithPourDirection`, `WithPourEase`, `WithPourGradient` |
| [`Rings`](../effects/rings.go) / `rings` | Disperses glyphs into concentric rings that spin and dissolve | Native 60 FPS | `WithRingsDuration`, `WithRingsGradient`, `WithRingsCount` |
| [`Slice`](../effects/slice.go) / `slice` | Splits text in two halves and slides them together from opposite edges | Native 60 FPS | `WithSliceDuration`, `WithSliceDirection`, `WithSliceEase`, `WithSliceGradient` |
| [`Slide`](../effects/slide.go) / `slide` | Slides rows or columns from an edge into place | Native 60 FPS | `WithSlideDuration`, `WithSlideDirection`, `WithSlideEase`, `WithSlideStagger`, `WithSlideGradient` |
| [`Spray`](../effects/spray.go) / `spray` | Fires glyphs from a single edge nozzle into place | Native 60 FPS | `WithSprayDuration`, `WithSprayGradient`, `WithSprayEase`, `WithSprayDirection` |

- **Expand**. In-out-quart travel from the canvas center. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`.
- **MiddleOut**. Center row first, with `ease.InOutSine`. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`; glyphs start white. Set `WithMiddleOutVertical(true)` for center column first.
- **OrbitingVolley**. Four `█` launchers colored from the `#FFA15C` to `#44D492` ramp. Each launch fires about 3% of the glyphs, split across the launchers. `WithOrbitingVolleyLauncherColor` fixes one launcher color.
- **Overflow**. Unset cycles draw a seeded 2 to 4 passes; values below 1 clamp to 1. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`, with `#f2ebc0`, `#8dbfb3`, `#f2ebc0` row tints.
- **Pour**. Top edge with `ease.InQuad`; glyphs tint from white `#FFFFFF` into the `#8A008A`, `#00D1FF`, `#FFFFFF` ramp. `Diagonal` is a Tarang-only direction that pours in from the top-left corner.
- **Rings**. Unset count keeps the geometry-driven ring count, spaced by 10% of the smaller canvas side. Stops are `#ab48ff`, `#e7b2b2`, and `#fffebd`; values below 1 clamp to 1.
- **Slice**. Vertical split from top to bottom with in-out-expo. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`.
- **Slide**. Left to right, `ease.InOutQuad`, and a two-frame stagger. Stops are `#833ab4`, `#fd1d1d`, and `#fcb045`. Stagger is rounded to whole 60 FPS frames; zero starts every group at once.
- **Spray**. Right edge with out-expo. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`. `Diagonal` places the nozzle at the top-left corner.

```go
fx := effects.Pour(
	effects.WithPourDirection(effects.LeftToRight),
	effects.WithPourEase(ease.OutCubic),
)
```

```go
fx := effects.Slide(
	effects.WithSlideDirection(effects.BottomToTop),
	effects.WithSlideStagger(40*time.Millisecond),
)
```

## Retro and Text

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`BinaryPath`](../effects/binarypath.go) / `binarypath` | Sends 0/1 bit streams along Manhattan paths into each glyph | Native 60 FPS | `WithBinaryPathDuration`, `WithBinaryPathGradient`, `WithBinaryPathBitColor` |
| [`Decrypt`](../effects/decrypt.go) / `decrypt` | Scrambles glyphs randomly before locking the text | Native 60 FPS | `WithDecryptDuration`, `WithDecryptSymbols`, `WithDecryptRate`, `WithDecryptGradient` |
| [`ErrorCorrect`](../effects/errorcorrect.go) / `errorcorrect` | Animates swapped glyph pairs back to their correct positions | Native 60 FPS | `WithErrorCorrectDuration`, `WithErrorCorrectGradient`, `WithErrorCorrectSwapRatio`, `WithErrorCorrectErrorColor`, `WithErrorCorrectFixedColor` |
| [`Print`](../effects/print.go) / `print` | Types text line by line like a dot-matrix printer | Native 60 FPS | `WithPrintDuration`, `WithPrintGradient`, `WithPrintHead` |
| [`RandomSequence`](../effects/randomsequence.go) / `randomsequence` | Reveals glyphs in a seeded random order | Native 60 FPS | `WithRandomSequenceDuration`, `WithRandomSequenceGradient`, `WithRandomSequenceHighlight` |
| [`Typewriter`](../effects/typewriter.go) / `typewriter` | Reveals glyphs sequentially with an optional cursor | 800 ms | `WithTypewriterDuration`, `WithTypewriterCursor`, `WithTypewriterGradient` |
| [`VHSTape`](../effects/vhstape.go) / `vhstape` | Plays text back like an old tape with tracking glitches and snow | Native 60 FPS | `WithVHSTapeDuration`, `WithVHSTapeGradient`, `WithVHSTapeGlitchColor` |

- **BinaryPath**. Bit streams use four seeded greens: `#044E29`, `#157e38`, `#45bf55`, `#95ed87`. `WithBinaryPathBitColor` replaces them with one color. Arrived glyphs settle into `#00d500` to `#007500` radially from the text.
- **Decrypt**. Ciphertext pool runs printable ASCII, block elements, box drawing, and Latin-1 symbols. Cipher colors are `#008000`, `#00cb00`, `#00ff00`; decrypted glyphs settle into `#eda000`. Fast frames last 2 ticks unless `WithDecryptRate` sets another cadence. An empty symbol slice is ignored.
- **ErrorCorrect**. Swap ratio 0.1, clamped to [0.05, 1]; NaN keeps 0.1. Error color is `#e74c3c`, landing flash `#45bf55`, and the final ramp is `#8A008A`, `#00D1FF`, `#FFFFFF`.
- **Print**. Block print head `█`. Stops are `#02b8bd`, `#c1f0e3`, and `#00ffa0`. A zero rune hides the head.
- **RandomSequence**. Glyphs fade in from `#000000` across eight gradient steps held for eight ticks each. Stops are `#8A008A`, `#00D1FF`, and `#FFFFFF`.
- **Typewriter**. 800 ms reveal, bar cursor `▌`, and the cyan-to-pink `#38bdf8`, `#818cf8`, `#f472b6` ramp. Pass rune zero to hide the cursor.
- **VHSTape**. Playback runs 600 glitch frames, then noise and redraw. Settled stops are `#ab48ff`, `#e7b2b2`, and `#fffebd`. Glitch lines cycle white, red, green, blue, and white; snow uses `#`, `*`, `.`, and `:`. `WithVHSTapeGlitchColor` replaces the glitch ramps with one color when the color is set.

```go
fx := effects.Typewriter(
	effects.WithTypewriterDuration(450*time.Millisecond),
	effects.WithTypewriterCursor('_'),
)
```

```go
fx := effects.Decrypt(
	effects.WithDecryptSymbols([]rune("01")),
	effects.WithDecryptRate(80*time.Millisecond),
)
```

## Particles and Physics

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`BouncyBalls`](../effects/bouncyballs.go) / `bouncyballs` | Drops glyphs as bouncing balls that morph back on landing | Native 60 FPS | `WithBouncyBallsDuration`, `WithBouncyBallsGradient`, `WithBouncyBallsSymbol` |
| [`Bubbles`](../effects/bubbles.go) / `bubbles` | Floats groups of glyphs inside bubbles that pop and release them | Native 60 FPS | `WithBubblesDuration`, `WithBubblesGradient`, `WithBubblesCount` |
| [`Crumble`](../effects/crumble.go) / `crumble` | Dissolves text into dust, vacuums it upward, and streams it back | Native 60 FPS | `WithCrumbleDuration`, `WithCrumbleGradient` |
| [`Fireworks`](../effects/fireworks.go) / `fireworks` | Bursts shells over the canvas and drops glyphs into place | Native 60 FPS | `WithFireworksDuration`, `WithFireworksGradient`, `WithFireworksShells` |
| [`Scattered`](../effects/scattered.go) / `scattered` | Starts glyphs at seeded random cells and glides them home | Native 60 FPS | `WithScatteredDuration`, `WithScatteredEase`, `WithScatteredGradient` |
| [`Swarm`](../effects/swarm.go) / `swarm` | Flies text in as small swarms that peel glyphs off | Native 60 FPS | `WithSwarmDuration`, `WithSwarmGradient`, `WithSwarmColor` |
| [`Unstable`](../effects/unstable.go) / `unstable` | Jitters glyphs, explodes them outward, then pulls them home | Native 60 FPS | `WithUnstableDuration`, `WithUnstableGradient`, `WithUnstableColor` |

- **BouncyBalls**. Seeded ball symbols `*`, `o`, `O`, `0`, and `.`, drawn from `#d1f4a5`, `#96e2a4`, and `#5acda9`. Balls settle into `#f8ffae` to `#43c6ac`. A zero rune keeps the seeded symbols.
- **Bubbles**. Unset count draws seeded group sizes from 5 to 20 glyphs. Bubble colors are `#d33aff`, `#7395c4`, `#43c2a7`, and `#02ff7f`, popping white. Settled text uses `#d33aff` to `#02ff7f`. Values below 1 clamp to 1.
- **Crumble**. Dust symbols `*`, `.`, and `,`. The text reforms into `#5CE1FF` to `#FF8C00`.
- **Fireworks**. Unset shells group about 5% of glyphs each, with at least one glyph per shell. Shell colors are `#88F7E2`, `#44D492`, `#F5EB67`, `#FFA15C`, and `#FA233E`; the text settles into `#8A008A`, `#00D1FF`, `#FFFFFF`. Values below 1 clamp to 1.
- **Scattered**. In-out-back travel. Stops are `#ff9048`, `#ab9dff`, and `#bdffea`.
- **Swarm**. Swarms cover about 10% of the glyphs each across 2 to 4 areas. Glyphs land in `#31b900` to `#f0ff65` and flash `#f2ea79` while riding.
- **Unstable**. Glyphs heat toward `#ff9200` through 150 rumble frames, then cool into `#8A008A`, `#00D1FF`, `#FFFFFF`. An unset `WithUnstableColor` keeps every phase on the final ramp.

```go
fx := effects.BouncyBalls(effects.WithBouncyBallsSymbol('+'))
```

```go
fx := effects.Bubbles(effects.WithBubblesCount(6))
```

## Organic and Weather

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Burn`](../effects/burn.go) / `burn` | Ignites glyphs and cools them into the final text | Native 60 FPS | `WithBurnDuration`, `WithBurnGradient`, `WithBurnFlameGradient` |
| [`Rain`](../effects/rain.go) / `rain` | Drops symbols from the top and fades them into target glyphs | Native 60 FPS | `WithRainDuration`, `WithRainEase`, `WithRainDropColor`, `WithRainGradient` |
| [`Smoke`](../effects/smoke.go) / `smoke` | Expands a smoke front from a seeded origin, revealing glyphs | Native 60 FPS | `WithSmokeDuration`, `WithSmokeGradient`, `WithSmokeColor` |
| [`Thunderstorm`](../effects/thunderstorm.go) / `thunderstorm` | Dims text under rain, then strikes it with lightning | Native 60 FPS | `WithThunderstormDuration`, `WithThunderstormGradient`, `WithThunderstormBoltColor`, `WithThunderstormRainColor` |
| [`Waves`](../effects/waves.go) / `waves` | Ripples block-symbol waves outward from the center | Native 60 FPS | `WithWavesDuration`, `WithWavesCount`, `WithWavesWaveGradient`, `WithWavesGradient` |

- **Burn**. Flame ramp `#ffffff`, `#fff75d`, `#fe650d`, `#8A003C`, `#510100`; glyphs start `#837373` and cool into `#00c3ff` to `#ffff1c`. Smoke runs `#504F4F` to `#C7C7C7`.
- **Rain**. Quartic ease-in fall with symbols `o`, `.`, `,`, `*`, and `|`. Drops use eight seeded blues from `#00315C` to `#E3EFFC`; text settles into `#488bff`, `#b2e7de`, `#57eaf7`.
- **Smoke**. Starts `#7a7a7a` and settles into `#8a008a`, `#00d1ff`, `#ffffff`. Density ramp is `░`, `▒`, `▓`, `▒`, `░`. Passing an unset color to `WithSmokeColor` clears the initial text tint while smoke glyphs keep their computed color ramp.
- **Thunderstorm**. A 12 second storm with bolt `#68a3e8`, rain `#aaaaff`, glow `#ef5411`, and sparks `#ff4d00`. Text settles into `#8a008a`, `#00d1ff`, `#ffffff`.
- **Waves**. 7 wave cycles per glyph. Wave ramp is `#f0ff65`, `#ffb102`, `#31a0d4`, `#ffb102`, `#f0ff65`; final stops are `#ffb102`, `#31a0d4`, `#f0ff65`. Counts below 1 clamp to 1.

```go
fx := effects.Rain(effects.WithRainEase(ease.InQuad))
```

```go
fx := effects.Thunderstorm(
	effects.WithThunderstormBoltColor(tarang.MustHex("#f0abfc")),
	effects.WithThunderstormRainColor(tarang.MustHex("#67e8f9")),
)
```

## Sci-Fi and Cosmic

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Blackhole`](../effects/blackhole.go) / `blackhole` | Draws stars to an event horizon, then bursts them into text | Native 60 FPS | `WithBlackholeDuration`, `WithBlackholeGradient`, `WithBlackholeStarColor` |
| [`Matrix`](../effects/matrix.go) / `matrix` | Falling digital rain resolves into the target text | Native 60 FPS | `WithMatrixDuration`, `WithMatrixGradient`, `WithMatrixRainColor`, `WithMatrixHeadColor` |
| [`SynthGrid`](../effects/synthgrid.go) / `synthgrid` | Expands a synthwave wireframe grid that dissolves into text | Native 60 FPS | `WithSynthGridDuration`, `WithSynthGridGradient`, `WithSynthGridGridColor` |

- **Blackhole**. The initial starfield draws from `#4a4a4d` through `#ffffff`, with a `#ffffff` event horizon border. The collapsed point and explosion cycle `#ffcc0d`, `#ff7326`, `#ff194d`, `#bf2669`, `#702a8c`, and `#049dbf`, then glyphs burst into `#8a008a`, `#00d1ff`, `#ffffff`. An unset star color renders the starfield and border unstyled.
- **Matrix**. A 15 second native rain phase precedes fill and resolve. Rain ramps `#92be92` to `#185318` with head `#dbffdb`; resolved text settles `#92be92` to `#336b33`.
- **SynthGrid**. The wireframe grid draws `─` and `│` across `#cc00cc` to `#ffffff`; the text reveal randomly samples `░`, `▒`, and `▓` before settling into `#8a008a`, `#00d1ff`, `#ffffff`.

```go
fx := effects.Matrix(
	effects.WithMatrixHeadColor(tarang.MustHex("#ffffff")),
	effects.WithMatrixRainColor(tarang.MustHex("#00ff88")),
)
```

```go
fx := effects.SynthGrid(effects.WithSynthGridGridColor(tarang.MustHex("#22d3ee")))
```

## Shared Types

`effects.Direction` has five constants. `LeftToRight`, `RightToLeft`, `TopToBottom`, and `BottomToTop` describe the axis and orientation. `Diagonal` selects diagonal grouping or travel. The exact path depends on the effect. For example, on `Pour` the direction selects the entry edge, while on `Slice` it selects the split axis.

Options ending in `Ease` accept an `ease.Func`. Options ending in `Gradient` accept a `tarang.Gradient`. Empty gradients have effect-specific behavior, so use the player's color profile when you want to disable colors across all effects.
