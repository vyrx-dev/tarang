# Styling and timing

## Configure a reveal

In the [quick start program](../README.md#quick-start), add `"github.com/vyrx-dev/tarang/ease"` to the imports and replace the player construction line with this configuration. The same loop will play the new effect.

```go
accent := tarang.NewGradient(
	tarang.MustHex("#38bdf8"),
	tarang.RGB(244, 114, 182),
)
p := tarang.New("Hello, Tarang!", effects.Wipe(
	effects.WithWipeDirection(effects.LeftToRight),
	effects.WithWipeDuration(650*time.Millisecond),
	effects.WithWipeEase(ease.InOutSine),
	effects.WithWipeGradient(accent),
), tarang.FromEnv())
```

## Colors and styles

- `RGB(r, g, b)` takes three 8-bit channels. `Hex(s)` accepts six hexadecimal digits with an optional leading `#` and returns `(Color, bool)`. Use `MustHex(s)` for trusted literals because it panics on invalid input.
- A zero `Color` uses the terminal default. `Color.Lerp` interpolates RGB channels, treating one unset endpoint as black and returning an unset color when both endpoints are unset.
- `NewGradient(stops...)` copies its input stops. `At(t)` samples between equally spaced stops and clamps the position to `[0, 1]`. An empty gradient returns an unset color, and one stop gives a constant color. Effects may interpret an empty gradient option as a request for their built-in palette.
- `Style` holds foreground (`FG`), background (`BG`), and an attribute bit set (`Attr`). Its `WithFG`, `WithBG`, and `WithAttr` methods return copies. Combine attributes with `|`, for example `tarang.AttrBold | tarang.AttrUnderline`.

### Color profiles

| Profile | ANSI output |
| --- | --- |
| `ProfileTrueColor` | Full 24-bit RGB, the default. |
| `ProfileANSI256` | Nearest color in the XTerm color cube or grayscale ramp. |
| `ProfileANSI16` | Nearest entry in the standard 16-color palette. The terminal's theme controls the displayed colors. |
| `ProfileNone` | Foreground and background colors omitted. Attributes such as bold can still emit ANSI codes. |

These profiles affect ANSI serialization. A renderer reading cells via `Frame()` gets the original styles and applies its own color policy. See [terminal preferences](CONFIGURATION.md#respect-terminal-preferences) for `NO_COLOR` and plain output.

## Duration and easing

Effect duration controls the animation timeline. The host's frame rate controls how often you sample and display that timeline. Many built-in effects use a native 60 FPS timeline, often with a length that depends on text and grid size. Others have a fixed default duration. See the [catalog's default timing column](EFFECTS.md). Positive `With…Duration` values set or rescale the timeline. A slower host may show fewer intermediate frames, and completion is observed on a host update.

An easing curve maps linear progress to motion. For example, `ease.Linear` moves at a steady rate, `ease.OutCubic` slows near the end, and `ease.InOutSine` eases at both ends. The built-in curves clamp their input to `[0, 1]`. `ease.OutBack` can overshoot that range. Consult the [easing reference](API.md#ease) for the full set.

## Unicode and terminal width

Give Tarang plain UTF-8. It groups combining marks and joined emoji into grapheme clusters, so an effect can move a visible character as one glyph. CJK glyphs and many emoji occupy two columns. A wide glyph is clipped as a unit when it cannot fit at the right edge.

The grid clips text at the specified width and height. Wrap it in the host first if you need wrapping. Newlines set row boundaries, CRLF and lone CR are normalized to newlines, tabs become four spaces, and C0 control bytes and DEL are dropped. Remove ANSI escape sequences before passing styled text in. Dropping an escape byte does not parse or remove the rest of its sequence.
