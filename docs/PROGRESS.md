# Tarang Progress

## Phase
M1–M5 complete. v0.1.0 implementation, hardening, and release documentation are in place. M6 examples and documentation polish is complete.

## Current Task
None. Next action is the v0.1.0 tag after milestone review.

## Done
- Architecture & task pack (`docs/architecture`, PR #1): R01–R10, ADR 0001–0007, `ARCHITECTURE.md`, `API.md`, `PERF-BUDGETS.md`, OpenCode V2 harness, 17 tasks (`T00`–`T12`).
- `M1` (`feat/m1-core`, PR #2, CI 4/4 green): `T00` tooling, `T01` color/style/ease, `T02` target/frame, `T03` Sequence/Parallel, `T04` Player/env, `T05` Typewriter + standalone example, `T05T` black-box tests, `T05P` M1 perf audit.
- `M2` (`feat/m2-bubbletea`, PR #3): `T06` independent Bubble Tea v2 adapter sub-module (`charm.land/bubbletea/v2 v2.2.0`) + basic example, `T06T` headless `-race` integration tests.
- `M3` (`feat/m3-effects`, PR #4): `T07` `Wipe`/`Slide`, `T08` `Decrypt`/`Rain`, `T09` `Waves`/`ColorShift`, `T09T` cross-effect conformance matrix + golden fixtures + `TestEffectsZeroAlloc`, `T10` all-effect 80×24 & 200×60 benchmark calibration + pprof audit (`0 allocs/op`, 0 placeholders in `docs/PERF-BUDGETS.md`).
- `M4`: `T11` native fuzz targets (`Target`, ANSI render, player lifecycle) + end-to-end degraded-mode tests for `NO_COLOR`, `REDUCED_MOTION`, and `TERM=dumb`; `T12` README, `CHANGELOG.md`, `LICENSES/`, and runnable godoc examples for core, effects, and the Bubble Tea adapter.
- `M5` (`feat/m5-tte-catalog`): full 38-effect catalog; 31 TTE-inspired effects wired into the conformance matrix, zero-allocation checks, 80x24 and 200x60 benchmarks, degraded-mode tests, README, and `CHANGELOG.md`.
- `M6` (`t3/examples-docs-polish`): practical examples and documentation polish. Standalone example now animates a multi-line banner with ANSI cursor-up redraw and `-effect`/`-text` flags; Bubble Tea examples include replayable `basic`, all-effect `showcase`, and header-plus-menu `splash`; `effects.Names()`/`ByName()` documented; README rewritten for a human audience; `docs/EFFECTS.md` and `docs/INTEGRATION.md` split out of the README; `docs/API.md`, `CHANGELOG.md`, and this file updated.

## Next
- Tag `v0.1.0`.
- v0.2 candidates: dedicated `tcell`/`tview` adapters after the `tcell/v2` vs `tcell/v3` split settles.

## Blockers
None.

## Decisions
- ADR-0001 through ADR-0007 enforced; root `go.mod` holds only `github.com/rivo/uniseg v0.4.7`.
