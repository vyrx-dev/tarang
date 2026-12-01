package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// highlightTick is one terminaltexteffects frame at its native 60 FPS rate.
const highlightTick = time.Second / 60

// highlightPlayer returns a native-timing player whose Advance calls are not
// clamped, so a single highlightTick call advances exactly one TTE tick.
func highlightPlayer(text string, fx tarang.Effect, opts ...tarang.Option) *tarang.Player {
	return tarang.New(text, fx, append([]tarang.Option{
		tarang.WithSeed(9),
		tarang.WithMaxStep(time.Second),
	}, opts...)...)
}

// driveHighlight advances until the player finishes and returns the tick count.
func driveHighlight(t *testing.T, p *tarang.Player) int {
	t.Helper()
	ticks := 1
	for !p.Done() && ticks < 1000 {
		p.Advance(highlightTick)
		ticks++
	}
	if !p.Done() {
		t.Fatal("effect did not finish")
	}
	return ticks
}

func TestHighlightNativeFrames(t *testing.T) {
	p := highlightPlayer("ab", effects.Highlight())

	// The whole text is visible from the first tick in its base gradient color.
	if got, want := p.View(), "\x1b[38;2;138;0;138mab\x1b[0m"; got != want {
		t.Fatalf("tick 1 view = %q, want %q", got, want)
	}
	if p.Done() {
		t.Fatal("finished on the first tick")
	}

	// 100 sequence-easer steps plus the 30 ticks of a width-8 specular scene,
	// then one host step that presents the finished frame before completion.
	if ticks := driveHighlight(t, p); ticks != 130 {
		t.Fatalf("finished on tick %d, want 130", ticks)
	}
	if got, want := p.View(), "\x1b[38;2;138;0;138mab\x1b[0m"; got != want {
		t.Fatalf("final view = %q, want %q", got, want)
	}
}

func TestHighlightNativeDurationDefault(t *testing.T) {
	native := highlightPlayer("abcd", effects.Highlight())
	explicitZero := highlightPlayer("abcd", effects.Highlight(effects.WithHighlightDuration(0)))

	for tick := 1; tick <= 8; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithHighlightDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: WithHighlightDuration(0) done = %v, want %v", tick, got, want)
		}
		native.Advance(highlightTick)
		explicitZero.Advance(highlightTick)
	}
}

func TestHighlightDurationScaling(t *testing.T) {
	p := highlightPlayer("ab", effects.Highlight(effects.WithHighlightDuration(400*time.Millisecond)))
	if p.Done() {
		t.Fatal("finished before any time elapsed")
	}
	p.Advance(399 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
	}
	if got := p.Frame().PlainString(); got != "ab" {
		t.Fatalf("final plain = %q, want %q", got, "ab")
	}
}

func TestHighlightWidthTicks(t *testing.T) {
	// Each half of the band is `width` gradient steps shown for two ticks, plus
	// the host step that presents the finished frame.
	cases := []struct {
		width float64
		ticks int
	}{
		{1, 116},
		{2, 118},
		{8, 130},
	}
	for _, tc := range cases {
		p := highlightPlayer("ab", effects.Highlight(effects.WithHighlightWidth(tc.width)))
		if ticks := driveHighlight(t, p); ticks != tc.ticks {
			t.Fatalf("width %v finished on tick %d, want %d", tc.width, ticks, tc.ticks)
		}
	}
}

func TestHighlightBandBrightensBaseColor(t *testing.T) {
	p := highlightPlayer("abcd", effects.Highlight(effects.WithHighlightWidth(1)))

	// Groups are eased in on the 100-step sequence easer; the first group is
	// active from tick 44 and reaches the derived peak at tick 50.
	for range 49 {
		p.Advance(highlightTick)
	}
	if got, want := p.Frame().At(0, 0).Style.FG, tarang.RGB(242, 0, 241); got != want {
		t.Fatalf("first glyph band color = %v, want the brightened base %v", got, want)
	}
	if got, want := p.Frame().At(1, 0).Style.FG, tarang.RGB(138, 0, 138); got != want {
		t.Fatalf("second glyph color = %v, want the settled base %v", got, want)
	}
}

func TestHighlightDirection(t *testing.T) {
	left := highlightPlayer("abcd", effects.Highlight(
		effects.WithHighlightDirection(effects.LeftToRight),
		effects.WithHighlightWidth(1),
	))
	right := highlightPlayer("abcd", effects.Highlight(
		effects.WithHighlightDirection(effects.RightToLeft),
		effects.WithHighlightWidth(1),
	))
	for range 49 {
		left.Advance(highlightTick)
		right.Advance(highlightTick)
	}

	peak := tarang.RGB(242, 0, 241)
	base := tarang.RGB(138, 0, 138)
	if left.Frame().At(0, 0).Style.FG != peak || left.Frame().At(3, 0).Style.FG != base {
		t.Fatal("left-to-right band did not reach the first glyph before the last")
	}
	if right.Frame().At(3, 0).Style.FG != peak || right.Frame().At(0, 0).Style.FG != base {
		t.Fatal("right-to-left band did not reach the last glyph before the first")
	}
}

func TestHighlightCustomColor(t *testing.T) {
	p := highlightPlayer("abcd", effects.Highlight(
		effects.WithHighlightColor(tarang.RGB(1, 2, 3)),
		effects.WithHighlightDirection(effects.LeftToRight),
		effects.WithHighlightWidth(1),
	))
	for range 49 {
		p.Advance(highlightTick)
	}
	if got, want := p.Frame().At(0, 0).Style.FG, tarang.RGB(1, 2, 3); got != want {
		t.Fatalf("band color = %v, want the custom peak %v", got, want)
	}
	if got := p.Frame().At(1, 0).Style.FG; got == tarang.RGB(1, 2, 3) {
		t.Fatal("custom peak leaked outside the active group")
	}
}

func TestHighlightGradient(t *testing.T) {
	g := tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))
	p := highlightPlayer("a\nb", effects.Highlight(effects.WithHighlightGradient(g)))

	// The vertical gradient maps the top row to the last stop and the bottom
	// row to the first, and every glyph is visible from tick 1.
	if got, want := p.View(), "\x1b[38;2;0;0;255ma\x1b[0m\n\x1b[38;2;255;0;0mb\x1b[0m"; got != want {
		t.Fatalf("tick 1 view = %q, want %q", got, want)
	}
}

func TestHighlightEmptyGradientUnstyled(t *testing.T) {
	p := highlightPlayer("ab", effects.Highlight(effects.WithHighlightGradient(tarang.Gradient{})))
	for !p.Done() {
		if got := p.View(); strings.Contains(got, "\x1b") {
			t.Fatalf("frame %q contains ANSI styling with an empty gradient", got)
		}
		p.Advance(highlightTick)
	}
	if got := p.View(); got != "ab" {
		t.Fatalf("final view = %q, want %q", got, "ab")
	}
}

func TestHighlightEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Highlight())
}

func TestHighlightWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Highlight()
	})
}

func TestHighlightTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := highlightPlayer("你好a", effects.Highlight(), tarang.WithSize(b.w, b.h))
			driveToDone(t, p)
			want := tarang.New("你好a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
			checkWideCellInvariant(t, p.Frame())
		})
	}
}

func TestHighlightDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Highlight()
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestHighlightZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Highlight())
	buf := make([]byte, 0, 1<<10)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Highlight allocs = %v, want 0", allocs)
	}
}

func BenchmarkHighlight80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Highlight(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
