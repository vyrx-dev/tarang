# R01: Landscape and Naming

## Findings

- **TerminalTextEffects (TTE, Python)** describes itself as "a terminal visual effects engine, application, and Python library" (`v0.15.0`, MIT, 4,321 stars) `[T1]`. It ships 37 effects driven by a per-character animation/path/scene engine and runs inline via stdin/stdout, not as an embedded TUI widget `[T1]`. Its MIT license permits clean-room reimplementation of effect concepts; Tarang must never copy TTE code `[T1]`.
- **tachyonfx (Rust / Ratatui)** describes itself as "an effects and animation library for Ratatui applications" (`v0.25.2`, MIT, 1,331 stars) `[T1]`. Effects are stateful cell-buffer post-processors driven by elapsed `Duration` (`process_effects(elapsed, buf, area)`), composable via sequence/parallel `[T1]`.
- **Charm ecosystem (Go)**:
  - `charm.land/bubbletea/v2` (`v2.2.0`, MIT, 45,939 stars): "TUI framework" based on The Elm Architecture `[T1]`.
  - `charm.land/lipgloss/v2` (`v2.1.1`, MIT, 12,099 stars): "Style definitions for nice terminal layouts" `[T1]`.
  - `charm.land/bubbles/v2` (`v2.2.2`, MIT, 9,080 stars): "TUI components for Bubble Tea" (`spinner`, `progress`, etc.) `[T1]`.
  - `github.com/charmbracelet/harmonica` (`v0.2.0`, MIT, 1,636 stars): "A simple, physics-based animation library" (pure damped spring math, zero TUI deps) `[T1]`.
  - `github.com/charmbracelet/ultraviolet` (MIT, 406 stars, pre-v1): "terminal user interface primitives" (cell screen/renderer used inside Bubble Tea v2) `[T1]`.
- **asciimatics (Python)** (`v1.15.0`, Apache-2.0, 4,312 stars): full-screen curses-like framework + animation effects; owns the terminal screen `[T1]`.
- **Existing Go terminal animation projects** `[T1]`:
  - `Nomadcxx/sysc-Go` (`v1.0.12`, MIT, 155 stars): full-canvas ASCII art animations, not embeddable styled text components.
  - `lrstanley/bloom` (`v0.0.0-alpha.18`, MIT, 202 stars): Bubble Tea-specific compositor (early alpha).
  - `cyperx84/ascii-animations` (`v0.1.0`, MIT, 9 stars): ASCII-art linter + headless procedural toolkit.
  - `pterm/pterm` (`5,572` stars): CLI printing library (spinners/progress/charts), not embeddable text-effect animations.
- **Gap**: Go has no mature, host-agnostic, zero-allocation text-animation **library** that embeds cleanly inside Bubble Tea v2, Lip Gloss v2, `tcell`, `tview`, or raw ANSI loops with TTE-caliber text effects `[judgment]`.
- **Naming ("library" vs "framework" vs "engine")**:
  - A *framework* owns the event loop and calls user code (Bubble Tea, asciimatics) `[T1]`.
  - An *engine* owns a scene graph, world simulation, or terminal I/O loop (TTE) `[T1]`.
  - A *library* provides pure, composable types and functions called by the host (harmonica, tachyonfx) `[T1]`.
  - Tarang ("wave" in Hindi/Sanskrit) never owns the event loop or terminal I/O; calling it a **Go text-animation library for TUIs** sets accurate expectations `[judgment]`.

## Recommendation

Position **Tarang** (`github.com/vyrx-dev/tarang`) as a **terminal text animation library for Go TUIs**, with a pure core and thin host adapters (Bubble Tea v2 first, plus cell-grid export for `tcell`/`tview`). Reimplement effect concepts cleanly from scratch; never copy TTE code.

## Sources

- https://github.com/ChrisBuilds/terminaltexteffects (accessed 2026-11-30, tag `release-0.15.0`, commit `c1e97d4b`) `[T1]`
- https://github.com/ratatui/tachyonfx (accessed 2026-11-30, tag `tachyonfx-v0.25.2`) `[T1]`
- https://github.com/charmbracelet/bubbletea (accessed 2026-11-30, tag `v2.2.0`) `[T1]`
- https://github.com/charmbracelet/lipgloss (accessed 2026-11-30, tag `v2.1.1`) `[T1]`
- https://github.com/charmbracelet/bubbles (accessed 2026-11-30, tag `v2.2.2`) `[T1]`
- https://github.com/charmbracelet/harmonica (accessed 2026-11-30, tag `v0.2.0`) `[T1]`
- https://github.com/charmbracelet/ultraviolet (accessed 2026-11-30, `main`) `[T1]`
- https://github.com/peterbrittain/asciimatics (accessed 2026-11-30, tag `1.15.0`) `[T1]`
- https://github.com/Nomadcxx/sysc-Go (accessed 2026-11-30, tag `v1.0.12`) `[T1]`
- https://github.com/lrstanley/bloom (accessed 2026-11-30, tag `v0.0.0-alpha.18`) `[T1]`
- https://github.com/cyperx84/ascii-animations (accessed 2026-11-30, tag `v0.1.0`) `[T1]`
