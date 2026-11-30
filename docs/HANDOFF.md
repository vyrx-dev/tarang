# Implementer Handoff Guide (OpenCode + DeepSeek V4.1 Flash)

## Operating Rules
- **Model**: `opencode-go/deepseek-v4.1-flash` (direct API ID: `deepseek-flash`).
- **Reasoning effort**: default `high` (`#high`) for standard implementation tasks; switch to `max` (`#max`) for tasks marked `effort: max` in `docs/tasks/INDEX.md` (frame buffer SGR/wide-cell invariants, effect zero-alloc tuning, fuzz/hardening, perf calibration).
- **Sampling**: leave all sampling parameters at DeepSeek's documented defaults (in thinking mode `temperature`/`penalties` are ignored and `top_p` is clamped to `0.95-1.0`).
- **Session hygiene & prefix cache**: run **one fresh session per task**, back-to-back, without editing `AGENTS.md`, `docs/STYLE.md`, `docs/ARCHITECTURE.md`, or `docs/API.md`. DeepSeek's disk KV cache persists the shared prefix across consecutive sessions automatically.

## 1. Kickoff Prompt (Task T00)
```text
/task T00-tooling.md
```
Or without slash commands:
```text
Read docs/PROGRESS.md and docs/tasks/T00-tooling.md. Execute T00 strictly as specified, run ./scripts/gate.sh, commit per Commits, update docs/PROGRESS.md, and reply in the AGENTS.md report format.
```

## 2. Per-Task Prompt (Standard `effort: high`)
```text
/task <Txx-slug.md>
```
For `effort: max` tasks (`T02`, `T05P`, `T10`, `T11`), select model `opencode-go/deepseek-v4.1-flash#max` (or `opencode run --model opencode-go/deepseek-v4.1-flash#max`) before running:
```text
Read docs/PROGRESS.md and docs/tasks/<Txx-slug.md>. Follow every contract and acceptance test strictly, run ./scripts/gate.sh, commit per Commits, update docs/PROGRESS.md, and reply in the AGENTS.md report format.
```

## 3. Resume After Context Loss
```text
Read docs/PROGRESS.md, run `git status -sb` and `git log -n 5 --oneline`, then read only the active task file in docs/tasks/. Resume from the first incomplete step without redoing committed work.
```

## 4. Recovery When a Task Fails or Hits the 3-Strike Stop Rule
```text
Read docs/PROGRESS.md (especially Blockers) and docs/tasks/<Txx-slug.md>. Run `git diff` and the failing test command only. Diagnose the root cause before editing; do not widen scope or alter contracts. If a contract itself is contradictory, stop and report the exact conflict for the architect.
```

## 5. Subagent Prompts (Per Milestone)
- **Black-box tester**: `Use the tester subagent to execute docs/tasks/<Txx-test-slug.md>.`
- **Performance auditor**: `Use the perf subagent to execute docs/tasks/<Txx-perf-slug.md>.`
- **Read-only diff review**: `Use the reviewer subagent to review git diff main...HEAD against docs/STYLE.md, docs/ARCHITECTURE.md, and docs/decisions/.`

## 6. Review Packet to Bring Back to the Architect (Gemini 4 Neon)
After finishing a milestone and opening its PR, paste this packet to the architect:
```text
Milestone: <M1/M2/M3/M4>
PR: <URL>
git diff --stat main...HEAD:
<output>

./scripts/gate.sh output:
<output>

Benchmarks / benchstat:
<output>

Reviewer subagent verdict:
<PASS or CHANGES summary>
```
