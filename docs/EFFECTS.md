# Effects catalog

The `effects` package provides 38 built-in effects. Preview them in the [live showcase](https://vyrx-dev.github.io/tarang/#showcase), then pick a constructor below. Each constructor accepts its own typed options. For example, `effects.Wipe(effects.WithWipeDirection(effects.LeftToRight))` changes the direction of a wipe.

The default timing column distinguishes fixed durations from native timelines. Native timing depends on the effect and often on the input. Non-positive duration options leave the current setting intact. See [duration and easing](STYLING-AND-TIMING.md#duration-and-easing) for how timing interacts with the host loop. Each constructor links to its Go source for the exact signature and palette.

## Registry and Composition

`effects.Names()` returns a fresh sorted slice of the canonical lowercase names listed below. `effects.ByName(name)` trims surrounding whitespace, ignores case, and returns a fresh effect with defaults. It returns `nil, false` for unknown names. Use a constructor when you need typed options. See the [CLI banner recipe](EXAMPLES.md#animate-a-cli-banner) for a lookup example and [composition](EXAMPLES.md#chain-and-replay-effects) for `Sequence` and `Parallel`.

## Light and Sweeps

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Beams`](../effects/beams.go) / `beams` | Sweeps staggered horizontal and vertical light beams across the text | Native 60 FPS | `WithBeamsDuration`, `WithBeamsGradient`, `WithBeamsColor` |
| [`ColorShift`](../effects/colorshift.go) / `colorshift` | Cycles a gradient through glyphs held in place | Native 60 FPS | `WithColorShiftDuration`, `WithColorShiftLoop`, `WithColorShiftDirection`, `WithColorShiftGradient` |
| [`Highlight`](../effects/highlight.go) / `highlight` | Sweeps a bright band across the settled text | Native 60 FPS | `WithHighlightDuration`, `WithHighlightGradient`, `WithHighlightColor`, `WithHighlightDirection`, `WithHighlightWidth` |
| [`LaserEtch`](../effects/laseretch.go) / `laseretch` | Etches glyphs row by row with a laser beam | 1600 ms | `WithLaserEtchDuration`, `WithLaserEtchGradient`, `WithLaserEtchBeamColor` |
| [`Spotlights`](../effects/spotlights.go) / `spotlights` | Roams soft circular lights over dimmed text | Native 60 FPS | `WithSpotlightsDuration`, `WithSpotlightsGradient`, `WithSpotlightsCount` |
| [`Sweep`](../effects/sweep.go) / `sweep` | Reveals text in two passes with a directional sweep | Native 60 FPS | `WithSweepDuration`, `WithSweepGradient`, `WithSweepDirection` |
| [`Wipe`](../effects/wipe.go) / `wipe` | Reveals groups of glyphs in a directional sweep | Native 60 FPS | `WithWipeDuration`, `WithWipeDirection`, `WithWipeEase`, `WithWipeGradient` |

- **ColorShift**. Finite and radial by default. Enable looping explicitly. In loop mode, a positive duration sets the cycle length.
- **Highlight**. Diagonal. Width is 8 steps per half-band. Peak brightness is derived from each base color.
- **LaserEtch**. Red-pink beam (`#ff3366`).
- **Spotlights**. 3 lights.
- **Sweep**. First sweep starts at the right.
- **Wipe**. Diagonal with circular ease-in-out.

## Motion and Geometry

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Expand`](../effects/expand.go) / `expand` | Moves glyphs outward from the canvas center | Native 60 FPS | `WithExpandDuration`, `WithExpandEase`, `WithExpandGradient` |
| [`MiddleOut`](../effects/middleout.go) / `middleout` | Expands glyphs from the canvas center in two phases | Native 60 FPS | `WithMiddleOutDuration`, `WithMiddleOutEase`, `WithMiddleOutGradient`, `WithMiddleOutVertical` |
| [`OrbitingVolley`](../effects/orbitingvolley.go) / `orbitingvolley` | Fires glyphs inward from four perimeter launchers | 1800 ms | `WithOrbitingVolleyDuration`, `WithOrbitingVolleyGradient`, `WithOrbitingVolleyLauncherColor` |
| [`Overflow`](../effects/overflow.go) / `overflow` | Scrolls shuffled rows upward before settling the real rows | 1500 ms | `WithOverflowDuration`, `WithOverflowGradient`, `WithOverflowCycles` |
| [`Pour`](../effects/pour.go) / `pour` | Slides glyphs in from outside the canvas in a serpentine sweep | Native 60 FPS | `WithPourDuration`, `WithPourDirection`, `WithPourEase`, `WithPourGradient` |
| [`Rings`](../effects/rings.go) / `rings` | Disperses glyphs into concentric rings that spin and release | 1800 ms | `WithRingsDuration`, `WithRingsGradient`, `WithRingsCount` |
| [`Slice`](../effects/slice.go) / `slice` | Splits text in two halves and slides them together from opposite edges | Native 60 FPS | `WithSliceDuration`, `WithSliceDirection`, `WithSliceEase`, `WithSliceGradient` |
| [`Slide`](../effects/slide.go) / `slide` | Slides rows or columns from an edge into place | Native 60 FPS | `WithSlideDuration`, `WithSlideDirection`, `WithSlideEase`, `WithSlideStagger`, `WithSlideGradient` |
| [`Spray`](../effects/spray.go) / `spray` | Fires glyphs from a single edge nozzle along curved arcs | Native 60 FPS | `WithSprayDuration`, `WithSprayGradient`, `WithSprayEase`, `WithSprayDirection` |

- **Expand**. Quartic ease-in-out.
- **MiddleOut**. Center row first, with `ease.InOutSine`. Use `WithMiddleOutVertical(true)` for column first.
- **OrbitingVolley**. Pink launcher (`#f472b6`).
- **Overflow**. 3 overflow passes.
- **Pour**. Top edge with `ease.InQuad`.
- **Rings**. 3 rings.
- **Slice**. Vertical direction with exponential ease-in-out.
- **Slide**. Left to right, `ease.InOutQuad`, and a two-tick stagger.
- **Spray**. Right edge with exponential ease-out.

## Retro and Text

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`BinaryPath`](../effects/binarypath.go) / `binarypath` | Sends 0/1 bit streams along Manhattan paths into each glyph | 1600 ms | `WithBinaryPathDuration`, `WithBinaryPathGradient`, `WithBinaryPathBitColor` |
| [`Decrypt`](../effects/decrypt.go) / `decrypt` | Scrambles glyphs randomly before locking the text | Native 60 FPS | `WithDecryptDuration`, `WithDecryptSymbols`, `WithDecryptRate`, `WithDecryptGradient` |
| [`ErrorCorrect`](../effects/errorcorrect.go) / `errorcorrect` | Animates swapped glyph pairs back to their correct positions | Native 60 FPS | `WithErrorCorrectDuration`, `WithErrorCorrectGradient`, `WithErrorCorrectSwapRatio`, `WithErrorCorrectErrorColor`, `WithErrorCorrectFixedColor` |
| [`Print`](../effects/print.go) / `print` | Types text line by line like a dot-matrix printer | Native 60 FPS | `WithPrintDuration`, `WithPrintGradient`, `WithPrintHead` |
| [`RandomSequence`](../effects/randomsequence.go) / `randomsequence` | Reveals glyphs in a seeded random order | Native 60 FPS | `WithRandomSequenceDuration`, `WithRandomSequenceGradient`, `WithRandomSequenceHighlight` |
| [`Typewriter`](../effects/typewriter.go) / `typewriter` | Reveals glyphs sequentially with an optional cursor | 800 ms | `WithTypewriterDuration`, `WithTypewriterCursor`, `WithTypewriterGradient` |
| [`VHSTape`](../effects/vhstape.go) / `vhstape` | Plays text back like an old tape with tracking glitches and snow | 1600 ms | `WithVHSTapeDuration`, `WithVHSTapeGradient`, `WithVHSTapeGlitchColor` |

- **BinaryPath**. Cyan bits (`#38bdf8`).
- **Decrypt**. Mixed ciphertext pool with a two-tick fast cadence.
- **ErrorCorrect**. Swap ratio 0.1, clamped to [0.05, 1].
- **Print**. Block print head (`█`).
- **RandomSequence**. Fades in from black.
- **Typewriter**. Bar cursor (`▌`). Pass rune zero to hide it.
- **VHSTape**. Red glitch tint (`#ff3366`).

## Particles and Physics

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`BouncyBalls`](../effects/bouncyballs.go) / `bouncyballs` | Drops glyphs as bouncing balls that morph back on landing | Native 60 FPS | `WithBouncyBallsDuration`, `WithBouncyBallsGradient`, `WithBouncyBallsSymbol` |
| [`Bubbles`](../effects/bubbles.go) / `bubbles` | Floats groups of glyphs inside bubbles that pop and release them | Native 60 FPS | `WithBubblesDuration`, `WithBubblesGradient`, `WithBubblesCount` |
| [`Crumble`](../effects/crumble.go) / `crumble` | Dissolves text into dust, vacuums it upward, and streams it back | Native 60 FPS | `WithCrumbleDuration`, `WithCrumbleGradient` |
| [`Fireworks`](../effects/fireworks.go) / `fireworks` | Bursts shells over the canvas and drops glyphs into place | Native 60 FPS | `WithFireworksDuration`, `WithFireworksGradient`, `WithFireworksShells` |
| [`Scattered`](../effects/scattered.go) / `scattered` | Starts glyphs at seeded random cells and converges them home | Native 60 FPS | `WithScatteredDuration`, `WithScatteredEase`, `WithScatteredGradient` |
| [`Swarm`](../effects/swarm.go) / `swarm` | Flies text in as small swarms that peel glyphs off | 1600 ms | `WithSwarmDuration`, `WithSwarmGradient`, `WithSwarmColor` |
| [`Unstable`](../effects/unstable.go) / `unstable` | Jitters glyphs, explodes them outward, then pulls them home | 1700 ms | `WithUnstableDuration`, `WithUnstableGradient`, `WithUnstableColor` |

- **BouncyBalls**. Seeded choice of ball symbols.
- **Bubbles**. Seeded group sizes from 5 to 20 glyphs, with a shorter final group when needed.
- **Fireworks**. Shells group about 5% of glyphs each, with at least one glyph per shell.
- **Scattered**. Back ease-in-out.
- **Swarm**. Yellow swarm (`#facc15`).
- **Unstable**. Orange heat tint (`#ff6b35`).

## Organic and Weather

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Burn`](../effects/burn.go) / `burn` | Ignites glyphs and cools them into the final text | Native 60 FPS | `WithBurnDuration`, `WithBurnGradient`, `WithBurnFlameGradient` |
| [`Rain`](../effects/rain.go) / `rain` | Drops symbols from the top and fades them into target glyphs | Native 60 FPS | `WithRainDuration`, `WithRainEase`, `WithRainDropColor`, `WithRainGradient` |
| [`Smoke`](../effects/smoke.go) / `smoke` | Expands a smoke front from a seeded origin, revealing glyphs | 1600 ms | `WithSmokeDuration`, `WithSmokeGradient`, `WithSmokeColor` |
| [`Thunderstorm`](../effects/thunderstorm.go) / `thunderstorm` | Dims text under rain, then strikes it with lightning | 1800 ms | `WithThunderstormDuration`, `WithThunderstormGradient`, `WithThunderstormBoltColor`, `WithThunderstormRainColor` |
| [`Waves`](../effects/waves.go) / `waves` | Ripples block-symbol waves outward from the center | Native 60 FPS | `WithWavesDuration`, `WithWavesCount`, `WithWavesWaveGradient`, `WithWavesGradient` |

- **Rain**. Quartic ease-in and a seeded blue drop palette.
- **Smoke**. Blue-gray smoke (`#94a3b8`).
- **Thunderstorm**. Pale yellow bolt (`#fef08a`) and blue rain (`#60a5fa`).
- **Waves**. 7 cycles per glyph.

## Sci-Fi and Cosmic

| Constructor / registry name | What it does | Default timing | Options |
| --- | --- | --- | --- |
| [`Blackhole`](../effects/blackhole.go) / `blackhole` | Draws stars to an event horizon, then bursts them into text | Native 60 FPS | `WithBlackholeDuration`, `WithBlackholeGradient`, `WithBlackholeStarColor` |
| [`Matrix`](../effects/matrix.go) / `matrix` | Falling digital rain resolves into the target text | Native 60 FPS | `WithMatrixDuration`, `WithMatrixGradient`, `WithMatrixRainColor`, `WithMatrixHeadColor` |
| [`SynthGrid`](../effects/synthgrid.go) / `synthgrid` | Expands a synthwave wireframe grid that dissolves into text | 1700 ms | `WithSynthGridDuration`, `WithSynthGridGradient`, `WithSynthGridGridColor` |

- **Blackhole**. White event horizon border.
- **Matrix**. 15-second native rain phase before fill and resolve.
- **SynthGrid**. Pink wireframe (`#e879f9`).

## Shared Types

`effects.Direction` has five constants. `LeftToRight`, `RightToLeft`, `TopToBottom`, and `BottomToTop` describe the axis and orientation. `Diagonal` selects diagonal grouping or travel. The exact path depends on the effect. For example, on `Pour` the direction selects the entry edge, while on `Slice` it selects the split axis.

Options ending in `Ease` accept an `ease.Func`. Options ending in `Gradient` accept a `tarang.Gradient`. Empty gradients have effect-specific behavior, so use the player's color profile when you want to disable colors across all effects.
