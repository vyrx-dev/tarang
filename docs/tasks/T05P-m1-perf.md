---
id: T05P
title: M1 baseline benchmark and allocation audit
branch: feat/m1-perf
depends: [T05]
effort: max
parallel_safe: true
---
## Goal
Run the `perf` subagent to audit M1 allocations with `pprof`, verify `Frame`/`Player`/`Typewriter` budgets, and capture the M1 `benchstat` baseline.

## Contract
`docs/PERF-BUDGETS.md`; ADR-0007.

## Files
- modify `effects/typewriter_test.go`: ensure `BenchmarkTypewriter80x24` and `BenchmarkTypewriter200x60` exist using `for b.Loop()`

## Behavior
1. Run `go test -run='^$' -bench=. -benchmem -count=6 . ./effects ./ease`.
2. Run `go test -run='^$' -bench=BenchmarkTypewriter80x24 -memprofile=/tmp/m1-mem.prof ./effects && go tool pprof -top -alloc_objects /tmp/m1-mem.prof`.
3. Confirm `0 allocs/op` for `Frame.AppendANSI`, `Player.View` (cached), `Player.Advance` (idle), and `Typewriter` step+`AppendANSI` at 80×24 and 200×60.
4. Record measured M1 numbers in the task report (do not edit `docs/PERF-BUDGETS.md` placeholders until `T10` calibrates all 7 effects).

## Acceptance tests
All M1 benchmarks run with `0 allocs/op` on core steady-state paths and `<= 1 alloc/op` on `BenchmarkPlayerViewDirty80x24`.

## Benchmarks and budgets
- `BenchmarkFrameAppendANSI80x24Uniform`: `0 allocs/op`, `<= 40,000 ns/op`
- `BenchmarkFrameAppendANSI80x24Gradient`: `0 allocs/op`, `<= 180,000 ns/op`
- `BenchmarkFrameAppendANSI200x60Gradient`: `0 allocs/op`, `<= 1,100,000 ns/op`
- `BenchmarkTypewriter80x24`: `0 allocs/op`, `<= 250,000 ns/op`

## Dependencies
None.

## Commits
1. `perf(m1): add 200x60 Typewriter benchmark and verify M1 allocation budgets`: `effects/typewriter_test.go`

## Verify
`go test -run='^$' -bench=. -benchmem -count=3 . ./effects ./ease` meets all M1 alloc budgets; `./scripts/gate.sh` passes.

## Out of scope
No production code refactors unless a budget is violated (if violated, stop and report the pprof hotspot).
