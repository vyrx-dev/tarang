# Tarang

Tarang animates text inside Go terminal apps. Give it a string and an effect, then advance it from your host's render loop. It works in plain stdio, Bubble Tea v2, Lip Gloss v2, `tcell`, and `tview`.

The core module needs Go 1.24 or newer. The Bubble Tea v2 adapter needs Go 1.26 or newer, because `charm.land/bubbletea/v2` requires it.

## Why Tarang?

Terminal animation often turns into a pile of timers, goroutines, and rebuilt strings. Tarang keeps the animation as a value instead: you pass elapsed time to `Advance`, it updates a reusable cell grid, and you render whenever the host is ready. There are no hidden goroutines, no `time.Now()` calls in the core, and no allocations per frame after `Init`.

That shape makes it easy to drop into an existing app. The root module has one dependency, `rivo/uniseg`, for grapheme and width handling. A finished animation costs nothing: `Done()` is true, `Advance` returns immediately, `View` returns a cached string, and the Bubble Tea adapter schedules no more ticks. Use it for a short banner, a header, or a full-screen gallery without tying it to a renderer of its own.

## Install

```sh
go get github.com/vyrx-dev/tarang
```

The Bubble Tea v2 adapter is a separate module:

```sh
go get github.com/vyrx-dev/tarang/adapters/bubbletea
```

## Quick Start

Standalone:

```go
p := tarang.New("hello", effects.Waves(), tarang.FromEnv())
for !p.Done() {
	p.Advance(33 * time.Millisecond)
	fmt.Printf("\r%s", p.View())
	time.Sleep(33 * time.Millisecond)
}
```

The host owns the clock. Call `Advance` with elapsed time, then render with `View`, `AppendANSI`, or `WriteANSI`. [`examples/standalone`](examples/standalone/main.go) is a runnable version that animates a multi-line banner with cursor-up redraw and accepts `-effect` and `-text` flags.

Bubble Tea v2:

```go
type app struct{ banner bttarang.Model }

func newApp() app {
	return app{banner: bttarang.New("hello", effects.Slide(), bttarang.WithAutoEnv())}
}

func (a app) Init() tea.Cmd { return a.banner.Init() }

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	a.banner, cmd = a.banner.Update(msg)
	return a, cmd
}

func (a app) View() tea.View { return tea.NewView(a.banner.View()) }
```

[`adapters/bubbletea/examples/basic`](adapters/bubbletea/examples/basic/main.go) keeps the finished banner on screen and lets you replay it. [`showcase`](adapters/bubbletea/examples/showcase/main.go) browses all 38 effects, and [`splash`](adapters/bubbletea/examples/splash/main.go) puts an animated header above a normal interactive menu.

## Effects

The catalog is grouped by feel:

- **Light and sweeps**: `Beams`, `ColorShift`, `Highlight`, `LaserEtch`, `Spotlights`, `Sweep`, `Wipe`
- **Motion and geometry**: `Expand`, `MiddleOut`, `OrbitingVolley`, `Overflow`, `Pour`, `Rings`, `Slice`, `Slide`, `Spray`
- **Retro and text**: `BinaryPath`, `Decrypt`, `ErrorCorrect`, `Print`, `RandomSequence`, `Typewriter`, `VHSTape`
- **Particles and physics**: `BouncyBalls`, `Bubbles`, `Crumble`, `Fireworks`, `Scattered`, `Swarm`, `Unstable`
- **Organic and weather**: `Burn`, `Rain`, `Smoke`, `Thunderstorm`, `Waves`
- **Sci-fi and cosmic**: `Blackhole`, `Matrix`, `SynthGrid`

Look effects up at runtime with `effects.Names()` and `effects.ByName()`, or compose them with `tarang.Sequence` and `tarang.Parallel`. Descriptions, option names, and defaults for every effect are in [`docs/EFFECTS.md`](docs/EFFECTS.md).

## Host Integration and Accessibility

Tarang renders ANSI strings or individual cells; it does not wrap a renderer. [`docs/INTEGRATION.md`](docs/INTEGRATION.md) has complete guides for Lip Gloss v2 layouts, `tcell` cell blitting, a `tview.Primitive`, writing a custom `tarang.Effect`, and overriding environment defaults.

`tarang.FromEnv()` and `bttarang.WithAutoEnv()` honor `NO_COLOR`, `REDUCED_MOTION`, and `TERM=dumb`. Options apply left to right, so explicit options can override the environment.

## Performance

After `Init`, all 38 effects measure `0 allocs/op` per step at both 80x24 and 200x60; `B/op` is zero in the reference runs apart from occasional runtime noise. `Player.View()` returns a cached string until the next change, and a finished animation schedules zero host ticks. Budgets and the measurement protocol are in [`docs/PERF-BUDGETS.md`](docs/PERF-BUDGETS.md).

## FAQ

**Can I animate sentences, paragraphs, multiline text, ASCII art, and Unicode or emoji?**

Yes. `ParseTarget` segments input into UAX #29 grapheme clusters, handles UAX #11 wide characters, and keeps newlines. Text is clipped to the grid bounds, not automatically wrapped. Use `WithSize` or `Player.Resize` if you need a fixed canvas.

**Does Tarang preserve existing ANSI colors in the input text?**

No. `ParseTarget` expects plain UTF-8 and drops control and escape bytes. Styling comes from the effect's gradient or `WithBaseStyle`.

**How does terminal resizing work?**

Call `Player.Resize(w, h)` with the new grid size. It re-parses the target at those bounds, resizes the frame, and restarts the effect cleanly. In Bubble Tea, `WithAutoResize(true)` forwards `tea.WindowSizeMsg` for you. A width or height of `<= 0` restores natural text sizing for that axis.

**Does Tarang spawn goroutines or keep ticking after an animation ends?**

No. A `Player`, `Frame`, and effect are single-goroutine state machines. Once `Done()` is true, `Advance` is a no-op, `View` returns the cached final string, and the Bubble Tea adapter schedules zero ticks. The finished banner can stay on screen for free.

**Why is the Bubble Tea adapter a separate Go module?**

It keeps the root `tarang` module on Go 1.24 with a single dependency, `rivo/uniseg`. `charm.land/bubbletea/v2` requires Go 1.26, so isolating the adapter means programs that use the core or another host never download Bubble Tea.

**How do `NO_COLOR`, `REDUCED_MOTION`, and `TERM=dumb` work?**

`tarang.FromEnv()` maps them to options: `NO_COLOR` selects `ProfileNone` (colors off, attributes kept), `REDUCED_MOTION` renders the final text immediately and starts done, and `TERM=dumb` does both. In Bubble Tea, use `bttarang.WithAutoEnv()`. Options apply left to right, so `tarang.New(text, fx, tarang.FromEnv(), tarang.WithColorProfile(tarang.ProfileTrueColor))` lets the explicit profile win.

**Can I write my own effect?**

Yes. Implement the three-method `tarang.Effect` interface (`Init`, `Step`, `Reset`) and pass it to `tarang.New`. [`docs/INTEGRATION.md`](docs/INTEGRATION.md) includes a small working `Reveal` effect and notes on keeping `Step` allocation-free.

## Credits and Licenses

Tarang is an independent, clean-room Go implementation; it contains no code from TerminalTextEffects. Visual effect concepts are inspired by [ChrisBuilds/terminaltexteffects](https://github.com/ChrisBuilds/terminaltexteffects), and the easing functions follow Robert Penner's easing equations.

Tarang is released under the MIT license; see [LICENSE](LICENSE). License texts for the root module's dependency (`rivo/uniseg`) and the Bubble Tea adapter's dependency are in [LICENSES/](LICENSES/).
