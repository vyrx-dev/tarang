# R08: Slop vs Maintained Go Code

## Findings

Synthesized from Tier 1 Go standards (Effective Go, Go Code Review Comments, Google Go Style Guide) plus maintenance criteria `[judgment]`:

- **Over-abstraction and ceremony (top AI slop smell)** `[T1]` `[judgment]`:
  - Slop: 1-implementation interfaces (`type FrameRenderer interface`), `Manager`/`Service`/`Factory`/`Helper` structs, empty wrapper packages, premature generics.
  - Maintained Go: "Accept interfaces, return structs" — define interfaces only where multiple real implementations exist (`Effect`, `io.Writer`); keep concrete types concrete `[T1]`.
- **Comments and docstrings** `[T1]` `[judgment]`:
  - Slop: restating obvious code (`// increment i`), banner dividers (`// ======== HELPERS ========`), apologetic/narrative prose, trailing emoji, or stale parameter lists.
  - Maintained Go: doc comments on every exported symbol starting with its exact name (Go Doc Comments convention); inline comments explain *why* (invariants, tricky math, terminal quirks), never *what* `[T1]`.
- **Naming and package design** `[T1]`:
  - Avoid package-name stuttering (`tarang.TarangPlayer` -> `tarang.Player`; `effects.WipeEffect` -> `effects.Wipe`) `[T1]`.
  - No `Get` prefix on getters (`p.Frame()`, not `p.GetFrame()`) `[T1]`.
  - Short, contextual local variable names (`w`, `h`, `dt`, `g`, `i`) in small scopes; descriptive names for wide scopes or exported fields `[T1]`.
- **Error handling** `[T1]`:
  - Return `error` only when a call can genuinely fail (e.g., I/O write); clamp/normalize benign animation inputs (negative `dt`, zero size) instead of forcing error checks in hot render loops `[judgment]`.
  - Lowercase error strings without trailing punctuation; wrap with `fmt.Errorf("...: %w", err)` when adding context; use sentinel `var Err... = errors.New(...)` for matchable errors `[T1]`.
- **Tests** `[T1]` `[judgment]`:
  - Slop: testing trivial getters, tautological assertions, giant copy-pasted test functions, sleeping with `time.Sleep` in unit tests.
  - Maintained Go: table-driven tests (`t.Run`), `t.Helper()` on assertion helpers, zero `time.Sleep` (deterministic `dt` + fake clock), fuzz tests on parsers/segmentation, golden files for rendered frames `[T1]`.
- **Commits, PRs, README, repo hygiene** `[judgment]`:
  - Conventional commits scoped cleanly (`feat(frame): ...`, `test(effects): ...`); small logical commits, no "update files" dumps.
  - README: concise problem statement, 10-line runnable example, install line, no hype buzzwords ("blazing fast", "revolutionary", "production-grade") or wall of decorative emojis.
- **Linter toolchain (`golangci-lint v2.15.0`)** `[T1]`:
  - Uses `version: "2"` config schema (`.golangci.yml`) with `linters.default: standard` plus targeted high-signal linters (`revive`, `gocritic`, `errorlint`, `misspell`, `unconvert`, `unparam`, `prealloc`, `modernize`, `testifylint`-free stdlib `testing`, `usetesting`) and `formatters.enable: [gofmt, goimports]` `[T1]`.

## Recommendation

Codify concrete do/don't rules with short Go examples in `docs/STYLE.md` (<= 120 lines) and enforce mechanical rules automatically via `.golangci.yml` (v2 format) and `scripts/gate.sh`. Enforce human-taste rules (no fluff comments, no buzzwords, no needless abstractions) in the read-only `reviewer` subagent and milestone reviews.

## Sources

- https://go.dev/doc/effective_go (accessed 2026-11-30) `[T1]`
- https://go.dev/wiki/CodeReviewComments (accessed 2026-11-30) `[T1]`
- https://google.github.io/styleguide/go/best-practices (accessed 2026-11-30) `[T1]`
- https://golangci-lint.run/docs/configuration/file/ (accessed 2026-11-30, `golangci-lint v2.15.0`) `[T1]`
