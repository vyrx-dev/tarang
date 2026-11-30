# Tarang Public API

Tarang is a Go text-animation library for TUIs. Pass text and an effect; advance time in your host render loop. The core module targets Go 1.24+; the Bubble Tea v2 adapter targets Go 1.26+.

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
	p := tarang.New("tarang", effects.Waves(), tarang.FromEnv())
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
	return app{banner: bttarang.New("tarang", effects.Slide(), bttarang.WithAutoEnv())}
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

The package ships 38 effects. Every effect is deterministic for a given seed and settles on the exact target text. Per-effect options and defaults live in [EFFECTS.md](EFFECTS.md).

- **Light and sweeps**: `Beams`, `ColorShift`, `Highlight`, `LaserEtch`, `Spotlights`, `Sweep`, `Wipe`
- **Motion and geometry**: `Expand`, `MiddleOut`, `OrbitingVolley`, `Overflow`, `Pour`, `Rings`, `Slice`, `Slide`, `Spray`
- **Retro and text**: `BinaryPath`, `Decrypt`, `ErrorCorrect`, `Print`, `RandomSequence`, `Typewriter`, `VHSTape`
- **Particles and physics**: `BouncyBalls`, `Bubbles`, `Crumble`, `Fireworks`, `Scattered`, `Swarm`, `Unstable`
- **Organic and weather**: `Burn`, `Rain`, `Smoke`, `Thunderstorm`, `Waves`
- **Sci-fi and cosmic**: `Blackhole`, `Matrix`, `SynthGrid`

### Effect Registry

```go
names := effects.Names()          // sorted copy of all 38 canonical names
fx, ok := effects.ByName("waves") // fresh default instance; false when unknown
```

`Names` returns lowercase canonical names such as `"waves"` and `"typewriter"`. `ByName` trims surrounding whitespace, lowercases its input, and returns a new default effect each call.

## Bubble Tea v2 Adapter Options (`adapters/bubbletea`)

| Option | Default | Behavior |
|---|---|---|
| `WithFPS(fps int)` | `30` | Tick cadence clamped to `[1, 120]` |
| `WithAutoResize(on bool)` | `false` | Resize player on `tea.WindowSizeMsg` |
| `WithAutoEnv()` | off | Prepends `tarang.FromEnv()` to player options |
| `WithClock(now func() time.Time)` | `time.Now` | Injectable clock for deterministic tests |
| `WithPlayerOptions(opts ...tarang.Option)` | none | Forwards options to `tarang.New` |
