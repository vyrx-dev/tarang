---
id: T06T
title: M2 Bubble Tea integration tests and perf check
branch: feat/m2-tests
depends: [T06]
effort: high
parallel_safe: false
---
## Goal
Run the `tester` subagent to add black-box Bubble Tea v2 integration tests (multi-instance isolation, headless `tea.NewProgram`, `WindowSizeMsg`, `WithAutoEnv`) and verify M2 benchmarks.

## Contract
`docs/ARCHITECTURE.md` §2.7; `docs/API.md`; `docs/PERF-BUDGETS.md`.

## Files
- create `adapters/bubbletea/integration_test.go`: `package bubbletea_test` black-box and headless program tests

## Behavior
Cover:
1. Two simultaneous `Model` instances in one parent `tea.Model`: ticks from instance A never advance instance B.
2. `Pause()` discards an in-flight `TickMsg`; `Resume()` restarts ticking; `Reset()` and `SetText()` restart cleanly.
3. `WithAutoResize(true)` resizes on `tea.WindowSizeMsg`; default `WithAutoResize(false)` ignores `tea.WindowSizeMsg`.
4. `WithAutoEnv()` with `t.Setenv("REDUCED_MOTION", "1")` causes `Init()` to return `nil` immediately (`Done() == true`, zero ticks).
5. Headless `tea.NewProgram(parent, tea.WithoutRenderer(), tea.WithInput(nil))` runs until `DoneMsg` triggers `tea.Quit` cleanly with `-race` and zero goroutine leaks (completes within 2 seconds).

## Acceptance tests
All cases above pass under `(cd adapters/bubbletea && go test -race -count=1 ./...)` without `time.Sleep`.

## Benchmarks and budgets
Verify `BenchmarkModelUnrelatedMsg` (`0 allocs/op`, `<= 100 ns/op`) and `BenchmarkModelTick80x24` (`<= 3 allocs/op`, `<= 300,000 ns/op`).

## Dependencies
None.

## Commits
1. `test(bubbletea): add headless integration and multi-instance tests`: `adapters/bubbletea/integration_test.go`

## Verify
`./scripts/gate.sh` passes across both root and `adapters/bubbletea`.

## Out of scope
No edits to production files.
