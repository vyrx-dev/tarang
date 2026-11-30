# Tarang Progress

## Phase
M1 implementation in progress: T00 tooling, T01 primitives, T02 target/frame, T03 effect combinators, T04 Player/env, and T05 Typewriter/standalone are complete; M1 tests and perf calibration next.

## Current Task
Next up: `T05T` (`docs/tasks/T05T-m1-blackbox-tests.md`) and `T05P` (`docs/tasks/T05P-m1-perf.md`) — M1 black-box tests and perf calibration.

## Done
- Research notes `docs/research/R01-landscape.md` through `R10-harness.md` and `docs/research/SUMMARY.md`.
- ADRs `docs/decisions/0001-name-and-scope.md` through `0007-testing-and-perf-budgets.md`.
- Contracts: `docs/ARCHITECTURE.md`, `docs/API.md`, `docs/PERF-BUDGETS.md` (signatures compile-checked against Go 1.27.3 and `charm.land/bubbletea/v2 v2.2.0`; core microbenchmarks measured locally).
- Implementer harness: `AGENTS.md`, `docs/STYLE.md`, `opencode.json`, `.opencode/agents/{tester,reviewer,perf}.md`, `.opencode/commands/task.md`, `docs/HANDOFF.md`, `docs/REVIEW.md`.
- Executable task pack: `docs/tasks/INDEX.md` and 17 task specs (`T00`–`T12` across M1–M4).
- Adversarial self-review completed and all contract, test-name, RNG-reset, value-receiver, and ADR findings fixed.
- `T00` tooling: `.gitignore`, `.golangci.yml` (v2), executable `scripts/gate.sh`, cross-platform CI workflow, and `doc.go`; `golangci-lint config verify` and `./scripts/gate.sh` exit 0.
- `T01` primitives: `color.go` (`Color`, `RGB`, `Hex`, `MustHex`, `Lerp`, `ToANSI256`, `ToANSI16`, `ColorProfile`, `Gradient`), `style.go` (`Attr`, `Style`), and `ease/ease.go` (10 curves); `./scripts/gate.sh` passes with 0 lint issues, 0 allocs/op, and `go test . ./ease -race -count=1` green.
- `T02` target/frame: `target.go` (`Glyph`, `Target`, `ParseTarget` via `rivo/uniseg v0.4.7`) and `frame.go` (`Cell`, `Frame`, wide-cell invariants, canonical SGR with palette-index dedup); `./scripts/gate.sh` passes with 0 lint issues and 0 allocs/op, benchmarks 27.5/79.9/0.52 µs for 80x24 uniform, 80x24 gradient, and 200x60 gradient.
- `T03` effect combinators: `effect.go` (`Effect`, nil-filtering `Sequence` and `Parallel`, reusable per-child scratch frames, wide-cell-safe compositing) and `effect_test.go` (acceptance, nil/empty/reset/wide-cell/transparency cases, zero-alloc checks); `./scripts/gate.sh` passes with 0 lint issues and 0 allocs/op, benchmarks 88.8 ns/op `Sequence.Step` and 126.2 ns/op `Parallel.Step`.
- `T04` player/env: `env.go` (`EnvOptions` for `NO_COLOR`, `REDUCED_MOTION`, `TERM=dumb`; `FromEnv`) and `player.go` (`Option`/`With*`, `New`, clamped `Advance`, dirty-flag `View` caching, `Resize`/`Reset`/`SetText`, static and reduced-motion drawing); `./scripts/gate.sh` passes with 0 lint issues and 0 allocs/op, benchmarks 1.9 ns cached `View`, 2.5 ns idle `Advance`, and 28.7 µs dirty 80x24 `View`.
- `T05` Typewriter/standalone: `effects/common.go` (`Direction`, `defaultGradient`, `dirNorm`, `finalColor`, `newRNG`), `effects/typewriter.go` (defaults 800ms/`▌`/cyan-pink gradient, clamped progress, cursor head, `Reset`), `effects/typewriter_test.go` (progression, golden ANSI, zero-alloc, defaults, edge cases), and `examples/standalone/main.go`; `./scripts/gate.sh` passes with 0 lint issues and 0 allocs/op, `BenchmarkTypewriter80x24` at 33.0 µs/op.

## Next
- `M1` (`T00` done → `T01` done → `T02` done → `T03` done → `T04` done → `T05` done → `T05T` || `T05P`)
- `M2` (`T06` → `T06T`)
- `M3` (`T07` || `T08` || `T09` → `T09T` → `T10`)
- `M4` (`T11` → `T12`)

## Blockers
None.

## Decisions
- ADR-0001 through ADR-0007 locked on `docs/architecture` (core sole dep `rivo/uniseg v0.4.7`, separate `adapters/bubbletea` sub-module on `charm.land/bubbletea/v2 v2.2.0`, 7 clean-room v0.1 effects, 0 steady-state alloc hard gate).
