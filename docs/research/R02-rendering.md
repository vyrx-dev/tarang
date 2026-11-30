# R02: Rendering Model

## Findings

- **Cell grid vs string manipulation**:
  - String manipulation breaks on ANSI SGR escape sequences, wide CJK runes, combining marks, and 2D motion effects (rain, slide, beams) where glyphs move across rows/columns `[T1]`.
  - Both `charmbracelet/ultraviolet` and `gdamore/tcell/v3` represent terminal surfaces as flat 2D cell grids where each cell stores a grapheme cluster, display width (`0` for wide-char continuation, `1`, `2`), and style `[T1]`.
  - A flat `[]Cell` (`y*width + x`) reused across frames avoids per-frame allocations and supports both ANSI string emission (for Bubble Tea / Lip Gloss / stdout) and direct cell iteration (for `tcell` / `tview` / `ultraviolet`) `[T1]`.
- **Unicode segmentation and display width**:
  - Extended grapheme clusters (ZWJ emoji, combining accents, flags) must be treated as atomic glyphs per Unicode UAX #29 `[T1]`.
  - Monospace terminal column width follows Unicode UAX #11 East Asian Width (`1` narrow, `2` wide/fullwidth, `0` combining/zero-width) `[T1]`.
  - Go's standard library (`unicode`) does not ship UAX #29 Grapheme_Cluster_Break or UAX #11 East_Asian_Width tables `[T1]`.
- **Dependency evaluation for Unicode width/segmentation**:
  - `github.com/rivo/uniseg v0.4.7`: MIT, **0 transitive deps**, 963 importing modules on pkg.go.dev, 0 OSV advisories, active (`2026-11-10` commits). `FirstGraphemeClusterInString` / `StepString` yields grapheme cluster and display width in one pass at **0 allocs/op** (~862 ns for mixed ASCII/CJK/ZWJ-emoji/combining text, measured locally) `[T1]`.
  - `github.com/clipperhouse/displaywidth v0.11.0` + `uax29/v2 v2.7.0`: MIT, 0 OSV advisories, used by Charm v2 and tcell v3, but 2 modules and only 78 importing modules `[T1]`.
  - `github.com/mattn/go-runewidth v0.0.31`: MIT, rune-centric (weaker on ZWJ emoji clusters without external grapheme splitting) `[T1]`.
- **ANSI output and SGR minimization**:
  - Per ECMA-48 / XTerm ctlseqs, 24-bit color uses `CSI 38;2;r;g;b m` (fg) / `48;2;r;g;b m` (bg), 256-color uses `38;5;n m` / `48;5;n m`, 16-color uses `30–37`/`90–97` and `40–47`/`100–107`, and `CSI 0 m` resets attributes `[T1]`.
  - Tracking previous cell style and emitting SGR only on transitions cuts escape bytes dramatically. Resetting at end of each styled line prevents color bleed when embedded inside a Lip Gloss or Bubble Tea layout `[T1]`.
  - Generating ANSI directly into a reusable `[]byte` scratch buffer via `strconv.AppendUint` requires zero third-party deps and 0 steady-state allocs (verified locally: 80x24 uniform style = 19.4 µs, 0 allocs; 80x24 per-cell RGB gradient = 90 µs, 0 allocs) `[T1]`.
- **Color-depth downgrade**:
  - `github.com/charmbracelet/colorprofile v0.4.3` (MIT, 491 importing modules, 0 OSV vulns) pulls in `x/ansi`, `x/term`, `go-colorful`, `xo/terminfo`, `x/sys` (8+ transitive deps) `[T1]`.
  - `muesli/termenv v0.16.0` is superseded in Charm v2 by `colorprofile` `[T1]`.
  - Core Tarang only needs deterministic RGB → ANSI256 (6×6×6 cube + 24-step grayscale ramp, indices 16–255) and RGB → ANSI16 (nearest standard 16-color Euclidean distance) plus `NoColor` (`ProfileNone`) `[T1]`. Writing the ~60-line pure-Go downgrade table in core avoids pulling 8 transitive dependencies while matching XTerm palette definitions `[judgment]`.
- **Diffing**:
  - Host frameworks (`bubbletea/v2` via `ultraviolet`, `tcell/v3` via `Screen.Show`) already perform terminal screen diffing `[T1]`. Tarang should expose both full ANSI string rendering (for `View()`) and direct cell-grid access (plus optional dirty-row tracking) rather than duplicating terminal cursor-addressing diff engines `[judgment]`.

## Recommendation

Use a flat, reusable 2D **Cell Grid (`Frame`)** storing single-rune fast path + string fallback for multi-rune grapheme clusters, display width (`0/1/2`), and compact value-type `Style` (`RGB` fg/bg + attribute bitmask). Take **`github.com/rivo/uniseg v0.4.7`** as the single core dependency for UAX #29/UAX #11 grapheme width; implement SGR emission and color-depth downgrade (`TrueColor`, `ANSI256`, `ANSI16`, `NoColor`) in pure stdlib Go.

## Sources

- https://www.unicode.org/reports/tr29/ (accessed 2026-11-30, UAX #29) `[T1]`
- https://www.unicode.org/reports/tr11/ (accessed 2026-11-30, UAX #11) `[T1]`
- https://invisible-island.net/xterm/ctlseqs/ctlseqs.html (accessed 2026-11-30, XTerm ctlseqs) `[T1]`
- https://github.com/rivo/uniseg and https://pkg.go.dev/github.com/rivo/uniseg (accessed 2026-11-30, `v0.4.7`) `[T1]`
- https://github.com/charmbracelet/ultraviolet (accessed 2026-11-30, `cell.go` on `main`) `[T1]`
- https://github.com/charmbracelet/colorprofile (accessed 2026-11-30, `v0.4.3`) `[T1]`
- https://github.com/charmbracelet/x/tree/main/ansi (accessed 2026-11-30, `v0.12.0`) `[T1]`
- https://github.com/clipperhouse/displaywidth (accessed 2026-11-30, `v0.11.0`) `[T1]`
- https://api.osv.dev/v1/querybatch (accessed 2026-11-30, 0 vulnerabilities for all candidates) `[T1]`
