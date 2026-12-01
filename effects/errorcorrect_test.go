package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// errorCorrectTick is one native terminaltexteffects 60 FPS frame.
const errorCorrectTick = time.Second/60 + time.Nanosecond

func errorCorrectTicks(t *testing.T, text string, fx tarang.Effect, opts ...tarang.Option) int {
	t.Helper()
	all := append([]tarang.Option{tarang.WithColorProfile(tarang.ProfileNone)}, opts...)
	p := tarang.New(text, fx, all...)
	ticks := 1
	for !p.Done() && ticks < 4000 {
		p.Advance(errorCorrectTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 4000 native ticks")
	}
	return ticks
}

func TestErrorCorrectNativeTicks(t *testing.T) {
	// TTE's one swapped pair runs 138 ticks; Tarang reports completion one host
	// step after the final frame.
	if got := errorCorrectTicks(t, "abc", effects.ErrorCorrect()); got != 139 {
		t.Fatalf("native ticks for abc = %d, want 139", got)
	}
	// A four-cell row selects one pair by default (10% of four is one pair
	// after rounding) and keeps the same tick count.
	if got := errorCorrectTicks(t, "abcd", effects.ErrorCorrect()); got != 140 {
		t.Fatalf("native ticks for abcd = %d, want 140", got)
	}
}

func TestErrorCorrectFirstFrame(t *testing.T) {
	p := tarang.New("abc", effects.ErrorCorrect())
	if got, want := p.View(), "\x1b[38;2;231;76;60m▓▓\x1b[38;2;138;0;138mc\x1b[0m"; got != want {
		t.Fatalf("first view = %q, want %q", got, want)
	}

	plain := tarang.New("abcd", effects.ErrorCorrect(), tarang.WithColorProfile(tarang.ProfileNone))
	if got, want := plain.View(), "a▓c▓"; got != want {
		t.Fatalf("first plain view = %q, want %q", got, want)
	}
}

func TestErrorCorrectNativeDurationDefault(t *testing.T) {
	native := tarang.New("abcd", effects.ErrorCorrect(), tarang.WithColorProfile(tarang.ProfileNone))
	explicitZero := tarang.New("abcd",
		effects.ErrorCorrect(effects.WithErrorCorrectDuration(0)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for tick := 1; tick <= 50; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithErrorCorrectDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: WithErrorCorrectDuration(0) done = %v, want %v", tick, got, want)
		}
		native.Advance(errorCorrectTick)
		explicitZero.Advance(errorCorrectTick)
	}
}

func TestErrorCorrectDurationScaling(t *testing.T) {
	p := tarang.New("abcd",
		effects.ErrorCorrect(effects.WithErrorCorrectDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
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
	if got := p.View(); got != "abcd" {
		t.Fatalf("final view = %q, want %q", got, "abcd")
	}
}

func TestErrorCorrectFinalGradient(t *testing.T) {
	// The vertical final gradient runs from #8A008A at the bottom row to
	// #FFFFFF at the top row of the text bounding box.
	p := tarang.New("a\nb", effects.ErrorCorrect())
	driveToDone(t, p)
	want := "\x1b[38;2;255;255;255ma\x1b[0m\n\x1b[38;2;138;0;138mb\x1b[0m"
	if got := p.View(); got != want {
		t.Fatalf("final view = %q, want %q", got, want)
	}
}

func TestErrorCorrectDeterminismAndReset(t *testing.T) {
	run := func() []string {
		p := tarang.New("amit\ntarang", effects.ErrorCorrect(), tarang.WithColorProfile(tarang.ProfileNone))
		views := make([]string, 0, 40)
		for range 40 {
			views = append(views, p.View())
			p.Advance(errorCorrectTick)
		}
		return views
	}
	first := run()
	second := run()
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("determinism failed at frame %d: %q vs %q", i, first[i], second[i])
		}
	}

	p := tarang.New("amit\ntarang", effects.ErrorCorrect(), tarang.WithColorProfile(tarang.ProfileNone))
	for range 20 {
		p.Advance(errorCorrectTick)
	}
	before := p.View()
	p.Reset()
	for range 20 {
		p.Advance(errorCorrectTick)
	}
	if got := p.View(); got != before {
		t.Fatalf("view after Reset = %q, want %q", got, before)
	}
}

func TestErrorCorrectCustomColors(t *testing.T) {
	t.Run("error color", func(t *testing.T) {
		p := tarang.New("abc",
			effects.ErrorCorrect(effects.WithErrorCorrectErrorColor(tarang.RGB(255, 0, 0))),
		)
		if got := p.View(); !strings.Contains(got, "\x1b[38;2;255;0;0m") {
			t.Fatalf("first view %q lacks the custom error color", got)
		}
	})

	t.Run("fixed color", func(t *testing.T) {
		p := tarang.New("abc",
			effects.ErrorCorrect(effects.WithErrorCorrectFixedColor(tarang.RGB(0, 0, 255))),
		)
		saw := false
		for !p.Done() {
			if strings.Contains(p.View(), "\x1b[38;2;0;0;255m") {
				saw = true
				break
			}
			p.Advance(errorCorrectTick)
		}
		if !saw {
			t.Fatal("custom fixed color never appeared")
		}
	})
}

func TestErrorCorrectRatioClamps(t *testing.T) {
	for _, ratio := range []float64{-1, 0, 0.5, 1, 2} {
		p := tarang.New("abcd",
			effects.ErrorCorrect(
				effects.WithErrorCorrectDuration(100*time.Millisecond),
				effects.WithErrorCorrectSwapRatio(ratio),
				effects.WithErrorCorrectGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "abcd" {
			t.Fatalf("ratio %v: done=%v view=%q", ratio, p.Done(), p.View())
		}
	}
}

func TestErrorCorrectFullSwap(t *testing.T) {
	p := tarang.New("abcd",
		effects.ErrorCorrect(effects.WithErrorCorrectSwapRatio(1)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	if got, want := p.View(), "c▓a▓"; got != want {
		t.Fatalf("first view = %q, want %q", got, want)
	}
}

func TestErrorCorrectEmptyGradientSettlesUnstyled(t *testing.T) {
	p := tarang.New("abcd",
		effects.ErrorCorrect(effects.WithErrorCorrectGradient(tarang.Gradient{})),
		tarang.WithSeed(2),
	)
	driveToDone(t, p)
	if got := p.View(); got != "abcd" {
		t.Fatalf("final view = %q, want %q", got, "abcd")
	}
}

func TestErrorCorrectEmptyText(t *testing.T) {
	fx := effects.ErrorCorrect()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestErrorCorrectWideGlyphs(t *testing.T) {
	const text = "你好👨‍👩‍👧‍👦ab"
	p := tarang.New(text, effects.ErrorCorrect(), tarang.WithColorProfile(tarang.ProfileNone))
	for !p.Done() {
		checkWideCellInvariant(t, p.Frame())
		p.Advance(errorCorrectTick)
	}
	checkWideCellInvariant(t, p.Frame())
	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestErrorCorrectTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := tarang.New("你好a", effects.ErrorCorrect(),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithSize(b.w, b.h),
			)
			driveToDone(t, p)
			want := tarang.New("你好a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
			checkWideCellInvariant(t, p.Frame())
		})
	}
}

func TestErrorCorrectZeroAlloc(t *testing.T) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.ErrorCorrect(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("ErrorCorrect allocs = %v, want 0", allocs)
	}
}

func BenchmarkErrorCorrect80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.ErrorCorrect(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
