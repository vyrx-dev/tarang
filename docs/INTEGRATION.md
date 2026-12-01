# Host integration

Use `Player.View()` when the host accepts ANSI text, `AppendANSI` or `WriteANSI` for byte-oriented output, and `Frame()` when the host draws cells itself. The host owns redraws, input, and the clock.

## Bubble Tea v2

The adapter is a separate Go 1.26+ module. To add it to a Bubble Tea v2 project, run:

```sh
go get github.com/vyrx-dev/tarang github.com/vyrx-dev/tarang/adapters/bubbletea
```

Import the framework as `tea "charm.land/bubbletea/v2"` and the Tarang adapter as `bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"` to distinguish the two packages.

### Embed an animated status line

Bubble Tea calls `Init` to start commands, `Update` to handle messages and schedule more commands, and `View` to describe what to draw. Keep the animation as a field of the parent model. Forward messages to it and store both results from its `Update`. The adapter's `View` returns a string that you can include in the parent's `tea.View`.

```go
package main

import (
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

type app struct {
	status bttarang.Model
}

func (a app) Init() tea.Cmd { return a.status.Init() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "q", "ctrl+c":
			return a, tea.Quit
		case "r":
			cmd := a.status.Reset()
			return a, cmd
		}
	}
	var cmd tea.Cmd
	a.status, cmd = a.status.Update(msg)
	return a, cmd
}

func (a app) View() tea.View {
	return tea.NewView(a.status.View() + "\n\nr replay | q quit")
}

func main() {
	status := bttarang.New("Connected", effects.Typewriter(
		effects.WithTypewriterDuration(500*time.Millisecond),
	), bttarang.WithAutoEnv())
	if _, err := tea.NewProgram(app{status: status}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

Run with `go run .`. The status text stays visible after the reveal, and the rest of the app can keep handling messages. Use a layout region sized for the status so replay leaves the surrounding content in place.

### Finish a splash or switch effects

The adapter schedules a `TickMsg` while active. It checks the model `ID` and tick `Tag` so queued ticks from another instance, or from before a restart or pause, are ignored. The tick that finishes playback returns a command delivering `DoneMsg{ID: …}` instead of scheduling another tick.

- To move from a splash into the main screen, check `Done()` at startup and watch for a `DoneMsg` matching the current model's `ID()`. A model already finished at startup, including reduced motion, schedules no command. When replaying the same instance, use its current `Done()` value to guard against a queued completion from the previous run.
- To switch effects, construct a fresh model and return its `Init()` command. The old model's ticks are ignored by the replacement. Use `SetText` to keep the same effect and change only its input.
- To pause, call `Pause()`. Return or batch the commands from `Resume()`, `Reset()`, and `SetText()` so an active animation gets its next tick. When combining commands from several components, use `tea.Batch`.

See the [splash and showcase recipes](EXAMPLES.md#animate-a-bubble-tea-splash-or-showcase) for runnable programs.

### Adapter options

| Option | Default | Behavior |
| --- | --- | --- |
| `WithFPS(fps int)` | `30` | Sets the tick rate, clamped to 1 through 120 FPS. |
| `WithAutoResize(on bool)` | `false` | Handles `tea.WindowSizeMsg` using the full terminal size. Use `SetSize` with the space allocated by the parent for inline regions. |
| `WithAutoEnv()` | Opt-in | Prepends `tarang.FromEnv()` before explicit player options. |
| `WithClock(now func() time.Time)` | `time.Now` | Sets the initial and restart/resume timestamps. A nil function keeps the current clock. Scheduled `TickMsg.Time` values come from Bubble Tea. |
| `WithPlayerOptions(opts ...tarang.Option)` | None | Forwards [player options](CONFIGURATION.md) in order. Repeated calls append options. |

## Render from your own loop

On each timer or host frame, measure elapsed time and call `Advance` on the same event loop that draws the frame. Use its return value to request a redraw. Process input and window events in the host as usual. See [frame pacing](CONFIGURATION.md#pace-the-frame-loop) for the initial render, completion, and time clamp.

### Raw stdout

For a single line use the [quick start loop](../README.md#quick-start). For a multiline region, reserve its rows, move back to the region's first row before each redraw, clear stale content, and leave room before the terminal's wrap column. Restore cursor settings when the loop exits. The [standalone example](../examples/standalone/main.go) shows row-by-row clearing and repainting.

### Lip Gloss v2

Use Tarang's ANSI view as the content of a Lip Gloss layout. Let the outer layout handle borders, padding, and placement. Set the animation's palette through its effect because cells can already carry foreground or background styles.

### tcell

Read `p.Frame()` while drawing. Walk the cells with `Width()`, `Height()`, and `At(x, y)`. Skip width-zero continuation cells and draw a width-two lead only if both columns fit the host region. For `tcell/v2`, map the cell style to a tcell style and write with `Screen.SetContent`. For a cell with `Extra`, use the first rune as the primary rune and pass the remaining runes as the combining runes. Check how the renderer and terminal handle joined emoji and wide glyphs.

### tview

For a tview widget, draw the Tarang frame inside the primitive's content rectangle using the same cell mapping. Advance and draw through the host's event loop so frame writes and reads stay serialized.

## Environment and Accessibility

Enable the adapter's `WithAutoEnv()` to honor the [host preferences recognized by Tarang](CONFIGURATION.md#respect-terminal-preferences). For a cell renderer, apply those preferences in the host's own style conversion as well.

## Writing a Custom Effect

See [the allocation-free reveal recipe](EXAMPLES.md#write-a-custom-effect) for an implementation of `Init`, `Step`, and `Reset`.
