---
id: T05T
title: M1 black-box acceptance and edge-case tests
branch: feat/m1-tests
depends: [T05]
effort: high
parallel_safe: true
---
## Goal
Run the `tester` subagent to add black-box (`package tarang_test`) edge-case, golden-frame, and resize tests covering the entire M1 public API.

## Contract
`docs/API.md`; `docs/ARCHITECTURE.md` §2–§6.

## Files
- create `blackbox_test.go`: `package tarang_test` black-box suite covering all edge cases
- create `testdata/typewriter_amit.golden`: deterministic ANSI golden fixture for `"amit"` at `t=0`, `t=400ms`, `t=800ms`

## Behavior
Test every public API surface strictly from `docs/API.md` without importing internal helpers:
1. Empty string `""`, single rune `"a"`, whitespace-only `"   "`, multiline CRLF `"a\r\nb"`, tabs `"\tX"`.
2. Wide CJK `"你好世界"`, combining marks `"e\u0301"`, ZWJ emoji `"👨‍👩‍👧‍👦"`, control bytes `"\x1b[31mhi"`.
3. Tiny bounds `(0,0)`, `(1,1)`, `(2,1)` with wide runes; mid-animation `Resize` (grow and shrink); `SetText` mid-run and post-done; `Advance` after `Done()`.
4. `Sequence` and `Parallel` with `Typewriter` + `nil` + reset.
5. `ProfileTrueColor`, `ProfileANSI256`, `ProfileANSI16`, `ProfileNone` (verify `ProfileNone` with `Attr == 0` emits zero `\x1b`).
6. Golden fixture check gated by `-update` flag (`flag.Bool("update", false, "update golden files")`).

## Acceptance tests
All cases above pass under `go test -race -count=1 ./...`. Golden check fails if output differs from `testdata/typewriter_amit.golden` when `-update` is false.

## Benchmarks and budgets
Verify `TestPlayerIdleZeroCost` and `TestFrameZeroAlloc` pass cleanly.

## Dependencies
None.

## Commits
1. `test(tarang): add M1 black-box edge-case and golden tests`: `blackbox_test.go`, `testdata/typewriter_amit.golden`

## Verify
`go test . ./effects -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No edits to non-`_test.go` production files (report bugs in `docs/PROGRESS.md` if any acceptance check fails).
