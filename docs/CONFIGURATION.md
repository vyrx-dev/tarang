# Configure a player

Pass player options to `tarang.New(text, effect, opts...)`. They apply left to right and ignore nil entries. Pass effect-specific options to the effect constructor.

| Player option | Default | Use it to |
| --- | --- | --- |
| `WithSize(width, height int)` | Natural text size | Set grid dimensions in columns and rows. A non-positive value uses the natural size on that axis. |
| `WithSeed(seed uint64)` | `1` | Choose the seed passed to the effect's `Init`. |
| `WithColorProfile(p ColorProfile)` | `ProfileTrueColor` | Choose the [ANSI color mode](STYLING-AND-TIMING.md#color-profiles). |
| `WithReducedMotion(on bool)` | `false` | Draw the final text immediately and start finished. A nil effect also renders statically. |
| `WithMaxStep(dt time.Duration)` | `100 * time.Millisecond` | Cap the elapsed time applied in one `Advance`. Non-positive values keep the current cap. |
| `WithBaseStyle(s Style)` | `Style{}` | Style static and reduced-motion text, including the final text redrawn by a finished player's `Resize`. |
| `FromEnv()` | Opt-in | Apply environment preferences before your explicit overrides. |

## Respect terminal preferences

| Variable | When `FromEnv()` applies it |
| --- | --- |
| `NO_COLOR` | Any non-empty value selects `ProfileNone`. Text attributes remain available. |
| `REDUCED_MOTION` | Any non-empty value enables reduced motion, except `0` or `false` after trimming whitespace and ignoring case. A whitespace-only value enables it. |
| `TERM` | The exact value `dumb` disables color and enables reduced motion. |
| `COLORTERM`, `TERM_PROGRAM` | Available to your host's capability policy. Tarang ignores them. |

Place `FromEnv()` before any explicit overrides. Libraries and tests can pass a lookup function to `EnvOptions`, which returns the same options from caller-supplied values. A nil lookup returns nil. In Bubble Tea, use [`WithAutoEnv()`](INTEGRATION.md#adapter-options).

For a pipe, redirected output, or CI log, have the host detect whether its output is interactive. Print a static line or use a nil-effect player and `Frame().PlainString()` for a laid-out grid with all ANSI codes omitted. Skip cursor controls in that branch. `FromEnv()` only checks the variables above and `ProfileNone` only suppresses color.

## Resize and replay

- `Size()` reports the current grid size. Call `Resize(columns, rows)` with the space available to the animation. A running effect reinitializes at the new size with the original seed. A finished player stays finished and redraws static text. Both keep the paused state. To replay after resizing a finished player, call `SetText` with the current text to initialize the effect against the new layout.
- `Reset()` rewinds the effect, clears `Elapsed()`, and renders the starting frame without changing the text, grid size, or paused state.
- `SetText(text)` re-lays out the replacement text and restarts using the same size constraints and paused state. Natural dimensions are measured again.
- `Pause()` stops advancement. On resume, measure time from the resume point so time spent paused stays out of the animation.

For repeatable playback, use the same text, dimensions, effect configuration, seed, and sequence of elapsed-time inputs. Call `Reset()` to replay on the same player. Give each player its own effect instance because effects carry mutable state.

## Pace the frame loop

Render once after construction, then pass the time since the last update to `Advance(dt)`. It ignores non-positive values and returns whether the visible frame changed. Draw the finishing frame if it changed, then stop scheduling updates when `Done()` is true. Resize and replay can change the frame outside this tick path.

A scheduler running at 30 FPS aims for one update every 33 ms. A busy terminal or event loop can deliver an update late. With the default clamp, a 400 ms gap advances the effect by 100 ms and discards the rest. `Elapsed()` tracks applied simulation time, so it can lag wall time. For a predictable test, call `Advance` with fixed durations and skip the scheduler entirely.
