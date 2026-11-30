# Tarang Public API

Tarang is a Go text-animation library for TUIs. Pass text and an effect; advance time in your host render loop.

## Quick Start (Standalone, 9 lines)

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

## Quick Start (Bubble Tea v2, 10 lines)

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

Import paths:
- Core: `github.com/vyrx-dev/tarang`
- Effects: `github.com/vyrx-dev/tarang/effects`
- Easing: `github.com/vyrx-dev/tarang/ease`
- Bubble Tea v2 adapter: `github.com/vyrx-dev/tarang/adapters/bubbletea` (separate Go module)

## Core Options (`tarang.New`)

| Option | Default | Behavior |
|---|---|---|
| `WithSize(w, h int)` | `0, 0` (natural text bounds) | Clamps output frame to `w × h`; `<= 0` keeps natural axis |
| `WithColorProfile(p ColorProfile)` | `ProfileTrueColor` | Sets `ProfileTrueColor`, `ProfileANSI256`, `ProfileANSI16`, or `ProfileNone` |
| `WithSeed(seed uint64)` | `1` | Deterministic RNG seed passed to `Effect.Init` |
| `WithReducedMotion(on bool)` | `false` | Renders static final text immediately (`Done() == true`) |
| `WithMaxStep(dt time.Duration)` | `100ms` | Clamps large `dt` jumps in `Advance` |
| `WithBaseStyle(s Style)` | zero `Style{}` | Default style for static / reduced-motion rendering |
| `FromEnv()` | off | Applies `NO_COLOR`, `REDUCED_MOTION`, and `TERM=dumb` |

## Composition

- `tarang.Sequence(e1, e2, ...)` plays effects back-to-back.
- `tarang.Parallel(e1, e2, ...)` runs effects concurrently and composites non-empty cells in order.

## Built-In Effects (`github.com/vyrx-dev/tarang/effects`)

| Effect | Description | Options (with defaults) |
|---|---|---|
| `Typewriter` | Reveals glyphs sequentially with optional cursor | `WithTypewriterDuration(800ms)`, `WithTypewriterCursor('▌')`, `WithTypewriterGradient(default)` |
| `Wipe` | Directional reveal with gradient edge | `WithWipeDuration(800ms)`, `WithWipeDirection(LeftToRight)`, `WithWipeEase(ease.InOutQuad)`, `WithWipeGradient(default)` |
| `Slide` | Slides rows or columns from edge into place | `WithSlideDuration(900ms)`, `WithSlideDirection(LeftToRight)`, `WithSlideEase(ease.OutCubic)`, `WithSlideStagger(40ms)`, `WithSlideGradient(default)` |
| `Decrypt` | Scrambles glyphs randomly before locking text | `WithDecryptDuration(1200ms)`, `WithDecryptSymbols(ascii)`, `WithDecryptRate(45ms)`, `WithDecryptGradient(default)` |
| `Rain` | Drops glyphs from top edge into target cells | `WithRainDuration(1200ms)`, `WithRainEase(ease.OutQuad)`, `WithRainDropColor(cyan)`, `WithRainGradient(default)` |
| `Waves` | Sinusoidal block-wave crest sweeps across text | `WithWavesDuration(1200ms)`, `WithWavesCount(2)`, `WithWavesWaveGradient(default)`, `WithWavesGradient(default)` |
| `ColorShift` | Moving gradient wave across static glyphs | `WithColorShiftDuration(1500ms)`, `WithColorShiftLoop(false)`, `WithColorShiftDirection(LeftToRight)`, `WithColorShiftGradient(default)` |

## Bubble Tea v2 Adapter Options (`adapters/bubbletea`)

| Option | Default | Behavior |
|---|---|---|
| `WithFPS(fps int)` | `30` | Tick cadence clamped to `[1, 120]` |
| `WithAutoResize(on bool)` | `false` | Resize player on `tea.WindowSizeMsg` |
| `WithAutoEnv()` | off | Prepends `tarang.FromEnv()` to player options |
| `WithClock(now func() time.Time)` | `time.Now` | Injectable clock for deterministic tests |
| `WithPlayerOptions(opts ...tarang.Option)` | none | Forwards options to `tarang.New` |
