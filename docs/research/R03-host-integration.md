# R03: Host Integration

## Findings

- **Bubble Tea v2 (`charm.land/bubbletea/v2`, `v2.2.0`, MIT, 2,414 importing modules)**:
  - Import path changed from `github.com/charmbracelet/bubbletea` (v1) to vanity path `charm.land/bubbletea/v2` `[T1]`.
  - `tea.Model` interface: `Init() Cmd`, `Update(Msg) (Model, Cmd)`, `View() View` (returning `tea.View`, created via `tea.NewView(str)`) `[T1]`.
  - Embedded components in `charm.land/bubbles/v2` (`spinner`, `progress`) follow a uniform pattern: `Model` struct with `Init()`, `Update(tea.Msg) (Model, tea.Cmd)`, `View() string` (a string embedded inside the parent's `View()`), plus unique atomic `id` + `tag` to route `TickMsg` only to the matching component instance and ignore stale ticks `[T1]`.
  - Bubble Tea handles terminal rendering, screen diffing (via `ultraviolet`), color profile detection (`WithColorProfile`), and FPS capping (`WithFPS`, default 60, max 120) `[T1]`.
- **Lip Gloss v2 (`charm.land/lipgloss/v2`, `v2.1.1`, MIT)**:
  - `Style.Render(strs ...string) string` wraps multi-line ANSI strings cleanly as long as each line resets SGR before `\n` and has consistent display width `[T1]`.
  - No special Lip Gloss adapter is needed if Tarang renders width-consistent, SGR-reset-per-line strings `[judgment]`.
- **tcell v3 (`github.com/gdamore/tcell/v3`, `v3.6.0`, Apache-2.0)**:
  - Cell-oriented `Screen` API: `Put(x, y int, str string, style Style) (string, int)` and `SetContent(x, y int, primary rune, combining []rune, style Style)`, with `NewRGBColor(r, g, b int32)` and `Style.Foreground/Background/Bold/Dim/Italic/Underline` `[T1]`.
  - Directly consuming Tarang's `Frame` cell grid avoids ANSI serialization + re-parsing entirely `[judgment]`.
- **tview (`github.com/rivo/tview`, `v0.42.0`, MIT)**:
  - `Primitive` interface (`Draw(screen tcell.Screen)`, `GetRect()`, `SetRect(x, y, w, h)`) still pins `github.com/gdamore/tcell/v2` (`v2.8.1`), not `tcell/v3` `[T1]`.
  - Because `tview` uses `tcell/v2` while upstream `tcell` is on `v3`, bundling `tview` or `tcell` into the root module would create a split-version dependency mess `[T1]`.
- **Sizing, wrapping, and composition**:
  - When a host passes explicit `(width, height)` (e.g., from `tea.WindowSizeMsg` or `Box.GetInnerRect()`), Tarang must clamp/fit output to those bounds without overflowing columns or lines `[judgment]`.
  - When width is unspecified (`0`), default to the natural bounding box of the input text (max line display width × line count) so embedding `"amit"` inside a Lip Gloss badge or status line works without manual sizing `[judgment]`.
- **Module layout strategy**:
  - Putting Bubble Tea v2 in a **separate Go sub-module** (`adapters/bubbletea/go.mod`, import path `github.com/vyrx-dev/tarang/adapters/bubbletea`) guarantees that importing `github.com/vyrx-dev/tarang` adds **zero** Bubble Tea, Lip Gloss, `ultraviolet`, or `x/sys` dependencies to non-Bubble-Tea hosts `[T1]`.
  - Same for `tcell` (`adapters/tcell` in v0.2 or optional follow-up), while core `Frame.At(x, y)` lets any `tcell`/`tview` user blit cells in ~10 lines immediately without waiting for an adapter `[judgment]`.

## Recommendation

Keep the root module (`github.com/vyrx-dev/tarang`) host-agnostic (core + effects + pure ANSI/grid output). Ship the **Bubble Tea v2 adapter** as an independent Go sub-module at `adapters/bubbletea` (`charm.land/bubbletea/v2`), following the `bubbles/v2` component convention (`Model` with `Init`, `Update`, `View() string`, atomic instance ID + tick tag). Defer `tcell`/`tview` adapters to post-v0.1 while exposing zero-copy `Frame` cell access in core so `tcell`/`tview` hosts integrate trivially.

## Sources

- https://github.com/charmbracelet/bubbletea (accessed 2026-11-30, `v2.2.0`, `tea.go`, `options.go`, `go.mod`) `[T1]`
- https://github.com/charmbracelet/lipgloss (accessed 2026-11-30, `v2.1.1`, `style.go`, `color.go`) `[T1]`
- https://github.com/charmbracelet/bubbles (accessed 2026-11-30, `v2.2.2`, `spinner/spinner.go`, `progress/progress.go`) `[T1]`
- https://github.com/gdamore/tcell (accessed 2026-11-30, `v3.6.0`, `screen.go`, `color.go`, `style.go`) `[T1]`
- https://github.com/rivo/tview (accessed 2026-11-30, `v0.42.0`, `primitive.go`, `go.mod`) `[T1]`
- https://go.dev/ref/mod#vcs-find (accessed 2026-11-30, Go Modules multi-module repository layout) `[T1]`
- https://pkg.go.dev/charm.land/bubbletea/v2 (accessed 2026-11-30, 2,414 importing modules, 20 transitive modules) `[T1]`
- https://osv.dev (accessed 2026-11-30, 0 known advisories for `charm.land/bubbletea/v2@v2.2.0`) `[T1]`
