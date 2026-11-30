# ADR-0005: Host Adapters and Multi-Module Layout

## Context
Tarang targets Bubble Tea v2, Lip Gloss v2, `tcell`, `tview`, and standalone loops. Importing Charm or `tcell` inside the root `go.mod` would force heavy transitive dependencies onto hosts that do not use them.

## Decision
- Keep root module `github.com/vyrx-dev/tarang` host-agnostic (only `github.com/rivo/uniseg v0.4.7`).
- Ship the Bubble Tea v2 adapter as an **independent Go sub-module** at `adapters/bubbletea/go.mod` (`github.com/vyrx-dev/tarang/adapters/bubbletea`), depending on `github.com/vyrx-dev/tarang` and `charm.land/bubbletea/v2 v2.2.0`.
  - Dependency check (`charm.land/bubbletea/v2 v2.2.0`): Charmbracelet official release (`2026-11-26`), MIT, 2,414 importing modules on pkg.go.dev, 0 OSV advisories, 20 transitive modules (`ultraviolet`, `x/ansi`, `x/sys`, `colorprofile`, etc.) — isolated here so root stays at 1 dep.
  - Follow `bubbles/v2` conventions: `Model` with `Init() tea.Cmd`, `Update(tea.Msg) (Model, tea.Cmd)`, `View() string`, atomic instance `id` + monotonic `tag` to reject stale ticks, injectable clock for deterministic tests, and `tea.Tick` stopped on `Done()`/`Pause()`.
- Support Lip Gloss v2 out of the box via SGR-reset-per-line strings from `Player.View()` / `Model.View()` (no adapter module needed).
- Defer dedicated `adapters/tcell` / `adapters/tview` sub-modules to v0.2 because `tview v0.42.0` still pins `tcell/v2` while upstream `tcell` is on `v3.6.0`; expose `Frame.At(x, y)` in core so `tcell`/`tview` callers can blit cells directly today.

## Consequences
- Non-Bubble-Tea users pull zero Charm or `x/sys` dependencies.
- Multi-module repo requires `scripts/gate.sh` and CI to test both root and `adapters/bubbletea` (using a local `replace` during pre-release development, verified in CI).

## Alternatives Rejected
- **Single root `go.mod` with subpackages**: Forces `bubbletea/v2`, `ultraviolet`, and `x/sys` into every consumer's module graph.
- **Targeting Bubble Tea v1**: Charm v2 (`charm.land/bubbletea/v2 v2.2.0`) is the current stable major release.

## Research
- [R03: Host Integration](../research/R03-host-integration.md)
