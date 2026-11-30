---
id: T11
title: Fuzzing, degraded-mode E2E, and allocation hardening
branch: feat/m4-hardening
depends: [T06T, T10]
effort: max
parallel_safe: false
---
## Goal
Add native Go `testing.F` fuzz targets for Unicode/ANSI/lifecycle invariants, verify degraded modes end-to-end, and confirm zero allocation or race issues across the full repository.

## Contract
`docs/ARCHITECTURE.md` §2.2, §2.3, §4, §6; ADR-0007; `docs/research/R09-testing.md`.

## Files
- create `fuzz_test.go`: `FuzzParseTarget`, `FuzzRenderANSI`, `FuzzPlayerLifecycle`
- create `degraded_test.go`: end-to-end tests for `NO_COLOR`, `REDUCED_MOTION`, `TERM=dumb`, and override precedence across all 7 effects

## Behavior
1. `FuzzParseTarget(f *testing.F)`:
   - Seed corpus: `""`, `"amit"`, `"你好世界"`, `"e\u0301"`, `"👨‍👩‍👧‍👦"`, `"\r\n\t\x00\x1b[31mhi"`, invalid UTF-8 `"\xff\xfe\xfd"`.
   - Invariants: never panics; every glyph has `Width` in `{1, 2}`, `X >= 0`, `X+int(Width) <= tg.Width`, `Y >= 0`, `Y < tg.Height`; no C0 control rune or DEL (`0x7f`) appears in any glyph.
2. `FuzzRenderANSI(f *testing.F)`:
   - Fuzzes `(text, w, h, fgR, fgG, fgB, attr, profile)` clamped to reasonable dimensions (`0..64`, `0..16`).
   - Invariants: never panics; `ProfileNone` with `Attr == 0` emits zero `\x1b` bytes; styled frames never leave an unterminated SGR at line end (for every line containing `\x1b[`, the last `\x1b[...m` sequence on that line is `\x1b[0m`); every wide cell (`Width == 2`) is immediately followed by a continuation cell (`Width == 0`).
3. `FuzzPlayerLifecycle(f *testing.F)`:
   - Fuzzes a byte sequence of operations (`Advance`, `Pause`, `Resume`, `Reset`, `Resize`, `SetText`) across effects.
   - Invariants: never panics; `View()` always succeeds; when `Done()`, subsequent `Advance` returns `false`.
4. `degraded_test.go`:
   - Verifies `FromEnv()` with `t.Setenv("NO_COLOR", "1")`, `t.Setenv("REDUCED_MOTION", "1")`, and `t.Setenv("TERM", "dumb")` across every effect in `effects`, plus explicit override (`FromEnv(), WithColorProfile(ProfileTrueColor)`).

## Acceptance tests
Each fuzz target runs cleanly for `-fuzztime=10s` with zero crashes or invariant failures:
- `go test -fuzz=FuzzParseTarget -fuzztime=10s .`
- `go test -fuzz=FuzzRenderANSI -fuzztime=10s .`
- `go test -fuzz=FuzzPlayerLifecycle -fuzztime=10s .`

## Benchmarks and budgets
All allocation tests and `docs/PERF-BUDGETS.md` budgets remain green.

## Dependencies
None.

## Commits
1. `test(fuzz): add native fuzz targets for Target, Frame ANSI, and Player lifecycle`: `fuzz_test.go`
2. `test(degraded): add end-to-end NO_COLOR, REDUCED_MOTION, and TERM=dumb tests`: `degraded_test.go`

## Verify
All 3 fuzz runs (`10s` each) pass; `./scripts/gate.sh` passes.

## Out of scope
Do not weaken any contract invariant; if fuzzing discovers a real bug, record it in `docs/PROGRESS.md` and fix only the minimal root cause with a regression test.
