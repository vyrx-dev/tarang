# ADR-0001: Name and Scope (Library, Not Framework or Engine)

## Context
Tarang animates text inside existing Go TUI apps (e.g., passing `"amit"` and an effect into a Bubble Tea `View()`). We must decide whether Tarang is a library, framework, or engine, and define its v0.1 boundary relative to TerminalTextEffects (TTE).

## Decision
Tarang (`github.com/vyrx-dev/tarang`) is a **host-agnostic Go text-animation library for TUIs**.
- It never owns the terminal, event loop, stdin/stdout, or goroutines.
- It renders animated text into a reusable cell grid or ANSI string that fits inside any host TUI render loop.
- TTE (MIT) serves only as a conceptual reference for effect ideas; every algorithm is implemented clean-room in idiomatic Go without copying TTE code.
- v0.1 scope: core `Player`/`Frame`/`Style`/`Effect`, easing + gradients, 7 built-in effects, `Sequence`/`Parallel` combinators, degraded/accessible modes, and a Bubble Tea v2 adapter.

## Consequences
- Embeds cleanly inside Bubble Tea v2, Lip Gloss v2, `tcell`, `tview`, or plain ANSI loops without fighting host screen control.
- No CLI binary or stdin-to-stdout streaming engine in v0.1 (a small demo in `examples/` validates DX without expanding library scope).

## Alternatives Rejected
- **TUI framework**: Duplicates Bubble Tea / `tview` and violates the embed-inside-existing-UI goal.
- **Inline terminal engine (TTE clone)**: Assumes exclusive terminal cursor ownership and conflicts with TUI compositors.

## Research
- [R01: Landscape and Naming](../research/R01-landscape.md)
