package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestPrintCompletionAndOptions(t *testing.T) {
	p := tarang.New("amit\nok",
		effects.Print(
			effects.WithPrintDuration(300*time.Millisecond),
			effects.WithPrintHead('#'),
			effects.WithPrintGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	if got := p.View(); !strings.Contains(got, "#") {
		t.Fatalf("start view %q lacks the custom print head", got)
	}
	for range 10 {
		if p.Done() {
			break
		}
		p.Advance(50 * time.Millisecond)
	}
	if !p.Done() {
		t.Fatal("Print did not finish")
	}
	if want := tarang.New("amit\nok", nil).Frame().PlainString(); p.View() != want {
		t.Fatalf("final view = %q, want %q", p.View(), want)
	}
}

func TestPrintDeterminismAndReset(t *testing.T) {
	run := func() (string, string) {
		p := tarang.New("amit",
			effects.Print(effects.WithPrintDuration(400*time.Millisecond)),
			tarang.WithSeed(9),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(150 * time.Millisecond)
		mid := p.View()
		for !p.Done() {
			p.Advance(50 * time.Millisecond)
		}
		return mid, p.View()
	}
	mid1, end1 := run()
	mid2, end2 := run()
	if mid1 != mid2 || end1 != "amit" || end2 != end1 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit",
		effects.Print(effects.WithPrintDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	p.Advance(150 * time.Millisecond)
	first := p.View()
	p.Reset()
	p.Advance(150 * time.Millisecond)
	if got := p.View(); got != first {
		t.Fatalf("view after Reset = %q, want %q", got, first)
	}
}

func TestPrintEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Print()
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
		const text = "你好👨‍👩‍👧‍👦a"
		p := tarang.New(text,
			effects.Print(effects.WithPrintDuration(200*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 20 {
			if p.Done() {
				break
			}
			p.Advance(50 * time.Millisecond)
		}
		if !p.Done() {
			t.Fatal("Print did not finish")
		}
		if got := p.View(); got != text {
			t.Fatalf("final view = %q, want %q", got, text)
		}
	})

	t.Run("head disabled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Print(
				effects.WithPrintHead(0),
				effects.WithPrintGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); strings.Contains(got, "█") || strings.Contains(got, "▓") {
			t.Fatalf("start view %q contains a print head", got)
		}
	})
}

func TestPrintZeroAlloc(t *testing.T) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Print(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Print allocs = %v, want 0", allocs)
	}
}

func BenchmarkPrint80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Print(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
