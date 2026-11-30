# R04: Timing and Concurrency

## Findings

- **Host-driven ticks vs library-owned goroutines**:
  - Bubble Tea v2 runs `Update` and `View` on a single event-loop goroutine; animations drive themselves via `tea.Tick(d, fn)` returning a `tea.Cmd`, never spawning unmanaged background goroutines `[T1]`.
  - `tachyonfx` takes `elapsed: Duration` synchronously inside the host's draw loop; zero threads, zero timers, WebAssembly-compatible `[T1]`.
  - `harmonica` takes explicit `deltaTime` (`FPS(60)`); zero goroutines `[T1]`.
  - Library-owned goroutines leak on teardown, race with host render loops, and break headless/deterministic testing `[judgment]`.
- **`dt`-based vs frame-count stepping**:
  - `tea.Tick` uses `time.NewTimer(d)`, which provides wall-clock timestamps with OS scheduling jitter (`±1–5 ms`) `[T1]`.
  - Frame-count stepping speeds up or slows down when host FPS changes (30 vs 60 vs 120 FPS) or when frames drop `[judgment]`.
  - Stepping by `dt time.Duration` (clamped at a max step, e.g. `100ms`, to prevent tunneling after OS sleep/suspend) keeps animation wall-clock speed consistent across frame rates while staying 100% deterministic when tests pass fixed `dt` `[judgment]`.
- **Zero cost when idle or finished**:
  - Bubble Tea's `bubbles/v2/progress` stops issuing `tea.Tick` commands once the spring settles; no ticks mean zero wakeups, zero `Update` calls, zero `View` redraws `[T1]`.
  - In Tarang's core, `Advance(dt) bool` returns whether the visual frame changed (`dirty`); `Done() bool` reports completion. Once `Done()` or `Paused()`, the Bubble Tea adapter returns `nil` `tea.Cmd`, costing literally 0 CPU and 0 redraws `[judgment]`.
- **FPS cap and redraw coalescing**:
  - Bubble Tea v2 caps terminal flushes at `WithFPS` (default 60, max 120) `[T1]`.
  - Multiple Tarang animations on screen can each schedule `tea.Tick` at e.g. 30 or 60 FPS (default 30 FPS for text effects, configurable via `WithFPS`). In the adapter, tracking a monotonic `tag` per scheduled tick ensures duplicate/stale ticks (e.g. after `Reset` or rapid `Start`) are dropped immediately without piling up concurrent timers `[T1]`.
  - Caching the rendered string on the `Player` / adapter and only regenerating when `Advance(dt)` reports `changed == true` guarantees that unrelated host `Update` messages (keystrokes, mouse moves) pay **zero** re-rendering cost `[judgment]`.
- **Thread safety and determinism**:
  - Making `Player` and `Effect` single-goroutine value/mutable state machines (like `bytes.Buffer`, `math/rand/v2`, and `bubbles/v2` models) avoids mutex overhead on every frame `[T1]`. Document clearly that a `Player` is not safe for concurrent use without external synchronization.
  - Injecting an explicit `seed uint64` (defaulting to a fixed non-zero constant, e.g. `1`, or opt-in random via `WithSeed`) with Go stdlib `math/rand/v2.NewPCG` makes every effect bit-for-bit deterministic across OSes and CPU architectures `[T1]`.
  - No `time.Now()` inside core; wall-clock time exists only in the host adapter (and even there, clock function is injectable for tests).

## Recommendation

Make the core a pure, single-goroutine, `dt`-driven state machine (`Advance(dt time.Duration) bool`, `Done() bool`) with zero goroutines, zero `time.Now()`, and seeded `math/rand/v2.PCG`. Clamp `dt` to `[0, maxDT]` (default `100ms`) and skip negative/zero `dt` cleanly. In the Bubble Tea adapter, drive ticks via `tea.Tick` with an atomic instance ID + tick tag, stop ticking immediately on `Done()` or `Pause()`, and cache rendered output between dirty frames.

## Sources

- https://github.com/charmbracelet/bubbletea (accessed 2026-11-30, `v2.2.0`, `commands.go`, `options.go`) `[T1]`
- https://github.com/charmbracelet/bubbles (accessed 2026-11-30, `v2.2.2`, `spinner/spinner.go`, `progress/progress.go`) `[T1]`
- https://github.com/ratatui/tachyonfx (accessed 2026-11-30, `v0.25.2`, `README.md`) `[T1]`
- https://github.com/charmbracelet/harmonica (accessed 2026-11-30, `v0.2.0`, `spring.go`) `[T1]`
- https://pkg.go.dev/math/rand/v2 (accessed 2026-11-30, Go 1.26/1.27 stdlib) `[T1]`
