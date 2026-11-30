# Tarang Effects

The `github.com/vyrx-dev/tarang/effects` package ships 38 built-in effects.
Every effect is deterministic for a given seed, settles on the exact target
text, and performs zero allocations per step after `Init`.

Names below are the Go constructors. The registry uses lowercase canonical
names (`"waves"`, `"typewriter"`, ...).

The **default gradient** is `#38bdf8 -> #818cf8 -> #f472b6` (cyan to indigo to
pink). Options marked with a default are optional; passing an invalid value
(such as a non-positive duration) keeps the default.

## Registry and Composition

```go
names := effects.Names()          // sorted copy of all 38 canonical names
fx, ok := effects.ByName("waves") // fresh default effect, false if unknown
```

```go
fx := tarang.Sequence(effects.Wipe(), effects.Waves())
fx  = tarang.Parallel(effects.Waves(), effects.ColorShift())
```

`Sequence` plays effects back-to-back, advancing with `dt = 0` when it switches
children so no frame is skipped. `Parallel` advances every child into its own
scratch frame and composites non-empty cells in argument order.

## Light and Sweeps

| Effect | Description | Options (default) |
|---|---|---|
| `Beams` | Sweeps staggered horizontal and vertical light beams across the text | `WithBeamsDuration(1400ms)`, `WithBeamsGradient(default)`, `WithBeamsColor(#ffffff)` |
| `ColorShift` | Moves a gradient wave across static glyphs | `WithColorShiftDuration(1500ms)`, `WithColorShiftLoop(false)`, `WithColorShiftDirection(LeftToRight)`, `WithColorShiftGradient(default)` |
| `Highlight` | Sweeps a specular band across text drawn in its final gradient | `WithHighlightDuration(1200ms)`, `WithHighlightGradient(default)`, `WithHighlightColor(#ffffff)`, `WithHighlightDirection(Diagonal)`, `WithHighlightWidth(0.22)` |
| `LaserEtch` | Etches glyphs row by row with a laser beam | `WithLaserEtchDuration(1600ms)`, `WithLaserEtchGradient(default)`, `WithLaserEtchBeamColor(#ff3366)` |
| `Spotlights` | Roams soft circular lights over dimmed text | `WithSpotlightsDuration(1800ms)`, `WithSpotlightsGradient(default)`, `WithSpotlightsCount(3)` |
| `Sweep` | Reveals text in two passes with a directional sweep | `WithSweepDuration(1400ms)`, `WithSweepGradient(default)`, `WithSweepDirection(LeftToRight)` |
| `Wipe` | Directional reveal with a gradient edge | `WithWipeDuration(800ms)`, `WithWipeDirection(LeftToRight)`, `WithWipeEase(ease.InOutQuad)`, `WithWipeGradient(default)` |

## Motion and Geometry

| Effect | Description | Options (default) |
|---|---|---|
| `Expand` | Grows glyphs outward from the canvas center | `WithExpandDuration(1100ms)`, `WithExpandEase(ease.OutCubic)`, `WithExpandGradient(default)` |
| `MiddleOut` | Expands glyphs from the canvas center in two phases | `WithMiddleOutDuration(1300ms)`, `WithMiddleOutEase(ease.InOutCubic)`, `WithMiddleOutGradient(default)`, `WithMiddleOutVertical(false)` |
| `OrbitingVolley` | Fires glyphs inward from four perimeter launchers | `WithOrbitingVolleyDuration(1800ms)`, `WithOrbitingVolleyGradient(default)`, `WithOrbitingVolleyLauncherColor(#f472b6)` |
| `Overflow` | Scrolls shuffled rows upward before settling the real rows | `WithOverflowDuration(1500ms)`, `WithOverflowGradient(default)`, `WithOverflowCycles(3)` |
| `Pour` | Slides glyphs in from outside the canvas in a serpentine sweep | `WithPourDuration(1400ms)`, `WithPourDirection(TopToBottom)`, `WithPourEase(ease.OutQuad)`, `WithPourGradient(default)` |
| `Rings` | Disperses glyphs into concentric rings that spin and release | `WithRingsDuration(1800ms)`, `WithRingsGradient(default)`, `WithRingsCount(3)` |
| `Slice` | Splits text in two halves and slides them together from opposite edges | `WithSliceDuration(1100ms)`, `WithSliceDirection(LeftToRight)`, `WithSliceEase(ease.OutCubic)`, `WithSliceGradient(default)` |
| `Slide` | Slides rows or columns from an edge into place | `WithSlideDuration(900ms)`, `WithSlideDirection(LeftToRight)`, `WithSlideEase(ease.OutCubic)`, `WithSlideStagger(40ms)`, `WithSlideGradient(default)` |
| `Spray` | Fires glyphs from a single edge nozzle along curved arcs | `WithSprayDuration(1300ms)`, `WithSprayGradient(default)`, `WithSprayEase(ease.OutCubic)`, `WithSprayDirection(LeftToRight)` |

## Retro and Text

| Effect | Description | Options (default) |
|---|---|---|
| `BinaryPath` | Sends 0/1 bit streams along Manhattan paths into each glyph | `WithBinaryPathDuration(1600ms)`, `WithBinaryPathGradient(default)`, `WithBinaryPathBitColor(#38bdf8)` |
| `Decrypt` | Scrambles glyphs randomly before locking the text | `WithDecryptDuration(1200ms)`, `WithDecryptSymbols(ASCII)`, `WithDecryptRate(45ms)`, `WithDecryptGradient(default)` |
| `ErrorCorrect` | Starts with glyph pairs swapped, then slides and flashes them home | `WithErrorCorrectDuration(1600ms)`, `WithErrorCorrectGradient(default)`, `WithErrorCorrectSwapRatio(0.35)`, `WithErrorCorrectErrorColor(#ef4444)`, `WithErrorCorrectFixedColor(#22c55e)` |
| `Print` | Types text line by line like a dot-matrix printer | `WithPrintDuration(1400ms)`, `WithPrintGradient(default)`, `WithPrintHead('█')` |
| `RandomSequence` | Reveals glyphs in a seeded random order | `WithRandomSequenceDuration(1100ms)`, `WithRandomSequenceGradient(default)`, `WithRandomSequenceHighlight(#ffffff)` |
| `Typewriter` | Reveals glyphs sequentially with an optional cursor | `WithTypewriterDuration(800ms)`, `WithTypewriterCursor('▌')`, `WithTypewriterGradient(default)` |
| `VHSTape` | Plays text back like an old tape with tracking glitches and snow | `WithVHSTapeDuration(1600ms)`, `WithVHSTapeGradient(default)`, `WithVHSTapeGlitchColor(#ff3366)` |

## Particles and Physics

| Effect | Description | Options (default) |
|---|---|---|
| `BouncyBalls` | Drops glyphs as bouncing balls that morph back on landing | `WithBouncyBallsDuration(1400ms)`, `WithBouncyBallsGradient(default)`, `WithBouncyBallsSymbol('●')` |
| `Bubbles` | Floats text in drifting bubble rings and pops them in turn | `WithBubblesDuration(1700ms)`, `WithBubblesGradient(default)`, `WithBubblesCount(4)` |
| `Crumble` | Dissolves text into dust, vacuums it upward, and streams it back | `WithCrumbleDuration(1800ms)`, `WithCrumbleGradient(default)` |
| `Fireworks` | Launches shells that burst near glyph clusters and settle them | `WithFireworksDuration(1800ms)`, `WithFireworksGradient(default)`, `WithFireworksShells(4)` |
| `Scattered` | Starts glyphs at seeded random cells and converges them home | `WithScatteredDuration(1300ms)`, `WithScatteredEase(ease.OutBack)`, `WithScatteredGradient(default)` |
| `Swarm` | Flies text in as small swarms that peel glyphs off | `WithSwarmDuration(1600ms)`, `WithSwarmGradient(default)`, `WithSwarmColor(#facc15)` |
| `Unstable` | Jitters glyphs, explodes them outward, then pulls them home | `WithUnstableDuration(1700ms)`, `WithUnstableGradient(default)`, `WithUnstableColor(#ff6b35)` |

## Organic and Weather

| Effect | Description | Options (default) |
|---|---|---|
| `Burn` | Ignites text from the bottom and cools glyphs back into place | `WithBurnDuration(1600ms)`, `WithBurnGradient(default)`, `WithBurnFlameGradient(#fffbeb -> #facc15 -> #f97316 -> #dc2626)` |
| `Rain` | Drops glyphs from the top edge into target cells | `WithRainDuration(1200ms)`, `WithRainEase(ease.OutQuad)`, `WithRainDropColor(#38bdf8)`, `WithRainGradient(default)` |
| `Smoke` | Expands a smoke front from a seeded origin, revealing glyphs | `WithSmokeDuration(1600ms)`, `WithSmokeGradient(default)`, `WithSmokeColor(#94a3b8)` |
| `Thunderstorm` | Dims text under rain, then strikes it with lightning | `WithThunderstormDuration(1800ms)`, `WithThunderstormGradient(default)`, `WithThunderstormBoltColor(#fef08a)`, `WithThunderstormRainColor(#60a5fa)` |
| `Waves` | Sinusoidal block-wave crest sweeps across the text | `WithWavesDuration(1200ms)`, `WithWavesCount(2)`, `WithWavesWaveGradient(#facc15 -> #38bdf8 -> #818cf8)`, `WithWavesGradient(default)` |

## Sci-Fi and Cosmic

| Effect | Description | Options (default) |
|---|---|---|
| `Blackhole` | Scatters text into stars, forms an event horizon, then explodes glyphs home | `WithBlackholeDuration(1900ms)`, `WithBlackholeGradient(default)`, `WithBlackholeStarColor(#fef08a)` |
| `Matrix` | Falling digital rain resolves into the target text | `WithMatrixDuration(1800ms)`, `WithMatrixGradient(default)`, `WithMatrixRainColor(#22c55e)`, `WithMatrixHeadColor(#ecfdf5)` |
| `SynthGrid` | Expands a synthwave wireframe grid that dissolves into text | `WithSynthGridDuration(1700ms)`, `WithSynthGridGradient(default)`, `WithSynthGridGridColor(#e879f9)` |

## Shared Types

Directions come from `effects.Direction`:

```go
effects.LeftToRight
effects.RightToLeft
effects.TopToBottom
effects.BottomToTop
effects.Diagonal
```

Easing functions come from `github.com/vyrx-dev/tarang/ease` and are accepted by
the options that end in `Ease`.
