# Research Summary

## Conclusions

1. **Positioning (R01)**: Tarang is a **Go text-animation library for TUIs**, not a framework or engine. Go lacks a host-agnostic, zero-allocation text-animation library comparable to Rust's `tachyonfx` with TTE-caliber text effects. TTE (`v0.15.0`, MIT) is strictly conceptual reference; all Go code is clean-room.
2. **Rendering (R02)**: Use a flat, reusable 2D `Frame` cell grid (`Rune` fast path + `Extra` grapheme fallback, display width `0/1/2`, compact value `Style`). Use `github.com/rivo/uniseg v0.4.7` (MIT, 0 transitive deps, 963 importing modules, 0 OSV vulns, 0 allocs/op) for UAX #29/UAX #11 grapheme width. Implement SGR emission and RGB→ANSI256/ANSI16/NoColor downgrade in pure Go (avoids 8+ transitive deps from `colorprofile`/`x/ansi`).
3. **Host integration (R03)**: Keep root `github.com/vyrx-dev/tarang` host-agnostic. Ship Bubble Tea v2 (`charm.land/bubbletea/v2 v2.2.0`) as a separate sub-module `adapters/bubbletea` following `bubbles/v2` idioms (atomic instance ID + tick tag + `View() string`). Lip Gloss v2 works out of the box via per-line SGR resets; `tcell`/`tview` hosts can blit `Frame` cells directly (dedicated `adapters/tcell` deferred past v0.1 due to `tcell/v3` vs `tview`'s `tcell/v2` split).
4. **Timing & concurrency (R04)**: Core is a pure, single-goroutine, `dt`-driven state machine (`Advance(dt)` clamped to `maxStep`, no goroutines, no `time.Now()`, seeded `math/rand/v2.PCG`). Idle/paused/done animations issue zero ticks and cache their rendered output.
5. **Performance (R05)**: Measured locally (Ryzen 5 5600H, Go 1.27.3): 80×24 full RGB gradient render = ~90 µs, 0 allocs; 80×24 uniform style = ~19 µs, 0 allocs; 200×60 full RGB = ~562 µs, 0 allocs. Enforce `0 allocs/op` for steady-state `Step` + `AppendANSI` via `testing.AllocsPerRun`, and track latency with `b.Loop()` + `benchstat`.
6. **API & v0.1 effects (R06–R07)**: 3-method `Effect` interface (`Init`, `Step`, `Reset`), `tarang.New(text, fx, opts...)`, `Sequence`/`Parallel` combinators, `NO_COLOR`/`REDUCED_MOTION` support via `FromEnv()`. Shortlist 7 O(N), 0-alloc effects: `Typewriter`, `Wipe`, `Slide`, `Decrypt`, `Rain`, `Waves`, `ColorShift`.
7. **Quality, testing & harness (R08–R10)**: Enforce idiomatic Go via `docs/STYLE.md` + `golangci-lint v2.15.0` + `scripts/gate.sh`; deterministic golden tests + native `testing.F` fuzzing + headless Bubble Tea tests (skipping untagged `teatest/v2`). Configure OpenCode V2 (`opencode.json`) with `opencode-go/deepseek-v4.1-flash`, immutable prefix instructions (for DeepSeek disk KV cache hits), V2 `permissions`/`agents`/`commands`.

## Conflicts Resolved

- **Pure stdlib vs accurate Unicode width (R02 vs H1)**: Go's stdlib lacks UAX #29 grapheme break and UAX #11 width tables. Taking `github.com/rivo/uniseg v0.4.7` (1 module, 0 transitive deps) beats maintaining thousands of lines of generated Unicode tables.
- **`tview` (`tcell/v2`) vs upstream `tcell/v3` (R03)**: Ship `adapters/bubbletea` in v0.1 and expose `Frame` cell iteration in core; defer `tcell`/`tview` adapters until `tview` settles on `tcell/v3` or dedicated v0.2 sub-modules.
- **OpenCode V1 vs V2 config syntax (R10)**: OpenCode V2 replaced `permission`/`bash`/`task`/`maxSteps` with `permissions`/`shell`/`subagent`/`steps`. All harness files use verified V2 schema.

## Hypotheses Verdict

- **H1** (pure stdlib core, no goroutines/I/O): **Partially confirmed** — core is pure, `dt`-driven, zero goroutines, zero I/O, but takes **1 zero-transitive-dep library (`rivo/uniseg v0.4.7`)** for UAX #29/UAX #11 correctness.
- **H2** (host adapters in separate modules): **Confirmed** — `adapters/bubbletea/go.mod` keeps the root module free of Charm/system deps.
- **H3** (reused cell grids, zero steady-state allocs): **Confirmed** — verified 0 allocs/op at 80×24 and 200×60 in local benchmarks.
- **H4** (deterministic clock & RNG seed): **Confirmed** — `dt` + seeded `math/rand/v2.PCG`, zero `time.Now()` in core.
- **H5** (idle/finished costs nothing): **Confirmed** — adapter stops `tea.Tick` on `Done()`/`Pause()` and caches rendered string.
- **H6** (graceful degradation): **Confirmed** — `NO_COLOR`, `TERM=dumb`, and `REDUCED_MOTION` render static final text cleanly.
