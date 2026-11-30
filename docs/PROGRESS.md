# Tarang Progress

## Phase
M1 complete (`feat/m1-core` PR open). Launching M2 (`T06`) and M3 (`T07`–`T09`) in parallel.

## Current Task
In progress: `T06` (Bubble Tea v2 adapter) || `T07` (`Wipe`/`Slide`) || `T08` (`Decrypt`/`Rain`) || `T09` (`Waves`/`ColorShift`).

## Done
- Architecture & task pack (`docs/architecture`, PR #1): R01–R10, ADR 0001–0007, `ARCHITECTURE.md`, `API.md`, `PERF-BUDGETS.md`, OpenCode V2 harness, 17 task specs (`T00`–`T12`).
- `T00` tooling: `.gitignore`, `.golangci.yml` (v2), `scripts/gate.sh`, cross-platform CI, `doc.go`.
- `T01` primitives: `color.go`, `style.go`, `ease/ease.go` (0 allocs/op, 10 easing curves).
- `T02` target/frame: `target.go` (`rivo/uniseg v0.4.7`), `frame.go` (wide-cell invariants, canonical SGR, 0 allocs/op).
- `T03` combinators: `effect.go` (`Effect`, `Sequence`, `Parallel`, 0 allocs/op).
- `T04` player/env: `env.go`, `player.go` (dirty-flag `View()` cache, zero-alloc `AppendANSI`/`WriteANSI`, zero-cost idle/done).
- `T05` typewriter: `effects/common.go`, `effects/typewriter.go`, `examples/standalone/main.go` (34 µs 80×24, 0 allocs/op).
- `T05T` black-box tests: `tarang_blackbox_test.go`, `testdata/typewriter_amit.golden`.
- `T05P` M1 perf audit: `BenchmarkTypewriter200x60` (220 µs, 0 allocs/op), pprof confirms 0 tarang/effects allocations.

## Next
- `M2`: `T06` → `T06T`
- `M3`: (`T07` || `T08` || `T09`) → `T09T` → `T10`
- `M4`: `T11` → `T12`

## Blockers
None.

## Decisions
- ADR-0001 through ADR-0007 enforced; root `go.mod` contains only `github.com/rivo/uniseg v0.4.7`.
