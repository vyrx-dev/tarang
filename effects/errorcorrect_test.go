package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestErrorCorrectCompletion(t *testing.T) {
	p := tarang.New("amit\nok",
		effects.ErrorCorrect(effects.WithErrorCorrectDuration(500*time.Millisecond)),
		tarang.WithSeed(11),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	for range 20 {
		if p.Done() {
			break
		}
		p.Advance(50 * time.Millisecond)
	}
	if !p.Done() {
		t.Fatal("ErrorCorrect did not finish")
	}
	if want := tarang.New("amit\nok", nil).Frame().PlainString(); p.View() != want {
		t.Fatalf("final view = %q, want %q", p.View(), want)
	}
}

func TestErrorCorrectDeterminismAndReset(t *testing.T) {
	run := func(seed uint64) (string, string) {
		p := tarang.New("amit\ntarang",
			effects.ErrorCorrect(effects.WithErrorCorrectDuration(600*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(300 * time.Millisecond)
		mid := p.View()
		for !p.Done() {
			p.Advance(50 * time.Millisecond)
		}
		return mid, p.View()
	}
	want := tarang.New("amit\ntarang", nil).Frame().PlainString()
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != want || end2 != end1 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit\ntarang",
		effects.ErrorCorrect(effects.WithErrorCorrectDuration(600*time.Millisecond)),
		tarang.WithSeed(42),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	p.Advance(300 * time.Millisecond)
	first := p.View()
	p.Reset()
	p.Advance(300 * time.Millisecond)
	if got := p.View(); got != first {
		t.Fatalf("view after Reset = %q, want %q", got, first)
	}
}

func TestErrorCorrectEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.ErrorCorrect()
		f := tarang.NewFrame(0, 0)
		fx.Init(tarang.ParseTarget("", 0, 0), 1)
		if ch, dn := fx.Step(0, f); !ch || !dn {
			t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
		}
		if ch, dn := fx.Step(0, f); ch || !dn {
			t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
		}
	})

	t.Run("wide glyphs", func(t *testing.T) {
		const text = "你好👨‍👩‍👧‍👦ab"
		p := tarang.New(text,
			effects.ErrorCorrect(effects.WithErrorCorrectDuration(200*time.Millisecond)),
			tarang.WithSeed(7),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 20 {
			if p.Done() {
				break
			}
			p.Advance(50 * time.Millisecond)
		}
		if !p.Done() {
			t.Fatal("ErrorCorrect did not finish")
		}
		if got := p.View(); got != text {
			t.Fatalf("final view = %q, want %q", got, text)
		}
	})

	t.Run("custom error color", func(t *testing.T) {
		p := tarang.New("abcd",
			effects.ErrorCorrect(
				effects.WithErrorCorrectErrorColor(tarang.RGB(255, 0, 0)),
			),
			tarang.WithSeed(2),
		)
		if got := p.View(); !strings.Contains(got, "\x1b[38;2;255;0;0m") {
			t.Fatalf("start view %q lacks the custom error color", got)
		}
	})

	t.Run("ratio clamps", func(t *testing.T) {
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
	})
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
