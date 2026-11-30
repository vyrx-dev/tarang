---
id: T10
title: M3 all-effect benchmark calibration and pprof audit
branch: feat/m3-perf
depends: [T09T]
effort: max
parallel_safe: false
---
## Goal
Run the `perf` subagent to implement `BenchmarkEffectStep80x24/<name>` and `BenchmarkEffectStep200x60/<name>` for all 7 effects, run `pprof` allocation audits, and replace `[placeholder]` values in `docs/PERF-BUDGETS.md` with calibrated reference measurements.

## Contract
`docs/PERF-BUDGETS.md`; ADR-0007.

## Files
- create `effects/bench_test.go`: `BenchmarkEffectStep80x24/<name>` and `BenchmarkEffectStep200x60/<name>` for all 7 effects using `for b.Loop()`
- modify `docs/PERF-BUDGETS.md`: replace every `[placeholder]` row with measured reference numbers + hardware/Go version metadata

## Behavior
1. Benchmark input: 80×24 text grid (24 lines of 80 ASCII/Unicode characters) and 200×60 grid; preallocated `dst []byte` buffer; inside `for b.Loop()` call `p.Advance(16*time.Millisecond)` (resetting before loop or when `p.Done()`) and `dst = p.AppendANSI(dst[:0])`.
2. Run `go test -run='^$' -bench=. -benchmem -count=6 . ./effects` and `adapters/bubbletea`.
3. Run `go test -run='^$' -bench=BenchmarkEffectStep80x24 -memprofile=/tmp/m3-mem.prof ./effects && go tool pprof -top -alloc_objects /tmp/m3-mem.prof`.
4. Verify `0 allocs/op` for all 7 effects at both 80×24 and 200×60. If any effect allocates, report the exact pprof stack trace under `Blockers` and do not waive the budget.
5. Update `docs/PERF-BUDGETS.md` replacing `[placeholder]` statuses with measured reference baselines (`2×` headroom for target `ns/op`, exact `0` hard CI ceiling for `allocs/op`).

## Acceptance tests
Zero `[placeholder]` strings remain in `docs/PERF-BUDGETS.md`; every benchmark in `docs/PERF-BUDGETS.md` exists and runs cleanly.

## Benchmarks and budgets
- `BenchmarkEffectStep80x24/<name>`: `0 allocs/op`, calibrated `ns/op` (`<= 250,000` target)
- `BenchmarkEffectStep200x60/<name>`: `0 allocs/op`, calibrated `ns/op` (`<= 1,500,000` target)

## Dependencies
None.

## Commits
1. `perf(effects): add 80x24 and 200x60 benchmarks for all v0.1 effects`: `effects/bench_test.go`
2. `docs(perf): calibrate PERF-BUDGETS.md from measured baselines`: `docs/PERF-BUDGETS.md`

## Verify
`go test -run='^$' -bench=BenchmarkEffectStep -benchmem -count=3 ./effects` reports `0 allocs/op` for every sub-benchmark; `! grep -q placeholder docs/PERF-BUDGETS.md`; `./scripts/gate.sh` passes.

## Out of scope
No production code changes unless authorized after reporting a pprof violation.
