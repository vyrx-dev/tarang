# ADR-0002: Cell-Grid Rendering Model and Core Dependency

## Context
Text animations move glyphs across 2D coordinates, apply per-cell RGB gradients, and must handle CJK wide runes, combining marks, and ZWJ emoji without corrupting alignment or leaking ANSI styles into host layouts.

## Decision
- Represent each animation frame as a flat, reusable 2D `Frame` cell grid (`[]Cell`, row-major `y*w + x`).
- Each `Cell` stores a single-rune fast path (`Rune rune`), multi-rune grapheme fallback (`Extra string`), display width (`Width uint8`: `0` continuation, `1` narrow, `2` wide), and value-type `Style` (`FG`, `BG` `Color` + `Attr` bitmask).
- Emit ANSI SGR directly into a caller- or player-reused `[]byte` scratch buffer (`AppendANSI`), minimizing SGR transitions and resetting SGR before every `\n`.
- Implement RGB → `ProfileANSI256` (6×6×6 cube + 24 grayscale), `ProfileANSI16`, and `ProfileNone` downgrade in pure Go.
- Take **`github.com/rivo/uniseg v0.4.7`** as the **sole** third-party dependency of the root module for UAX #29 grapheme segmentation and UAX #11 display width.
  - Dependency check: reputable maintainer (`rivo`), actively maintained (`2026-11-10`), MIT license, 963 importing modules on pkg.go.dev, 0 OSV advisories, 0 transitive dependencies, 0 allocs/op measured locally.

## Consequences
- Zero steady-state allocations for frame stepping and ANSI serialization.
- Works both as ANSI strings (Bubble Tea / Lip Gloss) and direct cell blitting (`tcell` / `tview`).
- Rejects strict zero-dep H1 in favor of 1 zero-transitive-dep Unicode module rather than maintaining generated Unicode tables.

## Alternatives Rejected
- **String manipulation**: Breaks on ANSI escapes, wide runes, and 2D motion.
- **`charmbracelet/colorprofile` + `charmbracelet/x/ansi` in core**: Adds 8+ transitive dependencies (`x/sys`, `xo/terminfo`, `go-colorful`) to every core user.
- **Hand-rolled UAX #29/UAX #11 tables**: Thousands of lines of generated Unicode tables to maintain.

## Research
- [R02: Rendering Model](../research/R02-rendering.md), [R05: Performance](../research/R05-performance.md)
