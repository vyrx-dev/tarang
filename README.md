<div align="center">
  <img src="docs/banner.svg" alt="Tarang" width="420">
  <p>Text animation for Go terminal UIs</p>
  <p>
    <a href="https://pkg.go.dev/github.com/vyrx-dev/tarang"><img src="https://pkg.go.dev/badge/github.com/vyrx-dev/tarang.svg" alt="Go Reference"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-38bdf8.svg" alt="MIT License"></a>
  </p>
</div>

Tarang turns a string into a terminal animation. Give it text and an effect, advance it from your own render loop, and draw the frame. It works in plain stdio loops as well as Bubble Tea v2, Lip Gloss v2, `tcell`, and `tview` apps.

The core module needs Go 1.24 or newer. The Bubble Tea v2 adapter lives in a separate module and needs Go 1.26, because `charm.land/bubbletea/v2` requires it.

## Why Tarang?

Animating text in a terminal usually means wiring up timers, goroutines, and string builders that fight your TUI framework. Tarang stays out of the way: it is a plain state machine that updates a reusable cell grid whenever you call `Advance(dt)`.

There are no hidden goroutines, no internal timers, and no per-frame allocations after `Init`. The root module has a single dependency (`rivo/uniseg`), and once an animation finishes, it stops costing anything — `Advance` becomes a no-op, `View` returns a cached string, and the Bubble Tea adapter stops ticking.

## Install

```sh
go get github.com/vyrx-dev/tarang
```

For the Bubble Tea v2 adapter:

```sh
go get github.com/vyrx-dev/tarang/adapters/bubbletea
```

## Quick start

Standalone:

```go
p := tarang.New("hello", effects.Waves(), tarang.FromEnv())
for !p.Done() {
	p.Advance(33 * time.Millisecond)
	fmt.Printf("\r%s", p.View())
	time.Sleep(33 * time.Millisecond)
}
```

The host owns the clock. Call `Advance` with elapsed time, then render with `View`, `AppendANSI`, or `WriteANSI`. [`examples/standalone`](examples/standalone/main.go) is a runnable version that animates a multi-line banner, redraws it in place, and accepts `-effect` and `-text` flags.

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

[`basic`](adapters/bubbletea/examples/basic/main.go) keeps the finished banner on screen and replays it on `r`. [`showcase`](adapters/bubbletea/examples/showcase/main.go) browses all 38 effects, and [`splash`](adapters/bubbletea/examples/splash/main.go) puts an animated header above a normal interactive menu.

## Effects

The catalog is grouped by feel:

- **Light and sweeps**: `Beams`, `ColorShift`, `Highlight`, `LaserEtch`, `Spotlights`, `Sweep`, `Wipe`
- **Motion and geometry**: `Expand`, `MiddleOut`, `OrbitingVolley`, `Overflow`, `Pour`, `Rings`, `Slice`, `Slide`, `Spray`
- **Retro and text**: `BinaryPath`, `Decrypt`, `ErrorCorrect`, `Print`, `RandomSequence`, `Typewriter`, `VHSTape`
- **Particles and physics**: `BouncyBalls`, `Bubbles`, `Crumble`, `Fireworks`, `Scattered`, `Swarm`, `Unstable`
- **Organic and weather**: `Burn`, `Rain`, `Smoke`, `Thunderstorm`, `Waves`
- **Sci-fi and cosmic**: `Blackhole`, `Matrix`, `SynthGrid`

Look effects up at runtime with `effects.Names()` and `effects.ByName()`, or stack them with `tarang.Sequence` and `tarang.Parallel`. Options and defaults for each effect are in [`docs/EFFECTS.md`](docs/EFFECTS.md).

## Hosts and accessibility

Tarang gives you ANSI strings or raw cells, so it fits beside whatever renderer you already use. See [`docs/INTEGRATION.md`](docs/INTEGRATION.md) for Lip Gloss v2 layouts, `tcell` cell blitting, a `tview.Primitive`, writing your own `tarang.Effect`, and overriding environment defaults.

`tarang.FromEnv()` and `bttarang.WithAutoEnv()` respect `NO_COLOR`, `REDUCED_MOTION`, and `TERM=dumb`. Options apply left to right, so anything you pass explicitly wins.

## Performance

After `Init`, all 38 effects run at `0 allocs/op` per step at both 80×24 and 200×60. `Player.View()` returns a cached string until the next frame change, and a finished animation schedules zero host ticks. See [`docs/PERF-BUDGETS.md`](docs/PERF-BUDGETS.md) for full budgets and benchmarks.

## FAQ

<details>
<summary>Can I animate sentences, paragraphs, ASCII art, and Unicode or emoji?</summary>

Yes. `ParseTarget` splits input into grapheme clusters, handles wide characters, and keeps newlines. Text is clipped to the grid, not wrapped. Use `WithSize` or `Player.Resize` when you need a fixed canvas.

</details>

<details>
<summary>Does Tarang keep ANSI colors that are already in the text?</summary>

No. `ParseTarget` expects plain UTF-8 and drops control and escape bytes. Color comes from the effect's gradient or from `WithBaseStyle`.

</details>

<details>
<summary>How does terminal resizing work?</summary>

Call `Player.Resize(w, h)` with the new grid size. It re-parses the target, resizes the frame, and restarts the effect. In Bubble Tea, `WithAutoResize(true)` forwards `tea.WindowSizeMsg` for you. A width or height of `<= 0` restores natural text sizing on that axis.

</details>

<details>
<summary>Does Tarang spawn goroutines or keep ticking after an animation ends?</summary>

No. A `Player`, `Frame`, and effect are single-goroutine state machines. Once `Done()` is true, `Advance` is a no-op, `View` returns the cached final string, and the Bubble Tea adapter schedules zero ticks. The finished banner can sit on screen for free.

</details>

<details>
<summary>Why is the Bubble Tea adapter a separate module?</summary>

It keeps the root `tarang` module on Go 1.24 with a single dependency, `rivo/uniseg`. `charm.land/bubbletea/v2` needs Go 1.26, so the adapter is isolated and programs that use only the core never download Bubble Tea.

</details>

<details>
<summary>How do <code>NO_COLOR</code>, <code>REDUCED_MOTION</code>, and <code>TERM=dumb</code> behave?</summary>

`tarang.FromEnv()` maps them to options: `NO_COLOR` selects `ProfileNone` (colors off, attributes kept), `REDUCED_MOTION` renders the final text immediately and starts done, and `TERM=dumb` does both. In Bubble Tea, use `bttarang.WithAutoEnv()`. Since options apply left to right, `tarang.New(text, fx, tarang.FromEnv(), tarang.WithColorProfile(tarang.ProfileTrueColor))` lets the explicit profile win.

</details>

<details>
<summary>Can I write my own effect?</summary>

Yes. Implement the three-method `tarang.Effect` interface (`Init`, `Step`, `Reset`) and pass it to `tarang.New`. [`docs/INTEGRATION.md`](docs/INTEGRATION.md) has a small working `Reveal` effect and notes on keeping `Step` allocation-free.

</details>

## Credits and Licenses

Tarang is an independent implementation with no code from [ChrisBuilds/terminaltexteffects](https://github.com/ChrisBuilds/terminaltexteffects); its visual effect ideas were an inspiration. The easing curves follow Robert Penner's easing equations.

Tarang is released under the MIT license; see [LICENSE](LICENSE). License texts for the root module's dependency (`rivo/uniseg`) and the Bubble Tea adapter's dependency are in [LICENSES/](LICENSES/).
