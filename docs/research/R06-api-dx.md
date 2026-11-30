# R06: API Design and DX

## Findings

- **Go API idioms from Charm & Go style guides**:
  - `charm.land/bubbles/v2` (`spinner`, `progress`) uses `New(opts ...Option)` with functional options (`WithColors`, `WithWidth`) and a `Model` struct whose zero/default state works immediately `[T1]`.
  - Google Go Style Guide and Effective Go favor small interfaces (1–3 methods), concrete constructors returning values or pointers cleanly, no `Get` prefixes, and package names that read smoothly at call sites (`tarang.New(...)`, `effect.Slide(...)` or `tarang.Slide(...)`) `[T1]`.
  - `tachyonfx` exposes a fluent composition algebra (`fx::sequence`, `fx::parallel`) over a small `Shader`/`Effect` abstraction `[T1]`.
- **"Pass text, pick effect" in a few lines**:
  - Keeping common effects accessible from the `effects` package (or root constructors) while the root `tarang` package owns `Player`, `Effect`, `Frame`, `Style`, `Color`, and composition (`Sequence`, `Parallel`) gives a 3-line standalone experience and a ~8-line Bubble Tea integration `[judgment]`.
  - Example standalone:
    ```go
    p := tarang.New("amit", effects.Typewriter())
    for !p.Done() {
        p.Advance(33 * time.Millisecond)
        fmt.Print(p.View())
    }
    ```
  - Example Bubble Tea v2 (`adapters/bubbletea`):
    ```go
    m := bttarang.New("amit", effects.Slide()) // Init/Update/View() string
    ```
- **Effect interface design**:
  - To avoid per-frame allocations and support arbitrary resizing, an `Effect` separates stateless/config specification from or resets its internal state against a `GlyphGrid` (`Target`):
    ```go
    type Effect interface {
        Init(target Target, seed uint64)
        Step(dt time.Duration, dst *Frame) (changed bool, done bool)
        Reset()
    }
    ```
  - Keeping `Effect` to 3 methods allows custom user effects in ~25 lines, trivial `Sequence(e1, e2)` and `Parallel(e1, e2)` combinators, and zero allocations in `Step` `[judgment]`.
- **Options and sensible defaults**:
  - `tarang.New(text string, fx Effect, opts ...Option) *Player` with `WithSize(w, h int)`, `WithColorProfile(p ColorProfile)`, `WithSeed(seed uint64)`, `WithReducedMotion(bool)`, `WithMaxStep(dt time.Duration)`, `WithBaseStyle(s Style)`.
  - Default size (`0, 0`): natural bounding box of `text` (max grapheme display width × line count).
  - Default `ColorProfile`: `ProfileTrueColor` in pure core (no env reads in core); helper `tarang.EnvOptions(lookup func(string) (string, bool)) []Option` (and `tarang.FromEnv()`) checks `NO_COLOR`, `REDUCED_MOTION`, and `TERM` cleanly `[T1]`.
- **Accessibility and degradation**:
  - **`NO_COLOR`** (`https://no-color.org/`): when present and non-empty (`os.LookupEnv("NO_COLOR")` returns `v != ""`), suppress ANSI color codes (`ProfileNone`), while keeping non-color text attributes (bold/italic/underline) intact per spec FAQ #3 `[T1]`. Explicit caller options override `NO_COLOR` per spec FAQ #2 `[T1]`.
  - **Reduced motion**: check `REDUCED_MOTION` (non-empty and not `"0"`/`"false"`) or explicit `WithReducedMotion(true)`. When enabled, `Player` starts immediately in the finished state showing the final static text with final style (0 animation ticks, `Done() == true`) `[judgment]`.
  - **Non-TTY / `TERM=dumb`**: when `ProfileNone` + reduced motion (or explicit static mode), render plain final text with zero ANSI escapes `[judgment]`.

## Recommendation

Expose a 3-method `Effect` interface (`Init`, `Step`, `Reset`), a single `Player` entry point (`tarang.New(text, fx, opts...)`), `Sequence` and `Parallel` combinators, and pure functional `Option`s. Keep `os.Getenv` out of `New` by default (pure core), and provide `FromEnv()` / adapter auto-detection for `NO_COLOR`, `TERM=dumb`, and `REDUCED_MOTION` so degraded modes immediately render final static text.

## Sources

- https://no-color.org/ (accessed 2026-11-30) `[T1]`
- https://google.github.io/styleguide/go/best-practices (accessed 2026-11-30) `[T1]`
- https://go.dev/doc/effective_go (accessed 2026-11-30) `[T1]`
- https://github.com/charmbracelet/bubbles (accessed 2026-11-30, `v2.2.2`, `progress/progress.go`, `spinner/spinner.go`) `[T1]`
- https://github.com/ratatui/tachyonfx (accessed 2026-11-30, `v0.25.2`, `README.md`) `[T1]`
