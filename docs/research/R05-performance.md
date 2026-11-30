# R05: Performance and Memory

## Findings

- **Frame budget context**:
  - At 60 FPS, total host frame budget is 16.67 ms (33.33 ms at 30 FPS). Because Tarang is one component inside a larger TUI, Tarang's own per-frame compute + serialization should stay well under **1 ms** on 80×24 and **< 3 ms** on 200×60 `[judgment]`.
- **Baseline measurements on local hardware** (AMD Ryzen 5 5600H, Go 1.27.3, `linux/amd64`, `testing.B.Loop`, 3 runs, measured in scratch `perfprobe`) `[T1]`:
  - `80×24` (1,920 cells) full per-cell RGB gradient update + ANSI serialize into reusable `[]byte`: **~90.2 µs/op, 0 allocs/op** (`10–11 B/op` amortized over buffer growth, 0 steady-state allocs).
  - `80×24` uniform style serialize: **~19.4 µs/op, 0 allocs/op, 0 B/op**.
  - `200×60` (12,000 cells) full per-cell RGB gradient update + ANSI serialize: **~562 µs/op, 0 allocs/op**.
  - `uniseg.FirstGraphemeClusterInString` on mixed ASCII/CJK/ZWJ-emoji/combining string: **~862 ns/op, 0 allocs/op, 0 B/op**.
- **Where allocations actually sneak in**:
  1. `string(buf)` conversion when returning a Go `string` from `View()`: allocates 1 string copy of the rendered ANSI bytes (`~2–25 KB`) unless cached `[T1]`.
     - Mitigation: cache the rendered `string` on the player/adapter and only rebuild when `Advance(dt)` returned `changed == true`. Provide `WriteANSI(w io.Writer)` / `AppendANSI(dst []byte) []byte` for true **0 allocs/op** callers `[judgment]`.
  2. `fmt.Sprintf("\x1b[38;2;%d;%d;%dm", ...)` allocates per cell; `strconv.AppendUint` into a reused `[]byte` allocates 0 `[T1]`.
  3. Storing every cell glyph as a freshly allocated `string(r)` allocates on non-ASCII runes; storing `Rune rune` + `Extra string` (empty for single-rune cells, sliced from original input string for multi-rune graphemes) keeps `Cell` allocation-free `[judgment]`.
  4. Per-frame slice creation inside effects (`make([]particle, n)` in `Render`/`Step`): preallocate effect scratch state in `Init` / `Reset`, grow-only on resize `[judgment]`.
- **Escape-sequence minimization**:
  - Emit SGR only when `cell.Style != prevStyle`; emit `39m`/`49m` instead of full reset when only fg/bg clears; omit trailing unstyled spaces when not needed or preserve exact width cleanly `[T1]`.
  - Compare worst-case (every cell unique RGB) vs typical (style runs): uniform style runs are **4.6× faster** (19.4 µs vs 90.2 µs at 80×24) `[T1]`.
- **Benchmarking method & CI noise**:
  - Use Go's `for b.Loop()` (introduced in Go 1.24, verified via `go doc testing.B.Loop` on Go 1.27.3): automatic timer management and compiler `KeepAlive` without manual sink globals `[T1]`.
  - Use `golang.org/x/perf/cmd/benchstat` with `-count=6` (or `-count=10` locally) for Mann-Whitney U statistical significance testing; CI shared runners have 10–30% timing jitter, so CI gates enforce **hard `allocs/op` ceilings** (`0 allocs/op` for core `Step`+`AppendANSI`, `≤ 1 alloc/op` for `String()`), while wall-clock `ns/op` budgets are checked with generous CI headroom and strict local `benchstat` comparisons `[T1]`.

## Recommendation

Enforce **0 allocs/op** for steady-state core `Advance` + `AppendANSI` at both 80×24 and 200×60, **≤ 1 alloc/op** for `View()` when dirty (0 when clean/idle), and **0 CPU/ticks** when `Done()` or `Paused()`. Measure with `b.Loop()`, `benchstat`, and `pprof`; keep initial numeric timing budgets conservative (e.g., `≤ 250 µs` at 80×24 and `≤ 1.5 ms` at 200×60 on reference hardware) and calibrate with a real benchmark task (`T00`/`PERF`).

## Sources

- `go doc testing.B.Loop` (Go 1.27.3, accessed 2026-11-30) `[T1]`
- https://pkg.go.dev/golang.org/x/perf/cmd/benchstat (accessed 2026-11-30) `[T1]`
- Local microbenchmark (`scratch/perfprobe/probe_test.go`, AMD Ryzen 5 5600H, Go 1.27.3, 2026-11-30) `[T1]`
