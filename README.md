# Tarang

Tarang is a Go library for animating text inside terminal user interfaces. It keeps animation state in a reusable cell grid and renders either an ANSI string or individual cells, so Bubble Tea, Lip Gloss, `tcell`, `tview`, and plain stdio hosts can drive it with their own clock.

Requires Go 1.26 or newer.

## Install

```sh
go get github.com/vyrx-dev/tarang
```

The Bubble Tea v2 adapter is a separate module. It requires `charm.land/bubbletea/v2`.

```sh
go get github.com/vyrx-dev/tarang/adapters/bubbletea
```

## Standalone

```go
package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func main() {
	p := tarang.New("amit", effects.Waves(), tarang.FromEnv())
	for !p.Done() {
		p.Advance(33 * time.Millisecond)
		fmt.Printf("\r%s", p.View())
		time.Sleep(33 * time.Millisecond)
	}
}
```

The host owns the clock. Call `Advance` with elapsed time, then render with `View`, `AppendANSI`, or `WriteANSI`. `Advance` and `View` return immediately when the animation is paused, finished, or idle.

## Bubble Tea v2

```go
type app struct{ banner bttarang.Model }

func newApp() app {
	return app{banner: bttarang.New("amit", effects.Slide(), bttarang.WithAutoEnv())}
}

func (a app) Init() tea.Cmd { return a.banner.Init() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	a.banner, cmd = a.banner.Update(msg)
	return a, cmd
}

func (a app) View() tea.View { return tea.NewView(a.banner.View()) }
```

`WithAutoResize(true)` forwards `tea.WindowSizeMsg` to the player. `DoneMsg` reports when the animation finishes, and a finished model schedules no further ticks.

## Effects

All 38 effects are deterministic for a given seed and render the complete target text once done.

| Effect | Description | Options (default) |
|---|---|---|
| `Typewriter` | Reveals glyphs sequentially with an optional cursor | `WithTypewriterDuration` (800ms), `WithTypewriterCursor` (`'▌'`), `WithTypewriterGradient` |
| `Wipe` | Directional reveal with a gradient edge | `WithWipeDuration` (800ms), `WithWipeDirection` (`LeftToRight`), `WithWipeEase` (`ease.InOutQuad`), `WithWipeGradient` |
| `Slide` | Slides rows or columns from an edge into place | `WithSlideDuration` (900ms), `WithSlideDirection` (`LeftToRight`), `WithSlideEase` (`ease.OutCubic`), `WithSlideStagger` (40ms), `WithSlideGradient` |
| `Decrypt` | Scrambles glyphs before locking the text | `WithDecryptDuration` (1200ms), `WithDecryptSymbols` (ASCII), `WithDecryptRate` (45ms), `WithDecryptGradient` |
| `Rain` | Drops glyphs from the top edge into target cells | `WithRainDuration` (1200ms), `WithRainEase` (`ease.OutQuad`), `WithRainDropColor` (cyan), `WithRainGradient` |
| `Waves` | Sinusoidal block-wave crest sweeps across the text | `WithWavesDuration` (1200ms), `WithWavesCount` (2), `WithWavesWaveGradient`, `WithWavesGradient` |
| `ColorShift` | Moving gradient wave across static glyphs | `WithColorShiftDuration` (1500ms), `WithColorShiftLoop` (false), `WithColorShiftDirection` (`LeftToRight`), `WithColorShiftGradient` |
| `Beams` | Sweeps staggered horizontal and vertical light beams across the text | `WithBeamsDuration` (1400ms), `WithBeamsGradient`, `WithBeamsColor` |
| `BinaryPath` | Sends 0/1 bit streams along Manhattan paths into each glyph | `WithBinaryPathDuration` (1600ms), `WithBinaryPathGradient`, `WithBinaryPathBitColor` |
| `Blackhole` | Scatters text into stars, forms an event horizon, then explodes glyphs home | `WithBlackholeDuration` (1900ms), `WithBlackholeGradient`, `WithBlackholeStarColor` |
| `BouncyBalls` | Drops glyphs as bouncing balls that morph back on landing | `WithBouncyBallsDuration` (1400ms), `WithBouncyBallsGradient`, `WithBouncyBallsSymbol` (`'●'`) |
| `Bubbles` | Floats text in drifting bubble rings and pops them in turn | `WithBubblesDuration` (1700ms), `WithBubblesGradient`, `WithBubblesCount` (4) |
| `Burn` | Ignites text from the bottom and cools glyphs back into place | `WithBurnDuration` (1600ms), `WithBurnGradient`, `WithBurnFlameGradient` |
| `Crumble` | Dissolves text into dust, vacuums it upward, and streams it back | `WithCrumbleDuration` (1800ms), `WithCrumbleGradient` |
| `ErrorCorrect` | Starts with glyph pairs swapped, then slides and flashes them home | `WithErrorCorrectDuration` (1600ms), `WithErrorCorrectGradient`, `WithErrorCorrectSwapRatio` (0.35), `WithErrorCorrectErrorColor`, `WithErrorCorrectFixedColor` |
| `Expand` | Grows glyphs outward from the canvas center | `WithExpandDuration` (1100ms), `WithExpandEase` (`ease.OutCubic`), `WithExpandGradient` |
| `Fireworks` | Launches shells that burst near glyph clusters and settle them | `WithFireworksDuration` (1800ms), `WithFireworksGradient`, `WithFireworksShells` (4) |
| `Highlight` | Sweeps a specular band across text drawn in its final gradient | `WithHighlightDuration` (1200ms), `WithHighlightGradient`, `WithHighlightColor`, `WithHighlightDirection` (`Diagonal`), `WithHighlightWidth` (0.22) |
| `LaserEtch` | Etches glyphs row by row with a laser beam | `WithLaserEtchDuration` (1600ms), `WithLaserEtchGradient`, `WithLaserEtchBeamColor` |
| `Matrix` | Falling digital rain resolves into the target text | `WithMatrixDuration` (1800ms), `WithMatrixGradient`, `WithMatrixRainColor`, `WithMatrixHeadColor` |
| `MiddleOut` | Expands glyphs from the canvas center in two phases | `WithMiddleOutDuration` (1300ms), `WithMiddleOutEase` (`ease.InOutCubic`), `WithMiddleOutGradient`, `WithMiddleOutVertical` |
| `OrbitingVolley` | Fires glyphs inward from four perimeter launchers | `WithOrbitingVolleyDuration` (1800ms), `WithOrbitingVolleyGradient`, `WithOrbitingVolleyLauncherColor` |
| `Overflow` | Scrolls shuffled rows upward before settling the real rows | `WithOverflowDuration` (1500ms), `WithOverflowGradient`, `WithOverflowCycles` (3) |
| `Pour` | Slides glyphs in from outside the canvas in a serpentine sweep | `WithPourDuration` (1400ms), `WithPourDirection` (`TopToBottom`), `WithPourEase` (`ease.OutQuad`), `WithPourGradient` |
| `Print` | Types text line by line like a dot-matrix printer | `WithPrintDuration` (1400ms), `WithPrintGradient`, `WithPrintHead` (`'█'`) |
| `RandomSequence` | Reveals glyphs in a seeded random order | `WithRandomSequenceDuration` (1100ms), `WithRandomSequenceGradient`, `WithRandomSequenceHighlight` |
| `Rings` | Disperses glyphs into concentric rings that spin and release | `WithRingsDuration` (1800ms), `WithRingsGradient`, `WithRingsCount` (3) |
| `Scattered` | Starts glyphs at seeded random cells and converges them home | `WithScatteredDuration` (1300ms), `WithScatteredEase` (`ease.OutBack`), `WithScatteredGradient` |
| `Slice` | Splits text in two halves and slides them together from opposite edges | `WithSliceDuration` (1100ms), `WithSliceDirection` (`LeftToRight`), `WithSliceEase` (`ease.OutCubic`), `WithSliceGradient` |
| `Smoke` | Expands a smoke front from a seeded origin, revealing glyphs | `WithSmokeDuration` (1600ms), `WithSmokeGradient`, `WithSmokeColor` |
| `Spotlights` | Roams soft circular lights over dimmed text | `WithSpotlightsDuration` (1800ms), `WithSpotlightsGradient`, `WithSpotlightsCount` (3) |
| `Spray` | Fires glyphs from a single edge nozzle along curved arcs | `WithSprayDuration` (1300ms), `WithSprayGradient`, `WithSprayEase` (`ease.OutCubic`), `WithSprayDirection` (`LeftToRight`) |
| `Swarm` | Flies text in as small swarms that peel glyphs off | `WithSwarmDuration` (1600ms), `WithSwarmGradient`, `WithSwarmColor` |
| `Sweep` | Reveals text in two passes with a directional sweep | `WithSweepDuration` (1400ms), `WithSweepGradient`, `WithSweepDirection` (`LeftToRight`) |
| `SynthGrid` | Expands a synthwave wireframe grid that dissolves into text | `WithSynthGridDuration` (1700ms), `WithSynthGridGradient`, `WithSynthGridGridColor` |
| `Thunderstorm` | Dims text under rain, then strikes it with lightning | `WithThunderstormDuration` (1800ms), `WithThunderstormGradient`, `WithThunderstormBoltColor`, `WithThunderstormRainColor` |
| `Unstable` | Jitters glyphs, explodes them outward, then pulls them home | `WithUnstableDuration` (1700ms), `WithUnstableGradient`, `WithUnstableColor` |
| `VHSTape` | Plays text back like an old tape with tracking glitches and snow | `WithVHSTapeDuration` (1600ms), `WithVHSTapeGradient`, `WithVHSTapeGlitchColor` |

`Sequence` plays effects back-to-back; `Parallel` runs them concurrently and composites non-empty cells in argument order. The full option list is in [docs/API.md](docs/API.md).

## Host integration

### Lip Gloss v2

Tarang emits SGR text with a reset at the end of every line, so a Tarang view can be placed as ordinary content inside a Lip Gloss layout (`charm.land/lipgloss/v2`):

```go
box := lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	Padding(0, 1)
fmt.Println(box.Render(p.View()))
```

Use Lip Gloss for borders, padding, and placement. Recoloring the whole view through an outer foreground style has no effect on cells that Tarang styles itself.

### tcell

`Player.Frame()` exposes the current cell grid for direct blitting. Map Tarang colors to `tcell` RGB colors and skip continuation cells:

```go
func blit(s tcell.Screen, p *tarang.Player) {
	f := p.Frame()
	for y := 0; y < f.Height(); y++ {
		for x := 0; x < f.Width(); x++ {
			c := f.At(x, y)
			if c.Width == 0 {
				continue
			}
			r, comb := c.Rune, []rune(nil)
			if c.Extra != "" {
				rs := []rune(c.Extra)
				r, comb = rs[0], rs[1:]
			}
			s.SetContent(x, y, r, comb, cellStyle(c.Style))
		}
	}
}

func cellStyle(st tarang.Style) tcell.Style {
	ts := tcell.StyleDefault
	if st.FG.Set {
		ts = ts.Foreground(tcell.NewRGBColor(int32(st.FG.R), int32(st.FG.G), int32(st.FG.B)))
	}
	if st.BG.Set {
		ts = ts.Background(tcell.NewRGBColor(int32(st.BG.R), int32(st.BG.G), int32(st.BG.B)))
	}
	return ts
}
```

The frame pointer is valid until the next `Advance`, `Resize`, `Reset`, or `SetText` call.

### tview

`tview` v0.42 draws through `tcell/v2` and does not parse ANSI strings. Implement a `tview.Primitive` whose `Draw` method reuses the blit loop above with the `tcell/v2` package. Dedicated `tcell` and `tview` adapter modules are planned for v0.2; until then `Frame.At` is the supported bridge.

## Accessibility and degradation

`tarang.FromEnv()` applies environment defaults:

- `NO_COLOR` (non-empty) selects `ProfileNone`, which drops colors and keeps attributes.
- `REDUCED_MOTION` (non-empty, not `0` or `false`) renders the final text immediately and starts done.
- `TERM=dumb` selects `ProfileNone` and reduced motion.

Options apply left to right, so `tarang.New(text, fx, tarang.FromEnv(), tarang.WithColorProfile(tarang.ProfileTrueColor))` lets an explicit option override the environment.

## Performance

After `Init`/`New`, all 38 effects measure `0 B/op` and `0 allocs/op` at both 80x24 and 200x60 on the reference hardware. The slowest effect, `BinaryPath`, takes about 360 microseconds per step at 80x24 and 1.3 milliseconds at 200x60. A clean `Player.View()` is a cached string return. Budgets, per-effect baselines, and the measurement protocol are in [docs/PERF-BUDGETS.md](docs/PERF-BUDGETS.md).

## Credits and licenses

Tarang is an independent, clean-room Go implementation; it contains no code from TerminalTextEffects. Visual effect concepts are inspired by [ChrisBuilds/terminaltexteffects](https://github.com/ChrisBuilds/terminaltexteffects), and the easing functions follow Robert Penner's easing equations.

Tarang is released under the MIT license; see [LICENSE](LICENSE). License texts for the root module's dependency (`rivo/uniseg`) and the Bubble Tea adapter's dependency are in [LICENSES/](LICENSES/).
