# R10: Implementer Harness (OpenCode + DeepSeek V4.1 Flash)

## Findings

Verified directly against OpenCode V2 docs (`opencode.ai/docs/*`, schema `https://opencode.ai/config.json`), live OpenCode model catalog (`orchestrator_capabilities`), and DeepSeek API docs (`api-docs.deepseek.com`) on `2026-11-30` `[T1]`.

- **DeepSeek V4.1 Flash specs & parameters** `[T1]`:
  - Direct DeepSeek API model ID: `deepseek-flash` (display name `DeepSeek-V4.1-Flash`).
  - OpenCode catalog model ID (verified via `orchestrator_capabilities`): `opencode-go/deepseek-v4.1-flash` with `variant` in `["low", "high", "max"]` (also `opencode/deepseek-v4.1-flash-free`, default `high`).
  - Limits: `1,048,576` context window, `393,216` max output tokens; thinking mode enabled by default at effort `high` (`low` / `high` / `max`).
  - Sampling in thinking mode: `temperature`, `presence_penalty`, `frequency_penalty` have no effect; `top_p` effective range is `0.95–1.0` (values `< 0.95` clamped to `0.95`). Do not set custom sampling values; use provider defaults.
- **DeepSeek Context Caching (`kv_cache`)** `[T1]`:
  - Disk context caching is enabled automatically for all requests.
  - Due to Sliding Window Attention, cached prefixes are persisted as discrete units at: (1) request boundaries, (2) common-prefix detection across requests (request 1 `A+B`, request 2 `A+C` persists `A`, request 3+ `A+D` hits `A`), and (3) fixed token intervals.
  - Consequence: keeping the instruction prefix (`AGENTS.md` + `docs/STYLE.md` + `docs/ARCHITECTURE.md` + `docs/API.md`) **strictly byte-identical** across fresh per-task sessions lets DeepSeek detect and persist the common prefix `A`, maximizing cache hits when tasks run back-to-back `[T1]`.
- **OpenCode V2 config schema (`opencode.json`)** `[T1]`:
  - Uses `"$schema": "https://opencode.ai/config.json"`.
  - **V2 breaking changes vs V1** (must use V2 names): `permissions` (ordered array of `{action, resource, effect}`, last match wins; not `permission`), `shell` (not `bash`), `subagent` (not `task`), `agents` (not `agent`), `commands` (not `command`), `steps` (not `maxSteps`), `system` (not `prompt`), `disabled` (not `disable`). Legacy fields `temperature`, `top_p`, `prompt`, `permission`, `tools`, `disable`, `maxSteps` are deprecated/disallowed in V2 `[T1]`.
  - `model`: root `model` uses `"opencode-go/deepseek-v4.1-flash"` (root does not retain `#variant`; agent/command `model` supports `#high` / `#max`) `[T1]`.
  - `instructions`: array of additional files loaded after auto-discovered `AGENTS.md`. Do NOT list `AGENTS.md` inside `instructions` (OpenCode loads `AGENTS.md` automatically in step 4 before `instructions`) `[T1]`. Put `["docs/STYLE.md", "docs/ARCHITECTURE.md", "docs/API.md"]` in `instructions`.
  - `permissions`: ordered list where last matching rule wins. Deny `git push --force*`, `git push -f*`, `git push *--force*`, `git push origin main*`, `git push * main*`, `git push * :*` `[T1]`.
  - Agent `steps`: positive integer cap (e.g. `40` for primary `build`, `25` for `tester`/`perf`, `15` for `reviewer`) `[T1]`.
- **Agents (`.opencode/agents/*.md`) and Commands (`.opencode/commands/*.md`)** `[T1]`:
  - Agent Markdown frontmatter supports `description`, `mode` (`primary`/`subagent`/`all`), `model` (`provider/model#variant`), `steps`, `permissions`; Markdown body is the system prompt.
  - Command Markdown frontmatter supports `description`, `agent`, `model`, `subagent`; body is the prompt template with `$ARGUMENTS` or `$1`.
- **Gemini 4 Neon verification**:
  - Announcement confirmed at `https://blog.google/innovation-and-ai/models-and-research/gemini-models/introducing-gemini-4-neon/` `[T2]`.

## Recommendation

Write a valid OpenCode V2 `opencode.json` targeting `opencode-go/deepseek-v4.1-flash`, auto-loading `AGENTS.md` plus `instructions: ["docs/STYLE.md", "docs/ARCHITECTURE.md", "docs/API.md"]`, denying force-push and pushes to `main`, overriding `build` with `steps: 45` and `model: "opencode-go/deepseek-v4.1-flash#high"`, and adding three lean subagents (`.opencode/agents/tester.md`, `reviewer.md`, `perf.md`) plus `.opencode/commands/task.md`.

## Sources

- https://api-docs.deepseek.com/guides/thinking_mode (accessed 2026-11-30) `[T1]`
- https://api-docs.deepseek.com/guides/kv_cache (accessed 2026-11-30) `[T1]`
- https://api-docs.deepseek.com/api/list-models.md (accessed 2026-11-30) `[T1]`
- https://opencode.ai/docs/config/ and https://opencode.ai/config.json (accessed 2026-11-30, OpenCode V2) `[T1]`
- https://opencode.ai/docs/agents/ (accessed 2026-11-30) `[T1]`
- https://opencode.ai/docs/commands/ (accessed 2026-11-30) `[T1]`
- https://opencode.ai/docs/permissions/ (accessed 2026-11-30) `[T1]`
- https://opencode.ai/docs/models/ (accessed 2026-11-30) `[T1]`
- https://opencode.ai/docs/instructions/ (accessed 2026-11-30) `[T1]`
- Live OpenCode model catalog via `orchestrator_capabilities` (accessed 2026-11-30) `[T1]`
- https://blog.google/innovation-and-ai/models-and-research/gemini-models/introducing-gemini-4-neon/ (accessed 2026-11-30) `[T2]`
