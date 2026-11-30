package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestDecryptDeterminismAndZeroAlloc(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Decrypt(effects.WithDecryptDuration(600*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 10 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		for !p.Done() {
			p.Advance(30 * time.Millisecond)
		}
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
	p := tarang.New("amit", effects.Decrypt(), tarang.WithSeed(42))
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(50 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Decrypt allocs = %v, want 0", allocs)
	}
}

func TestDecryptSettlesAndRewinds(t *testing.T) {
	p := tarang.New("amit",
		effects.Decrypt(effects.WithDecryptDuration(300*time.Millisecond)),
		tarang.WithSeed(7),
		tarang.WithMaxStep(200*time.Millisecond),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	start := p.View()
	p.Advance(150 * time.Millisecond)
	mid := p.View()
	if mid == start {
		t.Fatalf("mid view %q did not change from start %q", mid, start)
	}

	p.Reset()
	if got := p.View(); got != start {
		t.Fatalf("after Reset view = %q, want %q", got, start)
	}
	p.Advance(150 * time.Millisecond)
	if got := p.View(); got != mid {
		t.Fatalf("after Reset + Advance view = %q, want %q", got, mid)
	}

	for !p.Done() {
		p.Advance(50 * time.Millisecond)
	}
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}
}

func TestDecryptEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Decrypt()
		f := tarang.NewFrame(0, 0)
		fx.Init(tarang.ParseTarget("", 0, 0), 1)
		if ch, dn := fx.Step(0, f); !ch || !dn {
			t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
		}
		if ch, dn := fx.Step(0, f); ch || !dn {
			t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
		}
	})

	t.Run("single glyph", func(t *testing.T) {
		p := tarang.New("x",
			effects.Decrypt(effects.WithDecryptDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got == "x" {
			t.Fatal("single glyph locked before the scramble started")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Decrypt(
				effects.WithDecryptDuration(100*time.Millisecond),
				effects.WithDecryptGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got == "中" {
			t.Fatal("wide glyph locked before the scramble started")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Decrypt(
				effects.WithDecryptDuration(100*time.Millisecond),
				effects.WithDecryptGradient(tarang.Gradient{}),
			),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got == "a" {
			t.Fatal("clipped glyph locked before the scramble started")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Decrypt(
			effects.WithDecryptDuration(100*time.Millisecond),
			effects.WithDecryptGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		fx.Step(100*time.Millisecond, f)
		if _, dn := fx.Step(time.Second, f); !dn {
			t.Fatal("post-done step must stay done")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("post-done frame = %q, want %q", got, "ab")
		}
	})

	t.Run("invalid options keep defaults", func(t *testing.T) {
		fx := effects.Decrypt(
			effects.WithDecryptDuration(0),
			effects.WithDecryptRate(-time.Millisecond),
			effects.WithDecryptSymbols(nil),
			effects.WithDecryptGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1199*time.Millisecond, f); dn {
			t.Fatal("finished before the 1200ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1200ms default duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Decrypt(
				effects.WithDecryptDuration(100*time.Millisecond),
				effects.WithDecryptGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("unlocked view contains ANSI: %q", p.View())
		}
		p.Advance(100 * time.Millisecond)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("locked view contains ANSI: %q", p.View())
		}
	})
}

func BenchmarkDecrypt80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Decrypt(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
