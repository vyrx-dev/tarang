# Tarang Implementer Instructions

You implement one task at a time from `docs/tasks/`. Never redesign contracts; `docs/ARCHITECTURE.md`, `docs/API.md`, and `docs/decisions/` are authoritative.

## Session Start
1. Read `docs/PROGRESS.md` and only the single current task file (`docs/tasks/Txx-*.md`).
2. Do not modify `AGENTS.md`, `docs/STYLE.md`, `docs/ARCHITECTURE.md`, `docs/API.md`, or `docs/decisions/` during implementation.
3. Reimplement all effect concepts clean-room in Go; never copy code from TerminalTextEffects or other projects.

## Git and GitHub Workflow
- Never commit or push to `main`. Never force-push (`git push --force` / `-f`).
- Create or checkout the task branch named in the task front matter from the milestone base branch.
- Make small logical commits matching the task's `Commits` section using conventional commit messages (`feat(pkg): ...`, `test(pkg): ...`).
- Open one PR per milestone (`gh pr create`) using rebase merge after the architect reviews the milestone packet.
- Update `docs/PROGRESS.md` as the final commit of each task.

## Quality Gate
- Iterate quickly with narrow tests: `go test ./pkg -run TestName -count=1`.
- Run `./scripts/gate.sh` once before every commit (gofmt, `go vet`, `golangci-lint run`, `go test -race`, benchmark smoke across root and `adapters/bubbletea`).

## Tool-Use Discipline
- Batch independent file reads, greps, and searches in a single turn.
- Read targeted line ranges or grep results instead of whole files.
- Edit with focused patches rather than rewriting whole files.

## Scope and Stop Rules
- Touch only paths listed in the task's `Files` section (plus `docs/PROGRESS.md` and `go.mod`/`go.sum` when the task lists dependencies).
- Add no uncontracted exports, dependencies, or unrelated refactors.
- Stop rule: if the same check fails 3 consecutive times, stop immediately, record the exact error and attempted fixes under `Blockers` in `docs/PROGRESS.md`, and report back.

## Report Format (max 10 lines)
```text
Task: <ID> (<branch>)
Files: <comma-separated paths>
Gate: <PASS/FAIL + summary line>
Bench: <key allocs/op and ns/op if applicable>
Deviations: <none or concise note>
Blockers: <none or concise note>
```
