# Troubleshooting

## Colors are missing or muted

- If colors are absent, check `NO_COLOR` and `TERM` when using `FromEnv()` or `WithAutoEnv()`. Also check for an explicit `ProfileNone`.
- If similar colors collapse to one shade, check the configured [color profile](STYLING-AND-TIMING.md#color-profiles). Palette modes intentionally quantize RGB. Try the animation directly in your terminal to separate Tarang output from a multiplexer or remote session.
- In tmux or over SSH, verify the terminal capabilities visible to the process running the app. In Windows Terminal, check that the shell is running in an interactive terminal session with ANSI handling. Where the path supports only a palette, select the corresponding profile explicitly.

See [terminal preferences](CONFIGURATION.md#respect-terminal-preferences) for the environment variables Tarang reads and how to handle redirected output.

## The frame is blank or cropped

Some reveals start with an empty frame. Draw once after construction and keep advancing while `Done()` is false. If the final frame is blank, inspect `Size()` and `Frame().PlainString()` for empty input or a grid that clips every glyph.

Sizes are in terminal cells. Wide characters require two columns, and input that exceeds the grid is clipped. Wrap or measure text before passing it to Tarang if the layout requires it. See [Unicode and terminal width](STYLING-AND-TIMING.md#unicode-and-terminal-width).

## Resizing leaves stray characters

Track the rectangle that held the previous frame. Clear stale rows and columns when it shrinks, and keep cursor movement relative to that previous rectangle. In a full terminal UI, let the host renderer manage the screen. For an inline Bubble Tea model, pass the widget's own dimensions with `SetSize`. A resize restarts an active effect.

## Bubble Tea stops ticking

Return the child model's `Init()` command from the parent and forward messages through its `Update`. Save the returned model and return its command. Also return the command from `Reset()`, `Resume()`, or `SetText()` when calling those methods. Check `Done()` and `Paused()` when a command is nil. A model that starts finished, for example with reduced motion, schedules no tick or completion message.

See the [complete status example](INTEGRATION.md#embed-an-animated-status-line) to compare the callback wiring.

## Duration and frame rate seem out of sync

Check whether the [effect's default duration](EFFECTS.md) is fixed or comes from a native timeline. Set its duration option for a reveal that needs to fit a specific window. For smoother sampling, adjust the host update rate. If elapsed animation time trails wall time during stalls, check [the step clamp](CONFIGURATION.md#pace-the-frame-loop).
