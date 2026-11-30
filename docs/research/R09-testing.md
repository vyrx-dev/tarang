# R09: Testing Strategy

## Findings

- **Deterministic unit & golden frame testing**:
  - Because `Player.Advance(dt)` is pure and `Effect.Init(target, seed)` uses a seeded `math/rand/v2.PCG`, every animation frame at `(text, effect, size, seed, profile, elapsed)` is 100% deterministic across Linux, macOS, and Windows `[T1]`.
  - Golden fixtures in `testdata/*.golden` (updated only via `-update` test flag, never silently) verify exact ANSI escape sequences and plain-text layouts at key timestamps (`t=0`, midpoint, completion) `[T1]`.
  - Avoid external assertion frameworks (e.g., `testify`); pure stdlib `testing` + `t.Helper()` keeps zero test-only dependencies in core `[judgment]`.
- **Fuzzing Unicode, width, and resizing**:
  - Go's native `testing.F` fuzzing (`go test -fuzz=... -fuzztime=15s`) integrates directly into `go test` with zero dependencies `[T1]`.
  - High-value fuzz targets:
    1. `FuzzParseTarget`: arbitrary UTF-8 (invalid bytes, combining marks, ZWJ emoji, CJK, tabs, `\r\n`, control chars, NUL) never panics, every cell width is `0/1/2`, wide cells always pair with a continuation cell (`width == 0`), and line widths never exceed frame bounds.
    2. `FuzzRenderANSI`: arbitrary cell grids never panic, never leave unterminated SGR at line end (last SGR on any styled line is `\x1b[0m`), and `ProfileNone` with `Attr == 0` emits zero `\x1b` bytes.
    3. `FuzzPlayerLifecycle`: random sequences of `Advance(dt)`, `Resize(w, h)`, `Pause`, `Resume`, `Reset`, `SetText` never panic or leak out-of-bounds indices.
- **Bubble Tea v2 adapter testing (`teatest/v2`)**:
  - `github.com/charmbracelet/x/exp/teatest/v2` exists on `charmbracelet/x` (`NewTestModel`, `WithInitialTermSize`, `Send`, `FinalModel`, `Output`), but its `go.mod` still pins `v2.0.0-rc.1` and has no stable semver tag yet `[T1]`.
  - Directly driving `Model.Init()`, `Model.Update(msg)`, and `Model.View()` with injected clock + synthetic `tea.WindowSizeMsg` / tick messages tests the Bubble Tea adapter deterministically with zero flakiness and no unstable experimental dependency `[judgment]`. (Optional integration test can run a headless `tea.NewProgram(m, tea.WithoutRenderer(), tea.WithInput(nil))`.)
- **Race detector & cross-platform CI**:
  - Run `go test -race ./...` on every PR and in `scripts/gate.sh` `[T1]`.
  - GitHub Actions matrix: `ubuntu-latest`, `macos-latest`, `windows-latest` running `go test -race ./...` (plus `adapters/bubbletea`) so path/newline/env behavior is verified on all three OSes `[T1]`.
- **Benchmarks and CI noise handling**:
  - `testing.B.Loop()` + `-benchmem` checks `allocs/op` cleanly `[T1]`.
  - `golang.org/x/perf/cmd/benchstat` compares baseline vs PR benchmark files (`-count=6`) `[T1]`.
  - Because shared CI VMs exhibit 10–30% latency variance, CI enforces **exact `allocs/op` budgets** via `testing.AllocsPerRun` tests (deterministic, zero CI noise!) plus a benchmark smoke run, while wall-clock `ns/op` regressions are checked via `benchstat` locally and reported on PRs `[judgment]`.

## Recommendation

Combine (1) deterministic table-driven tests and `-update`-gated golden ANSI fixtures, (2) `testing.AllocsPerRun` hard assertions for 0-alloc contracts, (3) native `testing.F` fuzz targets for Unicode/ANSI/lifecycle invariants, (4) pure-Go `Update`/`View` + headless `tea.Program` tests for the Bubble Tea adapter (avoiding untagged `teatest/v2`), and (5) `b.Loop()` + `benchstat` for performance tracking.

## Sources

- https://go.dev/doc/security/fuzz/ (accessed 2026-11-30) `[T1]`
- `go doc testing.B.Loop` and `go doc testing.AllocsPerRun` (Go 1.27.3, accessed 2026-11-30) `[T1]`
- https://pkg.go.dev/golang.org/x/perf/cmd/benchstat (accessed 2026-11-30) `[T1]`
- https://github.com/charmbracelet/x/tree/main/exp/teatest/v2 (accessed 2026-11-30, `go.mod`, `teatest.go`) `[T1]`
