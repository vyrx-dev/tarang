---
id: T12
title: README, godoc examples, and CHANGELOG for v0.1
branch: feat/m4-release
depends: [T11]
effort: high
parallel_safe: false
---
## Goal
Write a concise, human-maintained `README.md`, runnable godoc `Example*` tests, and `CHANGELOG.md` for `v0.1.0`.

## Contract
`docs/API.md`; `docs/STYLE.md` §3, §7; ADR-0001.

## Files
- modify `README.md`: concise problem statement, install commands, 10-line standalone & Bubble Tea v2 examples, effect list, accessibility note, license
- create `example_test.go`: `package tarang_test` runnable `ExampleNew`, `ExampleSequence`, `ExampleParallel`, `ExampleFromEnv` with `// Output:` assertions
- create `CHANGELOG.md`: Keep a Changelog entry for `v0.1.0`

## Behavior
1. `README.md` rules (strictly per `docs/STYLE.md`):
   - Plain, direct, human-maintained tone. Zero hype words ("blazing fast", "revolutionary", "production-grade", "game-changing"), zero decorative emoji.
   - Include: 2-sentence description of Tarang, `go get github.com/vyrx-dev/tarang` + Bubble Tea adapter install, standalone and Bubble Tea v2 quickstarts matching `docs/API.md`, table of the 7 v0.1 effects, `NO_COLOR`/`REDUCED_MOTION` support, measured performance summary (citing `docs/PERF-BUDGETS.md`), MIT license.
2. `example_test.go`:
   - Every `Example*` function compiles, runs under `go test`, and has a deterministic `// Output:` block using `ProfileNone` and fixed `seed`/`dt` so `go test` verifies the exact rendered text.
3. `CHANGELOG.md`:
   - Document `v0.1.0` additions accurately with no invented features.

## Acceptance tests
`go test -run Example -count=1 .` runs all 4 examples and verifies every `// Output:` block.

## Benchmarks and budgets
No runtime code changes; `./scripts/gate.sh` passes unchanged.

## Dependencies
None.

## Commits
1. `docs(examples): add runnable godoc Example tests`: `example_test.go`
2. `docs(release): add README.md and CHANGELOG.md for v0.1.0`: `README.md`, `CHANGELOG.md`

## Verify
`go test -run Example -count=1 .` passes; `go doc github.com/vyrx-dev/tarang` renders cleanly; `./scripts/gate.sh` passes.

## Out of scope
No API changes, no new dependencies, no edits to `docs/ARCHITECTURE.md` or `docs/API.md`.
