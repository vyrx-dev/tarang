# Tarang Go Style Guide

Follow Effective Go, Go Code Review Comments, and Google Go Style Best Practices. Write code that reads as calm, human-maintained Go.

## 1. Abstractions and Structure
- Keep concrete types concrete. Define interfaces only at true extension seams (`Effect`, `io.Writer`).
- Avoid `Manager`, `Service`, `Helper`, `Util`, or `Factory` types and single-implementation wrappers.
- Keep functions flat with early returns instead of deep `if/else` nesting.

```go
// Do
func (f *Frame) Set(x, y int, c Cell) {
	if x < 0 || x >= f.width || y < 0 || y >= f.height || c.Width == 0 {
		return
	}
	// ...
}

// Don't: wrapper interface for one type or nested pyramid
type CellWriter interface { WriteCell(x, y int, c Cell) }
```

## 2. Naming
- Omit package and receiver stutter (`tarang.Player`, `effects.Slide`; never `tarang.TarangPlayer`, `effects.SlideEffect`).
- Omit `Get` prefixes (`p.Frame()`, `f.Width()`; never `p.GetFrame()`).
- Use short local names (`w`, `h`, `dt`, `g`, `i`) in tight scopes and descriptive names for exported fields and wide scopes.

## 3. Comments and Docs
- Document every exported symbol starting with its exact name (`// Player drives an Effect over time.`).
- Write inline comments only for *why* (invariants, math bounds, terminal quirks). Never narrate obvious code or add banner dividers (`// === HELPERS ===`).
- Use plain ASCII prose in code and docs; no decorative emojis.

```go
// Do: explains invariant
// Clear partner cell so overwriting half of a wide glyph never leaves an orphan.
if prev.Width == 0 && x > 0 {
	f.cells[idx-1] = spaceCell
}

// Don't: narrates syntax
// Check if previous width is zero and x is greater than zero
```

## 4. Errors and Panics
- Clamp benign animation inputs (`dt <= 0`, negative dimensions, out-of-bounds `(x, y)`) instead of returning errors in hot loops.
- Return `error` only on real failures (e.g., `WriteANSI`); wrap with `fmt.Errorf("tarang: write ansi: %w", err)`.
- Keep error strings lowercase without trailing punctuation. Never panic in library code except documented `Must*` helpers (`MustHex`).

## 5. Performance Hygiene
- Preallocate slices in `Init`/`New`; reuse backing capacity (`buf[:0]`) in `Step`/`AppendANSI`.
- Use `strconv.AppendUint` instead of `fmt.Sprintf` in render loops.
- Keep `Cell` and `Style` as compact value types; never allocate per-cell maps or strings per frame.

## 6. Tests
- Use stdlib `testing` only (no external assertion packages). Mark helpers with `t.Helper()`.
- Prefer table-driven tests (`t.Run`) and deterministic `dt` + fixed `seed`. Never call `time.Sleep` in tests.
- Use `for b.Loop()` in benchmarks and `testing.AllocsPerRun` for allocation contracts.

```go
// Do
func assertPlain(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("plain mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}
}
```

## 7. Commits, PRs, and README
- Conventional commits scoped by area: `feat(frame): add cell buffer`, `test(effects): add wipe golden tests`.
- Logical commits (one cohesive unit + tests), never one commit per file or one giant dump per milestone.
- PR descriptions state what changed, gate output, and `benchstat` delta.
- README stays concise and factual: problem, install, 10-line example; no hype words ("blazing fast", "revolutionary").

## 8. Before-Commit Self-Check
1. Only files listed in the task (plus `docs/PROGRESS.md`) are modified.
2. No uncontracted exports, dependencies, goroutines, or `time.Now()` calls in core.
3. No obvious-narration comments, dead code, or `//nolint` without a specific reason.
4. `./scripts/gate.sh` passes cleanly with `-race` and zero allocation regressions.
