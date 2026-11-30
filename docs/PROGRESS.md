# Tarang Progress

## Phase
Architecture & planning complete (`docs/architecture` branch, PR open). Ready for implementation (`T00`).

## Current Task
Next up: `T00` (`docs/tasks/T00-tooling.md`) — Tooling, CI, linter config, and gate script.

## Done
- Research notes `docs/research/R01-landscape.md` through `R10-harness.md` and `docs/research/SUMMARY.md`.
- ADRs `docs/decisions/0001-name-and-scope.md` through `0007-testing-and-perf-budgets.md`.
- Contracts: `docs/ARCHITECTURE.md`, `docs/API.md`, `docs/PERF-BUDGETS.md` (signatures compile-checked against Go 1.27.3 and `charm.land/bubbletea/v2 v2.2.0`; core microbenchmarks measured locally).
- Implementer harness: `AGENTS.md`, `docs/STYLE.md`, `opencode.json`, `.opencode/agents/{tester,reviewer,perf}.md`, `.opencode/commands/task.md`, `docs/HANDOFF.md`, `docs/REVIEW.md`.
- Executable task pack: `docs/tasks/INDEX.md` and 17 task specs (`T00`–`T12` across M1–M4).
- Adversarial self-review completed and all contract, test-name, RNG-reset, value-receiver, and ADR findings fixed.

## Next
- `M1` (`T00` → `T01` → `T02` → `T03` → `T04` → `T05` → `T05T` || `T05P`)
- `M2` (`T06` → `T06T`)
- `M3` (`T07` || `T08` || `T09` → `T09T` → `T10`)
- `M4` (`T11` → `T12`)

## Blockers
None.

## Decisions
- ADR-0001 through ADR-0007 locked on `docs/architecture` (core sole dep `rivo/uniseg v0.4.7`, separate `adapters/bubbletea` sub-module on `charm.land/bubbletea/v2 v2.2.0`, 7 clean-room v0.1 effects, 0 steady-state alloc hard gate).
