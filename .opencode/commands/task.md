---
description: Execute a single Tarang task file from docs/tasks/
agent: build
model: opencode-go/deepseek-v4.1-flash#high
---
Read `docs/PROGRESS.md` and `docs/tasks/$1`.
Verify all prerequisite tasks in `depends` are complete.
Implement only the files listed in `Files`, satisfy all `Acceptance tests`, `Behavior`, and `Benchmarks and budgets`, run `./scripts/gate.sh`, commit per `Commits`, update `docs/PROGRESS.md`, and reply using the report format in `AGENTS.md`.
