# Recipes

## Animate a CLI banner

From a Tarang checkout, run the [standalone example](../examples/standalone/main.go) with a name from the [effect catalog](EFFECTS.md).

```sh
go run ./examples/standalone -effect wipe -text "Build complete"
```

If your CLI accepts a name from a flag, resolve it once before starting the render loop. Returning an error for unknown names lets the caller decide how to report it.

```go
func banner(text, name string) (*tarang.Player, error) {
	fx, ok := effects.ByName(name)
	if !ok {
		return nil, fmt.Errorf("unknown effect %q (available: %s)",
			name, strings.Join(effects.Names(), ", "))
	}
	return tarang.New(text, fx, tarang.FromEnv()), nil
}
```

Add `fmt`, `strings`, `github.com/vyrx-dev/tarang`, and `github.com/vyrx-dev/tarang/effects` to the imports. Handle [non-interactive output](CONFIGURATION.md#respect-terminal-preferences) before entering an in-place renderer.

## Chain and replay effects

Replace the player construction in the [quick start](../README.md#quick-start) with a two-stage splash. The first effect introduces the text. The second sweeps over the same text once it is visible.

```go
p := tarang.New("Hello, Tarang!", tarang.Sequence(
	effects.Typewriter(effects.WithTypewriterDuration(450*time.Millisecond)),
	effects.Highlight(effects.WithHighlightDuration(700*time.Millisecond)),
), tarang.FromEnv(), tarang.WithSeed(42))
```

`Sequence` initializes each non-nil child with the parent seed plus its index in the filtered list. When a child finishes, the next child draws its starting frame immediately with `Step(0, dst)`. Unused time from the previous step is discarded. Use `p.Reset()` before running the same loop again. An effect configured to loop indefinitely holds the sequence at that stage.

Use `tarang.Parallel` for layers that run together. It gives each child a reusable scratch frame and composites them in argument order. Later children cover earlier ones wherever they draw visible cells or styled spaces. Unstyled spaces are transparent. Finished layers stay visible, and the composition finishes when every child does.

## Show status while handling input

Embed a player using the [Bubble Tea status example](INTEGRATION.md#embed-an-animated-status-line). When a background operation reports completion, call `SetText("Connected")` on the status model in the parent's `Update` and return its command. Keep the operation's completion in your application state. Tarang's `DoneMsg` indicates that the visual transition finished.

For a persistent loading animation, `effects.ColorShift(effects.WithColorShiftLoop(true))` keeps drawing until the host stops it. Pause or replace the model when the operation ends.

## Animate a Bubble Tea splash or showcase

From a Tarang checkout, switch to the adapter module before running these commands.

```sh
cd adapters/bubbletea
go run ./examples/basic
go run ./examples/splash
go run ./examples/showcase
```

You can also `cd` into any example directory and run `go run .`; see the
[examples README](../adapters/bubbletea/examples/README.md) for the per-directory
commands.

- [Basic](../adapters/bubbletea/examples/basic/main.go) embeds a banner that can replay on `r`.
- [Splash](../adapters/bubbletea/examples/splash/main.go) animates a header over a menu that stays interactive. To build a multi-stage splash, use the sequence above as the model's effect and use the [completion lifecycle](INTEGRATION.md#finish-a-splash-or-switch-effects) to reveal the next screen.
- [Showcase](../adapters/bubbletea/examples/showcase/main.go) browses every built-in effect in an animated gallery and switches the active effect as you navigate.

## Write a custom effect

This effect reveals target glyphs in reading order. It paints into the supplied frame and stores only the parsed target, elapsed time, and the number of glyphs already drawn. Put it in `reveal.go` alongside the quick start's `main.go`.

```go
package main

import (
	"time"

	"github.com/vyrx-dev/tarang"
)

type Reveal struct {
	Duration time.Duration
	target   tarang.Target
	elapsed  time.Duration
	shown    int
}

var _ tarang.Effect = (*Reveal)(nil)

func (r *Reveal) Init(target tarang.Target, _ uint64) {
	r.target = target
	r.Reset()
}

func (r *Reveal) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	r.elapsed += max(dt, 0)
	visible := len(r.target.Glyphs)
	done := visible == 0 || r.elapsed >= r.Duration
	if !done {
		visible = int(float64(visible) * (float64(r.elapsed) / float64(r.Duration)))
	}
	if visible == r.shown {
		return false, done
	}

	dst.Clear(tarang.Style{})
	for _, g := range r.target.Glyphs[:visible] {
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{})
	}
	r.shown = visible
	return true, done
}

func (r *Reveal) Reset() {
	r.elapsed = 0
	r.shown = -1
}
```

Use `&Reveal{Duration: 800 * time.Millisecond}` in place of `effects.Typewriter()` and remove the unused `effects` import from `main.go`. The sentinel in `Reset` causes the next `Step(0, dst)` to clear and repaint even if zero glyphs are visible. `SetGlyph` preserves the terminal width of CJK text and joined emoji.

If your effect needs per-glyph working slices, allocate or resize them in `Init`, then reuse them in `Step` and `Reset`. Use the supplied seed for any local random state and rewind it for replay. Measure steady-state calls with `testing.AllocsPerRun` as described in the [performance budgets](PERF-BUDGETS.md).
