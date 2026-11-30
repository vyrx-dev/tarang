# Tarang Progress

## Phase
M1–M3 complete (PRs #1–#4 open). Starting M4 hardening & v0.1 release (`T11` → `T12`).

## Current Task
Next up: `T11` (`docs/tasks/T11-hardening-fuzz.md`) — Fuzzing, degraded-mode E2E, and allocation hardening.

## Done
- Architecture & task pack (`docs/architecture`, PR #1): R01–R10, ADR 0001–0007, `ARCHITECTURE.md`, `API.md`, `PERF-BUDGETS.md`, OpenCode V2 harness, 17 tasks (`T00`–`T12`).
- `M1` (`feat/m1-core`, PR #2, CI 4/4 green): `T00` tooling, `T01` color/style/ease, `T02` target/frame, `T03` Sequence/Parallel, `T04` Player/env, `T05` Typewriter + standalone example, `T05T` black-box tests, `T05P` M1 perf audit.
- `M2` (`feat/m2-bubbletea`, PR #3): `T06` independent Bubble Tea v2 adapter sub-module (`charm.land/bubbletea/v2 v2.2.0`) + basic example, `T06T` headless `-race` integration tests.
- `M3` (`feat/m3-effects`, PR #4): `T07` `Wipe`/`Slide`, `T08` `Decrypt`/`Rain`, `T09` `Waves`/`ColorShift`, `T09T` cross-effect conformance matrix + golden fixtures + `TestEffectsZeroAlloc`, `T10` all-effect 80×24 & 200×60 benchmark calibration + pprof audit (`0 allocs/op`, 0 placeholders in `docs/PERF-BUDGETS.md`).

## Next
- `M4`: `T11` (fuzzing + degraded E2E) → `T12` (README, `LICENSES/`, godoc examples, CHANGELOG)

## Blockers
None.

## Decisions
- ADR-0001 through ADR-0007 enforced; root `go.mod` holds only `github.com/rivo/uniseg v0.4.7`.
