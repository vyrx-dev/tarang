package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestScatteredDeterminismAndReset(t *testing.T) {
	newPlayer := func(seed uint64) *tarang.Player {
		return tarang.New("amit",
			effects.Scattered(effects.WithScatteredDuration(400*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithSize(8, 3),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
	}
	want := tarang.New("amit", nil, tarang.WithSize(8, 3)).Frame().PlainString()

	p := newPlayer(11)
	start := p.View()
	p.Advance(100 * time.Millisecond)
	mid := p.View()
	driveToDone(t, p)
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}

	p.Reset()
	if got := p.View(); got != start {
		t.Fatalf("view after Reset = %q, want the initial frame %q", got, start)
	}
	p.Advance(100 * time.Millisecond)
	if got := p.View(); got != mid {
		t.Fatalf("view after Reset + Advance = %q, want %q", got, mid)
	}

	other := newPlayer(11)
	other.Advance(100 * time.Millisecond)
	if got := other.View(); got != mid {
		t.Fatalf("same-seed mid view = %q, want %q", got, mid)
	}
	if got := newPlayer(12).View(); got == start {
		t.Fatal("different seeds produced the same scattered start")
	}
}

func TestScatteredEmptyText(t *testing.T) {
	fx := effects.Scattered()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestScatteredWideGlyphs(t *testing.T) {
	const text = "你👨‍👩‍👧‍👦"
	p := tarang.New(text,
		effects.Scattered(effects.WithScatteredDuration(200*time.Millisecond)),
		tarang.WithSeed(9),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	driveToDone(t, p)

	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func TestScatteredOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Scattered(effects.WithScatteredDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1299*time.Millisecond, f); dn {
			t.Fatal("finished before the 1300ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1300ms default duration")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		fx := effects.Scattered(
			effects.WithScatteredDuration(100*time.Millisecond),
			effects.WithScatteredEase(nil),
			effects.WithScatteredGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Scattered(
				effects.WithScatteredDuration(100*time.Millisecond),
				effects.WithScatteredGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})
}

func TestScatteredZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Scattered(), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Scattered allocs = %v, want 0", allocs)
	}
}

func BenchmarkScattered80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Scattered(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
