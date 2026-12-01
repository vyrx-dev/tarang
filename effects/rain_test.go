package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestRainDeterminismAndZeroAlloc(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Rain(effects.WithRainDuration(600*time.Millisecond)),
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
	p := tarang.New("amit", effects.Rain(), tarang.WithSeed(42))
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(50 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Rain allocs = %v, want 0", allocs)
	}
}

func TestRainSettlesAndRewinds(t *testing.T) {
	p := tarang.New("amit",
		effects.Rain(effects.WithRainDuration(300*time.Millisecond)),
		tarang.WithSeed(5),
		tarang.WithMaxStep(200*time.Millisecond),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	start := p.View()
	p.Advance(150 * time.Millisecond)
	mid := p.View()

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

func TestRainEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Rain()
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
			effects.Rain(
				effects.WithRainDuration(100*time.Millisecond),
				effects.WithRainGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if p.Done() {
			t.Fatal("single glyph finished immediately at t=0")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Rain(
				effects.WithRainDuration(100*time.Millisecond),
				effects.WithRainGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if p.Done() {
			t.Fatal("wide glyph finished immediately at t=0")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("emoji cluster", func(t *testing.T) {
		const text = "a👨‍👩‍👧‍👦b"
		p := tarang.New(text,
			effects.Rain(effects.WithRainDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != text {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), text)
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Rain(
				effects.WithRainDuration(100*time.Millisecond),
				effects.WithRainGradient(tarang.Gradient{}),
			),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if p.Done() {
			t.Fatal("clipped glyph finished immediately at t=0")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Rain(
			effects.WithRainDuration(100*time.Millisecond),
			effects.WithRainGradient(tarang.Gradient{}),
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
		def := effects.Rain()
		zero := effects.Rain(
			effects.WithRainDuration(0),
			effects.WithRainEase(nil),
		)
		fDef := tarang.NewFrame(4, 4)
		fZero := tarang.NewFrame(4, 4)
		target := tarang.ParseTarget("\n\n\namit", 4, 4)
		def.Init(target, 1)
		zero.Init(target, 1)

		var doneDef, doneZero bool
		for range 600 {
			_, doneDef = def.Step(16666667*time.Nanosecond, fDef)
			_, doneZero = zero.Step(16666667*time.Nanosecond, fZero)
			if doneDef != doneZero {
				t.Fatalf("invalid options diverged from default: def=%v zero=%v", doneDef, doneZero)
			}
			if doneDef {
				break
			}
		}
		if !doneDef {
			t.Fatal("default Rain did not finish within 10s")
		}
		if fDef.PlainString() != fZero.PlainString() {
			t.Fatalf("final frame diverged: def=%q zero=%q", fDef.PlainString(), fZero.PlainString())
		}
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.Rain(effects.WithRainDuration(2 * time.Second))
		f := tarang.NewFrame(4, 4)
		fx.Init(tarang.ParseTarget("\n\n\namit", 4, 4), 1)
		if _, dn := fx.Step(1999*time.Millisecond, f); dn {
			t.Fatal("finished before explicit 2s duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at explicit 2s duration")
		}
		if got := f.PlainString(); got != "    \n    \n    \namit" {
			t.Fatalf("final plain = %q, want %q", got, "    \n    \n    \namit")
		}
	})

	t.Run("raindrop symbols and custom drop color", func(t *testing.T) {
		p := tarang.New("\n\n\n\namit",
			effects.Rain(
				effects.WithRainDuration(400*time.Millisecond),
				effects.WithRainEase(ease.Linear),
				effects.WithRainDropColor(tarang.RGB(7, 8, 9)),
			),
			tarang.WithSeed(1),
		)
		sawDrop := false
		sawColor := false
		for !p.Done() {
			if strings.Contains(p.View(), "38;2;7;8;9") {
				sawColor = true
			}
			for _, r := range p.Frame().PlainString() {
				switch r {
				case 'o', '.', ',', '*', '|':
					sawDrop = true
				}
			}
			p.Advance(16 * time.Millisecond)
		}
		if !sawDrop {
			t.Fatal("expected TTE raindrop symbols while falling")
		}
		if !sawColor {
			t.Fatal("expected custom raindrop color while falling")
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Rain(
				effects.WithRainDuration(100*time.Millisecond),
				effects.WithRainGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		p.Advance(100 * time.Millisecond)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func BenchmarkRain80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Rain(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
