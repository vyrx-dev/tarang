package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

// expandTick is one terminaltexteffects frame at its native 60 FPS rate.
const expandTick = time.Second / 60

// expandPlayer returns a native-timing player whose Advance calls are not
// clamped, so a single expandTick call advances exactly one TTE tick.
func expandPlayer(text string, fx tarang.Effect, opts ...tarang.Option) *tarang.Player {
	return tarang.New(text, fx, append([]tarang.Option{
		tarang.WithSeed(7),
		tarang.WithMaxStep(time.Second),
	}, opts...)...)
}

func TestExpandNativeFrames(t *testing.T) {
	p := expandPlayer("ab", effects.Expand())

	// TTE's canvas center for a 2x1 canvas is the left cell; both glyphs start
	// there and the higher ID wins, so the first frame shows only "b".
	if got := p.Frame().PlainString(); got != "b " {
		t.Fatalf("tick 1 = %q, want %q", got, "b ")
	}
	if p.Done() {
		t.Fatal("finished on the first tick")
	}

	p.Advance(expandTick)
	if got := p.Frame().PlainString(); got != "ab" {
		t.Fatalf("tick 2 = %q, want %q", got, "ab")
	}
	if p.Done() {
		t.Fatal("finished before the third tick")
	}

	p.Advance(expandTick)
	if p.Done() {
		t.Fatal("finished while the final frame was still being shown")
	}
	if got := p.View(); got != "\x1b[38;2;138;0;138mab\x1b[0m" {
		t.Fatalf("final view = %q, want the first spectrum color", got)
	}

	p.Advance(expandTick)
	if !p.Done() {
		t.Fatal("did not report completion after the final frame")
	}
}

func TestExpandNativeDurationDefault(t *testing.T) {
	native := expandPlayer("abcd", effects.Expand())
	explicitZero := expandPlayer("abcd", effects.Expand(effects.WithExpandDuration(0)))

	for tick := 1; tick <= 8; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithExpandDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: WithExpandDuration(0) done = %v, want %v", tick, got, want)
		}
		native.Advance(expandTick)
		explicitZero.Advance(expandTick)
	}
	if !native.Done() {
		t.Fatal("native expand did not finish within eight ticks")
	}
}

func TestExpandDurationScaling(t *testing.T) {
	p := expandPlayer("ab", effects.Expand(effects.WithExpandDuration(400*time.Millisecond)))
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

func TestExpandSingleGlyphDuration(t *testing.T) {
	// A glyph already at the canvas center completes after one tick, which must
	// still wait for an explicit duration.
	p := expandPlayer("a", effects.Expand(effects.WithExpandDuration(200*time.Millisecond)), tarang.WithSize(1, 1))
	if p.Done() {
		t.Fatal("single glyph finished at t=0")
	}
	p.Advance(199 * time.Millisecond)
	if p.Done() {
		t.Fatal("single glyph finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("single glyph did not finish at the configured duration")
	}
}

func TestExpandEmptyText(t *testing.T) {
	fx := effects.Expand()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestExpandWideGlyphs(t *testing.T) {
	const text = "你👨‍👩‍👧‍👦"
	p := expandPlayer(text, effects.Expand())
	driveToDone(t, p)

	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func TestExpandTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := expandPlayer("你好a", effects.Expand(), tarang.WithSize(b.w, b.h))
			driveToDone(t, p)
			want := tarang.New("你好a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
			checkWideCellInvariant(t, p.Frame())
		})
	}
}

func TestExpandEase(t *testing.T) {
	linear := expandPlayer("abcd", effects.Expand(effects.WithExpandEase(ease.Linear)))
	native := expandPlayer("abcd", effects.Expand())
	nilEase := expandPlayer("abcd", effects.Expand(effects.WithExpandEase(nil)))

	for tick := 1; tick <= 3; tick++ {
		linear.Advance(expandTick)
		native.Advance(expandTick)
		nilEase.Advance(expandTick)
	}
	if linear.View() == native.View() {
		t.Fatal("linear easing produced the same mid frame as in-out-quart")
	}
	if nilEase.View() != native.View() {
		t.Fatalf("nil ease view = %q, want the default %q", nilEase.View(), native.View())
	}
}

func TestExpandGradient(t *testing.T) {
	g := tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))
	p := expandPlayer("a\nb", effects.Expand(effects.WithExpandGradient(g)))

	// The glyph already at the canvas center completes its path first, drops to
	// layer 0, and is painted under the still-moving glyph in layer 1.
	if got, want := p.View(), " \n\x1b[38;2;255;0;0ma\x1b[0m"; got != want {
		t.Fatalf("tick 1 view = %q, want %q", got, want)
	}
	for !p.Done() {
		p.Advance(expandTick)
	}
	if got, want := p.View(), "\x1b[38;2;0;0;255ma\x1b[0m\n\x1b[38;2;255;0;0mb\x1b[0m"; got != want {
		t.Fatalf("final view = %q, want %q", got, want)
	}
}

func TestExpandEmptyGradientUnstyled(t *testing.T) {
	p := expandPlayer("ab", effects.Expand(effects.WithExpandGradient(tarang.Gradient{})))
	for !p.Done() {
		if got := p.View(); strings.Contains(got, "\x1b") {
			t.Fatalf("frame %q contains ANSI styling with an empty gradient", got)
		}
		p.Advance(expandTick)
	}
	if got := p.View(); got != "ab" {
		t.Fatalf("final view = %q, want %q", got, "ab")
	}
}

func TestExpandDeterminismAndReset(t *testing.T) {
	run := func() string {
		p := expandPlayer("abcd", effects.Expand())
		for range 2 {
			p.Advance(expandTick)
		}
		mid := p.View()
		driveToDone(t, p)
		return mid + "\n" + p.View()
	}
	first := run()
	if second := run(); second != first {
		t.Fatalf("determinism failed: %q vs %q", first, second)
	}

	p := expandPlayer("abcd", effects.Expand())
	for range 2 {
		p.Advance(expandTick)
	}
	before := p.View()
	p.Reset()
	for range 2 {
		p.Advance(expandTick)
	}
	if got := p.View(); got != before {
		t.Fatalf("view after Reset = %q, want %q", got, before)
	}
}

func TestExpandZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Expand())
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Expand allocs = %v, want 0", allocs)
	}
}

func BenchmarkExpand80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Expand(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
