# Host Integration

Tarang does not own the terminal. It stores animation state in a cell grid and
gives the host three ways to render it:

- `Player.View()` returns a cached ANSI string.
- `Player.AppendANSI(dst)` / `Player.WriteANSI(w)` append or write the same bytes.
- `Player.Frame()` exposes the `*tarang.Frame` cell grid for direct blitting.

The host owns the clock: call `Advance` with elapsed time, then render whenever
the host draws.

## Lip Gloss v2

Tarang emits complete SGR strings with a reset at the end of every line, so its
view can sit inside a Lip Gloss v2 layout as ordinary content:

```go
import "charm.land/lipgloss/v2"

box := lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	Padding(0, 1)

fmt.Println(box.Render(p.View()))
```

Use Lip Gloss for borders, padding, and placement. Recoloring the whole view
through an outer foreground style does not override cells that Tarang styled
itself.

## tcell

Blit `Player.Frame()` straight into a `tcell.Screen`. Skip continuation cells
(`Width == 0`) and split multi-rune grapheme clusters into a base rune plus
combining runes:

```go
import "github.com/gdamore/tcell/v2"

func blit(s tcell.Screen, p *tarang.Player) {
	f := p.Frame()
	for y := 0; y < f.Height(); y++ {
		for x := 0; x < f.Width(); x++ {
			c := f.At(x, y)
			if c.Width == 0 {
				continue
			}
			r, comb := c.Rune, []rune(nil)
			if c.Extra != "" {
				rs := []rune(c.Extra)
				r, comb = rs[0], rs[1:]
			}
			s.SetContent(x, y, r, comb, cellStyle(c.Style))
		}
	}
}

func cellStyle(st tarang.Style) tcell.Style {
	ts := tcell.StyleDefault
	if st.FG.Set {
		ts = ts.Foreground(tcell.NewRGBColor(int32(st.FG.R), int32(st.FG.G), int32(st.FG.B)))
	}
	if st.BG.Set {
		ts = ts.Background(tcell.NewRGBColor(int32(st.BG.R), int32(st.BG.G), int32(st.BG.B)))
	}
	if st.Attr&tarang.AttrBold != 0 {
		ts = ts.Bold(true)
	}
	if st.Attr&tarang.AttrUnderline != 0 {
		ts = ts.Underline(true)
	}
	if st.Attr&tarang.AttrReverse != 0 {
		ts = ts.Reverse(true)
	}
	return ts
}
```

The frame pointer stays valid until the next `Advance`, `Resize`, `Reset`, or
`SetText` call.

## tview

`tview` v0.42 draws through `tcell/v2`. Embed a `*tview.Box` to satisfy the
`tview.Primitive` contract, then blit the frame inside `Draw`:

```go
import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type tarangView struct {
	*tview.Box
	player *tarang.Player
}

func newTarangView(p *tarang.Player) *tarangView {
	return &tarangView{Box: tview.NewBox(), player: p}
}

func (v *tarangView) Draw(screen tcell.Screen) {
	v.Box.DrawForSubclass(screen, v)
	x, y, w, h := v.GetInnerRect()

	f := v.player.Frame()
	for fy := 0; fy < min(h, f.Height()); fy++ {
		for fx := 0; fx < min(w, f.Width()); fx++ {
			c := f.At(fx, fy)
			if c.Width == 0 {
				continue
			}
			r, comb := c.Rune, []rune(nil)
			if c.Extra != "" {
				rs := []rune(c.Extra)
				r, comb = rs[0], rs[1:]
			}
			screen.SetContent(x+fx, y+fy, r, comb, cellStyle(c.Style))
		}
	}
}
```

Advance the player from the host loop (for example a `time.Ticker`) and call
`tview.Application.Draw()` when the frame changes.

## Writing a Custom Effect

An effect implements three methods:

```go
type Effect interface {
	Init(target Target, seed uint64)
	Step(dt time.Duration, dst *Frame) (changed bool, done bool)
	Reset()
}
```

A small reveal effect looks like this:

```go
type Reveal struct {
	target   tarang.Target
	duration time.Duration
	elapsed  time.Duration
	shown    int
}

func NewReveal(d time.Duration) *Reveal {
	return &Reveal{duration: d}
}

func (r *Reveal) Init(target tarang.Target, _ uint64) {
	r.target = target
	r.elapsed = 0
	r.shown = -1
}

func (r *Reveal) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if dt < 0 {
		dt = 0
	}
	r.elapsed += dt
	done := r.elapsed >= r.duration

	progress := 1.0
	if r.duration > 0 && !done {
		progress = float64(r.elapsed) / float64(r.duration)
	}
	shown := int(progress * float64(len(r.target.Glyphs)))
	if done {
		shown = len(r.target.Glyphs)
	}
	if shown == r.shown {
		return false, done
	}

	r.shown = shown
	dst.Clear(tarang.Style{})
	for i := 0; i < shown; i++ {
		g := r.target.Glyphs[i]
		dst.SetGlyph(g.X, g.Y, g, tarang.Style{})
	}
	return true, done
}

func (r *Reveal) Reset() {
	r.elapsed = 0
	r.shown = -1
}
```

Keep `Step` allocation-free by preallocating per-glyph state in `Init`, reuse
backing slices with `buf[:0]`, and make sure the final frame (when `done` is
true) draws every glyph at its target cell. Effects receive seeds from
`WithSeed` and should use `math/rand/v2` locally rather than a shared RNG.

## Environment and Accessibility

`tarang.FromEnv()` reads the process environment and returns options:

- `NO_COLOR` non-empty selects `ProfileNone`, dropping colors and keeping attributes.
- `REDUCED_MOTION` set to anything except `0` or `false` renders the final text immediately.
- `TERM=dumb` selects `ProfileNone` and reduced motion.

Options apply left to right, so put `FromEnv()` first and let explicit options
override it:

```go
p := tarang.New("hello", effects.Waves(),
	tarang.FromEnv(),
	tarang.WithColorProfile(tarang.ProfileTrueColor),
)
```

The Bubble Tea adapter follows the same rule. `WithAutoEnv()` prepends
`tarang.FromEnv()` before your player options:

```go
m := bttarang.New("hello", effects.Waves(),
	bttarang.WithAutoEnv(),
	bttarang.WithPlayerOptions(
		tarang.WithColorProfile(tarang.ProfileTrueColor),
	),
)
```

If you need a custom environment lookup for tests, call `tarang.EnvOptions` with
your own `func(string) (string, bool)` and pass the result to `tarang.New`.
