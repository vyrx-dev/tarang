package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestBurnCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Burn(effects.WithBurnDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)

	sawFlame := false
	for !p.Done() {
		p.Advance(20 * time.Millisecond)
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				switch p.Frame().At(x, y).Rune {
				case '\'', '.', '▖', '▙', '█', '▜', '▀', '▝':
					sawFlame = true
				}
			}
		}
	}
	if !sawFlame {
		t.Fatal("expected TTE flame symbols before the burn finished")
	}
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}

	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Burn allocs = %v, want 0", allocs)
	}
}

func TestBurnDeterminismAndReset(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Burn(effects.WithBurnDuration(400*time.Millisecond)),
			tarang.WithSeed(11),
			tarang.WithMaxStep(50*time.Millisecond),
		)
	}
	mid := func(p *tarang.Player) string {
		for range 4 {
			p.Advance(50 * time.Millisecond)
		}
		return p.View()
	}

	p1, p2 := newPlayer(), newPlayer()
	m1, m2 := mid(p1), mid(p2)
	if m1 != m2 {
		t.Fatalf("mid frames differ:\n%q\n%q", m1, m2)
	}
	for !p1.Done() {
		p1.Advance(50 * time.Millisecond)
	}
	for !p2.Done() {
		p2.Advance(50 * time.Millisecond)
	}
	if p1.View() != p2.View() {
		t.Fatal("final frames differ between identical seeds")
	}

	p3 := newPlayer()
	before := mid(p3)
	p3.Reset()
	after := mid(p3)
	if before != after {
		t.Fatalf("Reset changed the frame:\n%q\n%q", before, after)
	}
	for !p3.Done() {
		p3.Advance(50 * time.Millisecond)
	}
	if got := p3.Frame().PlainString(); got != "amit" {
		t.Fatalf("post-Reset final text = %q, want %q", got, "amit")
	}
}

func TestBurnEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Burn()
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
			effects.Burn(effects.WithBurnDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Burn(effects.WithBurnDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("emoji cluster", func(t *testing.T) {
		const text = "a👨‍👩‍👧‍👦b"
		p := tarang.New(text,
			effects.Burn(effects.WithBurnDuration(100*time.Millisecond)),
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
			effects.Burn(effects.WithBurnDuration(100*time.Millisecond)),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Burn(effects.WithBurnDuration(100 * time.Millisecond))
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

	t.Run("non-positive duration keeps default", func(t *testing.T) {
		def := effects.Burn()
		zero := effects.Burn(effects.WithBurnDuration(0))
		fDef := tarang.NewFrame(2, 1)
		fZero := tarang.NewFrame(2, 1)
		target := tarang.ParseTarget("ab", 2, 1)
		def.Init(target, 1)
		zero.Init(target, 1)

		var doneDef, doneZero bool
		for range 600 {
			_, doneDef = def.Step(16666667*time.Nanosecond, fDef)
			_, doneZero = zero.Step(16666667*time.Nanosecond, fZero)
			if doneDef != doneZero {
				t.Fatalf("WithBurnDuration(0) diverged from default: def=%v zero=%v", doneDef, doneZero)
			}
			if doneDef {
				break
			}
		}
		if !doneDef {
			t.Fatal("default Burn did not finish within 10s")
		}
		if fDef.PlainString() != fZero.PlainString() {
			t.Fatalf("final frame diverged: def=%q zero=%q", fDef.PlainString(), fZero.PlainString())
		}
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.Burn(effects.WithBurnDuration(2 * time.Second))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1999*time.Millisecond, f); dn {
			t.Fatal("finished before explicit 2s duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at explicit 2s duration")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("final plain = %q, want %q", got, "ab")
		}
	})

	t.Run("custom flame gradient applies", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Burn(effects.WithBurnFlameGradient(tarang.NewGradient(tarang.RGB(12, 34, 56)))),
			tarang.WithSeed(1),
		)
		if !strings.Contains(p.View(), "38;2;12;34;56") {
			t.Fatalf("initial view = %q, want custom flame color", p.View())
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Burn(
				effects.WithBurnDuration(100*time.Millisecond),
				effects.WithBurnGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func BenchmarkBurn80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Burn(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
