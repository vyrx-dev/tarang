# ADR-0007: Testing Strategy and Performance Budgets

## Context
Tarang's top priority is performance without host jank, paired with deterministic visual correctness across Unicode edge cases and Linux/macOS/Windows terminals.

## Decision
- **Deterministic golden tests**: Use stdlib `testing` (zero external assertion libraries) with `testdata/*.golden` fixtures updated only via `-update`, fixed `seed`, and fixed `dt`.
- **Hard allocation tests**: Enforce steady-state `0 allocs/op` (core `Advance` + `AppendANSI`) and `0 allocs/op` (idle/cached `View()`) via deterministic `testing.AllocsPerRun` tests in `go test`.
- **Fuzzing**: Ship native Go `testing.F` targets (`FuzzParseTarget`, `FuzzRenderANSI`, `FuzzPlayerLifecycle`) run as regression seeds in `go test` and fuzz-timed in hardening/CI.
- **Bubble Tea adapter tests**: Drive `Model.Init`/`Update`/`View` directly with an injected fake clock + headless `tea.NewProgram` integration test; do not depend on untagged `charmbracelet/x/exp/teatest/v2`.
- **Benchmarks & CI**: Use `testing.B.Loop()` + `-benchmem` for all benchmarks in `docs/PERF-BUDGETS.md` and `golang.org/x/perf/cmd/benchstat` (`-count=6`) for comparisons. CI runs Linux, macOS, and Windows with `-race`, `golangci-lint v2`, allocation tests, and benchmark smoke.

## Consequences
- Allocation regressions fail CI deterministically with zero VM-timing flakiness.
- Wall-clock latency budgets are tracked with `benchstat` and verified on calibrated baselines.

## Alternatives Rejected
- **Hard wall-clock `ns/op` assertions inside `go test`**: Flaky on shared GitHub Actions runners.
- **`testify` + `teatest/v2`**: Adds unnecessary or unstable test dependencies.

## Research
- [R05: Performance](../research/R05-performance.md), [R08: Style](../research/R08-style-slop.md), [R09: Testing](../research/R09-testing.md)
