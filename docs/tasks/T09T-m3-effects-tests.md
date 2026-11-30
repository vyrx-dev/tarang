---
id: T09T
title: M3 cross-effect matrix and combinator tests
branch: feat/m3-tests
depends: [T07, T08, T09]
effort: high
parallel_safe: false
---
## Goal
Run the `tester` subagent to build a uniform black-box conformance matrix testing all 7 v0.1 effects across every edge case, combinator, and golden snapshot.

## Contract
`docs/API.md`; `docs/ARCHITECTURE.md` §2.4, §2.6, §7.

## Files
- create `effects/matrix_test.go`: `package effects_test` table-driven conformance suite across all 7 effects + `Sequence`/`Parallel`
- create `effects/testdata/all_effects_amit.golden`: deterministic golden frames (`seed=1`) for all 7 effects on `"amit"`

## Behavior
Every finite effect (`Typewriter`, `Wipe`, `Slide`, `Decrypt`, `Rain`, `Waves`, finite `ColorShift`) must pass all matrix invariants:
1. Empty text `""` -> terminates cleanly (`Done() == true`) without panic.
2. Single rune `"a"`, wide CJK `"你好"`, combining `"e\u0301"`, ZWJ emoji `"👨‍👩‍👧‍👦"` -> final `Frame().PlainString()` matches static target exactly.
3. Tiny bounds `(0,0)`, `(1,1)`, `(2,1)` -> zero panics, zero out-of-bounds writes, wide-cell invariant holds on every frame.
4. Mid-animation `Resize` and `Reset` -> reproducible output on second run after `Reset`.
5. `Advance` after `Done()` -> returns `false` and does not mutate frame.
6. `Sequence(Wipe(), ColorShift())` and `Parallel(Slide(), ColorShift())` -> complete cleanly with `0 allocs/op`.
7. `TestEffectsZeroAlloc`: verifies `testing.AllocsPerRun == 0` for `Advance` + `AppendANSI` on every effect at 80×24.

## Acceptance tests
All matrix subtests and `TestEffectsZeroAlloc` pass under `go test -race -count=1 ./effects`.

## Benchmarks and budgets
`TestEffectsZeroAlloc` enforces `0 allocs/op` across all 7 effects.

## Dependencies
None.

## Commits
1. `test(effects): add cross-effect conformance matrix and golden fixtures`: `effects/matrix_test.go`, `effects/testdata/all_effects_amit.golden`

## Verify
`go test ./effects -run 'TestEffectMatrix|TestEffectsZeroAlloc' -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No edits to production `.go` files (log any contract defect under `Blockers` in `docs/PROGRESS.md`).
