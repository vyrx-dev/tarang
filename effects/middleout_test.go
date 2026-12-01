package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

// middleOutTick is one terminaltexteffects frame at its native 60 FPS rate.
const middleOutTick = time.Second / 60

// middleOutPlayer returns a native-timing player whose Advance calls are not
// clamped, so a single middleOutTick call advances exactly one TTE tick.
func middleOutPlayer(text string, fx tarang.Effect, opts ...tarang.Option) *tarang.Player {
	return tarang.New(text, fx, append([]tarang.Option{
		tarang.WithSeed(3),
		tarang.WithMaxStep(time.Second),
	}, opts...)...)
}

func TestMiddleOutNativeFrames(t *testing.T) {
	p := middleOutPlayer("ab\ncd", effects.MiddleOut())

	// The center phase first collects every glyph on the canvas center row
	// (the bottom row of a two-row canvas).
	if got := p.Frame().PlainString(); got != "  \ncd" {
		t.Fatalf("tick 1 = %q, want %q", got, "  \ncd")
	}
	for tick := 2; tick <= 3; tick++ {
		p.Advance(middleOutTick)
		if got := p.Frame().PlainString(); got != "  \ncd" {
			t.Fatalf("tick %d = %q, want %q", tick, got, "  \ncd")
		}
		if p.Done() {
			t.Fatalf("finished during the center phase on tick %d", tick)
		}
	}

	// The full phase starts on tick 4 and holds the input layout while the
	// settle scene plays out.
	p.Advance(middleOutTick)
	if got := p.Frame().PlainString(); got != "ab\ncd" {
		t.Fatalf("tick 4 = %q, want %q", got, "ab\ncd")
	}

	ticks := 4
	for !p.Done() && ticks < 1000 {
		p.Advance(middleOutTick)
		ticks++
	}
	if !p.Done() {
		t.Fatal("effect did not finish")
	}
	// 2 center ticks + 66 ticks of the 11-frame, 6-tick settle scene, then one
	// host step that presents the finished frame before completion is reported.
	if ticks != 69 {
		t.Fatalf("finished on tick %d, want 69", ticks)
	}
}

func TestMiddleOutNativeDurationDefault(t *testing.T) {
	native := middleOutPlayer("abcd", effects.MiddleOut())
	explicitZero := middleOutPlayer("abcd", effects.MiddleOut(effects.WithMiddleOutDuration(0)))

	for tick := 1; tick <= 8; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithMiddleOutDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: WithMiddleOutDuration(0) done = %v, want %v", tick, got, want)
		}
		native.Advance(middleOutTick)
		explicitZero.Advance(middleOutTick)
	}
}

func TestMiddleOutDurationScaling(t *testing.T) {
	p := middleOutPlayer("ab\ncd", effects.MiddleOut(effects.WithMiddleOutDuration(400*time.Millisecond)))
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
	if got := p.Frame().PlainString(); got != "ab\ncd" {
		t.Fatalf("final plain = %q, want %q", got, "ab\ncd")
	}
}

func TestMiddleOutPhases(t *testing.T) {
	t.Run("horizontal center row", func(t *testing.T) {
		p := middleOutPlayer("ab\ncd", effects.MiddleOut())
		if got := p.Frame().PlainString(); got != "  \ncd" {
			t.Fatalf("tick 1 = %q, want the center row", got)
		}
	})

	t.Run("vertical center column", func(t *testing.T) {
		p := middleOutPlayer("ab\ncd", effects.MiddleOut(effects.WithMiddleOutVertical(true)))
		if got := p.Frame().PlainString(); got != "  \nd " {
			t.Fatalf("tick 1 = %q, want the center column", got)
		}
	})
}

func TestMiddleOutEase(t *testing.T) {
	linear := middleOutPlayer("abcdef", effects.MiddleOut(effects.WithMiddleOutEase(ease.Linear)))
	native := middleOutPlayer("abcdef", effects.MiddleOut())
	nilEase := middleOutPlayer("abcdef", effects.MiddleOut(effects.WithMiddleOutEase(nil)))

	if linear.View() == native.View() {
		t.Fatal("linear easing produced the same center-phase frame as in-out-sine")
	}
	if nilEase.View() != native.View() {
		t.Fatalf("nil ease view = %q, want the default %q", nilEase.View(), native.View())
	}
}

func TestMiddleOutGradient(t *testing.T) {
	g := tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))
	p := middleOutPlayer("a\nb", effects.MiddleOut(effects.WithMiddleOutGradient(g)))

	// The center phase paints the TTE starting color before the settle scene.
	if got, want := p.View(), " \n\x1b[38;2;255;255;255mb\x1b[0m"; got != want {
		t.Fatalf("tick 1 view = %q, want %q", got, want)
	}
	for !p.Done() {
		p.Advance(middleOutTick)
	}
	if got, want := p.View(), "\x1b[38;2;0;0;255ma\x1b[0m\n\x1b[38;2;255;0;0mb\x1b[0m"; got != want {
		t.Fatalf("final view = %q, want %q", got, want)
	}
}

func TestMiddleOutEmptyGradientUnstyled(t *testing.T) {
	p := middleOutPlayer("ab", effects.MiddleOut(effects.WithMiddleOutGradient(tarang.Gradient{})))
	for !p.Done() {
		if got := p.View(); strings.Contains(got, "\x1b") {
			t.Fatalf("frame %q contains ANSI styling with an empty gradient", got)
		}
		p.Advance(middleOutTick)
	}
	if got := p.View(); got != "ab" {
		t.Fatalf("final view = %q, want %q", got, "ab")
	}
}

func TestMiddleOutEmptyText(t *testing.T) {
	fx := effects.MiddleOut()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestMiddleOutWideGlyphs(t *testing.T) {
	const text = "你👨‍👩‍👧‍👦"
	p := middleOutPlayer(text, effects.MiddleOut())
	driveToDone(t, p)

	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func TestMiddleOutTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := middleOutPlayer("你好a", effects.MiddleOut(), tarang.WithSize(b.w, b.h))
			driveToDone(t, p)
			want := tarang.New("你好a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
			checkWideCellInvariant(t, p.Frame())
		})
	}
}

func TestMiddleOutDeterminismAndReset(t *testing.T) {
	run := func() string {
		p := middleOutPlayer("abcd", effects.MiddleOut())
		for range 3 {
			p.Advance(middleOutTick)
		}
		mid := p.View()
		driveToDone(t, p)
		return mid + "\n" + p.View()
	}
	first := run()
	if second := run(); second != first {
		t.Fatalf("determinism failed: %q vs %q", first, second)
	}

	p := middleOutPlayer("abcd", effects.MiddleOut())
	for range 3 {
		p.Advance(middleOutTick)
	}
	before := p.View()
	p.Reset()
	for range 3 {
		p.Advance(middleOutTick)
	}
	if got := p.View(); got != before {
		t.Fatalf("view after Reset = %q, want %q", got, before)
	}
}

func TestMiddleOutZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.MiddleOut())
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("MiddleOut allocs = %v, want 0", allocs)
	}
}

func BenchmarkMiddleOut80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.MiddleOut(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
