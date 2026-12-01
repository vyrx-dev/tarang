# API reference

| Import path | Purpose |
| --- | --- |
| `github.com/vyrx-dev/tarang` | Player, effects interface, cell grids, and styling |
| `github.com/vyrx-dev/tarang/ease` | Easing curves |
| `github.com/vyrx-dev/tarang/effects` | Built-in effects and name registry |
| `github.com/vyrx-dev/tarang/adapters/bubbletea` | Bubble Tea v2 adapter, in a separate module |

## Player and options

`tarang.New(text string, fx Effect, opts ...Option) *Player` creates and draws the initial frame. See [player configuration](CONFIGURATION.md) for all options and defaults.

| Method on `*Player` | Result or side effect |
| --- | --- |
| `Advance(dt time.Duration) bool` | Steps an active effect. Returns whether the frame changed. |
| `View() string` | Returns the cached ANSI view, rebuilding it when the frame changes. |
| `AppendANSI(dst []byte) []byte` | Appends the ANSI frame to caller-owned storage. Retain the returned slice. |
| `WriteANSI(w io.Writer) (int, error)` | Writes the ANSI frame and returns the writer's result. |
| `Frame() *Frame` | Borrows the current cell grid until the next mutation. |
| `Size() (width, height int)` | Reports the current grid size in cells. |
| `Elapsed() time.Duration` | Reports time accumulated by `Advance` after clamping. |
| `Done() bool`, `Paused() bool` | Report completion and pause state. |
| `Pause()`, `Resume()` | Suspend or re-enable future advances. |
| `Reset()`, `Resize(width, height int)`, `SetText(text string)` | Rewind, change grid dimensions, or replace the target text. See [resize and replay](CONFIGURATION.md#resize-and-replay). |

## Effects and composition

| Symbol | Contract |
| --- | --- |
| `Effect.Init(target Target, seed uint64)` | Set up the effect for the layout and seed. Allocate or reuse working storage here. |
| `Effect.Step(dt time.Duration, dst *Frame) (changed, done bool)` | Update the effect and draw to `dst`. `dt == 0` is used to draw an initial frame. Report visible changes and completion independently. |
| `Effect.Reset()` | Rewind to post-`Init` state for replay. |
| `Sequence(effects ...Effect) Effect` | Play effects in order. |
| `Parallel(effects ...Effect) Effect` | Run and composite effects in order on the same host loop. |
| `effects.Names() []string` | Return a sorted copy of the canonical names. |
| `effects.ByName(name string) (tarang.Effect, bool)` | Look up a fresh effect with default options. |

Find constructors and option names in the [effect catalog](EFFECTS.md). See [composition](EXAMPLES.md#chain-and-replay-effects) and [custom effects](EXAMPLES.md#write-a-custom-effect) for usage.

## Target, glyph, and frame

`ParseTarget(text string, width, height int) Target` lays out text. `Target` exposes `Width`, `Height`, the original `Text`, and `Glyphs` in reading order. Each `Glyph` has `X`, `Y`, `Rune`, `Extra`, `Width`, and `Index`. A single-rune glyph uses `Rune`. A multi-rune glyph stores the cluster in `Extra`.

`NewFrame(width, height int) *Frame` creates a space-filled grid. A `Cell` contains `Rune`, `Extra`, `Width`, and `Style`. A continuation cell has width zero.

| Method on `*Frame` | Result or side effect |
| --- | --- |
| `Width() int`, `Height() int` | Report dimensions. |
| `At(x, y int) Cell` | Reads a cell by value. Returns a zero cell out of bounds. |
| `Set(x, y int, c Cell)` | Writes a cell while keeping wide glyphs whole. Ignores out-of-bounds writes, continuation cells, and wide glyphs that would overrun the row. |
| `SetRune(x, y int, r rune, style Style)` | Writes a one-column rune. |
| `SetGlyph(x, y int, g Glyph, style Style)` | Writes a parsed glyph, preserving its width and cluster. |
| `Clear(style Style)` | Fills the grid with styled spaces. |
| `Resize(width, height int)` | Resizes and clears the grid, reusing capacity when possible. Negative dimensions become zero. |
| `AppendANSI(dst []byte, profile ColorProfile) []byte` | Appends the frame as ANSI text. |
| `WriteANSI(w io.Writer, profile ColorProfile) (int, error)` | Serializes and writes the frame. |
| `String(profile ColorProfile) string` | Returns the frame as ANSI text. |
| `PlainString() string` | Returns the text grid with all styles omitted. |

Frame serializers separate rows with newlines and omit a trailing newline. The ANSI serializers reset active styling before line breaks and at the end of the frame.

## Color, gradient, and style

See [styling and timing](STYLING-AND-TIMING.md) for color construction, gradients, and the four `ColorProfile` values.

| Type | Constructors and methods |
| --- | --- |
| `Color` | `RGB(r, g, b uint8) Color`, `Hex(s string) (Color, bool)`, `MustHex(s string) Color`, `Lerp(to Color, t float64) Color`, `ToANSI16() uint8`, `ToANSI256() uint8` |
| `Gradient` | `NewGradient(stops ...Color) Gradient`, `At(t float64) Color` |
| `Style` | `WithFG(c Color) Style`, `WithBG(c Color) Style`, `WithAttr(a Attr) Style`, `IsZero() bool` |
| `Attr` | `AttrBold`, `AttrDim`, `AttrItalic`, `AttrUnderline`, `AttrReverse` |

## Ease

`ease.Func` is `func(t float64) float64`. All built-in curves accept normalized progress.

| Family | Functions |
| --- | --- |
| Constant speed | `Linear` |
| Quadratic | `InQuad`, `OutQuad`, `InOutQuad` |
| Cubic | `InCubic`, `OutCubic`, `InOutCubic` |
| Sinusoidal | `InOutSine` |
| Overshoot and bounce | `OutBack`, `OutBounce` |

## Bubble Tea v2 adapter

`bubbletea.New(text string, fx tarang.Effect, opts ...Option) Model` returns an adapter model by value. See [adapter options](INTEGRATION.md#adapter-options) for defaults and [the lifecycle guide](INTEGRATION.md#finish-a-splash-or-switch-effects) for command handling.

| Symbol | Contract |
| --- | --- |
| `Model.Init() tea.Cmd` | Schedules the first tick if active. |
| `Model.Update(msg tea.Msg) (Model, tea.Cmd)` | Handles ticks and optional window resizing. Store the returned model and schedule its command. |
| `Model.View() string` | Returns the underlying ANSI view. |
| `Model.ID() int`, `Model.Done() bool`, `Model.Paused() bool` | Report the instance ID and playback state. |
| `(*Model).Pause()` | Pauses and invalidates pending ticks. |
| `(*Model).Resume() tea.Cmd`, `(*Model).Reset() tea.Cmd`, `(*Model).SetText(text string) tea.Cmd` | Resume or restart and return the next command if active. |
| `(*Model).SetSize(width, height int)` | Resizes the underlying player. |
| `Model.Player() *tarang.Player` | Returns the underlying player, useful for cell access. Use adapter methods for operations that affect tick scheduling. |
| `TickMsg` | Carries `ID int`, `Tag int`, and `Time time.Time`. |
| `DoneMsg` | Carries the finished model's `ID int`. |
