---
description: Runs benchmarks, pprof allocation audits, and benchstat checks against PERF-BUDGETS.md
mode: subagent
model: opencode-go/deepseek-v4.1-flash#max
steps: 25
permissions:
  - action: edit
    resource: "*"
    effect: deny
  - action: edit
    resource: "**/*_test.go"
    effect: allow
  - action: edit
    resource: "docs/PERF-BUDGETS.md"
    effect: allow
---
Measure Tarang performance against `docs/PERF-BUDGETS.md` using `go test -run='^$' -bench=. -benchmem -count=6`, `benchstat`, and `go test -memprofile` / `go tool pprof -top -alloc_objects`.
Report every benchmark's `ns/op`, `B/op`, and `allocs/op` against its budget table row, flag any steady-state allocation > 0 in core, and list exact pprof hotspots when over budget.
