package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestMiddleOutTerminatesAndResets(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.MiddleOut(effects.WithMiddleOutDuration(400*time.Millisecond)),
			tarang.WithSeed(3),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
	}

	p := newPlayer()
	p.Advance(200 * time.Millisecond)
	mid := p.View()
	driveToDone(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}

	p.Reset()
	if got := p.View(); got == "amit" {
		t.Fatal("Reset left the settled text in place")
	}
	p.Advance(200 * time.Millisecond)
	if got := p.View(); got != mid {
		t.Fatalf("view after Reset = %q, want %q", got, mid)
	}

	other := newPlayer()
	other.Advance(200 * time.Millisecond)
	if got := other.View(); got != mid {
		t.Fatalf("same-seed mid view = %q, want %q", got, mid)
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
	p := tarang.New(text,
		effects.MiddleOut(effects.WithMiddleOutDuration(200*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	driveToDone(t, p)

	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func TestMiddleOutPhases(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)

	t.Run("horizontal center row", func(t *testing.T) {
		fx := effects.MiddleOut(
			effects.WithMiddleOutDuration(100*time.Millisecond),
			effects.WithMiddleOutEase(ease.Linear),
			effects.WithMiddleOutGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		fx.Step(45*time.Millisecond, f)
		if got := f.PlainString(); got != "  \ncd" {
			t.Fatalf("halfway frame = %q, want the center row", got)
		}
		if _, dn := fx.Step(55*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
		if got := f.PlainString(); got != "ab\ncd" {
			t.Fatalf("final frame = %q, want %q", got, "ab\ncd")
		}
	})

	t.Run("vertical center column", func(t *testing.T) {
		fx := effects.MiddleOut(
			effects.WithMiddleOutDuration(100*time.Millisecond),
			effects.WithMiddleOutEase(ease.Linear),
			effects.WithMiddleOutVertical(true),
			effects.WithMiddleOutGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		fx.Step(45*time.Millisecond, f)
		if got := f.PlainString(); got != " b\n d" {
			t.Fatalf("halfway frame = %q, want the center column", got)
		}
	})
}

func TestMiddleOutOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.MiddleOut(effects.WithMiddleOutDuration(0))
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
		fx := effects.MiddleOut(
			effects.WithMiddleOutDuration(100*time.Millisecond),
			effects.WithMiddleOutEase(nil),
			effects.WithMiddleOutGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != " b" {
			t.Fatalf("t=0 frame = %q, want glyphs stacked at the center", got)
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.MiddleOut(
				effects.WithMiddleOutDuration(100*time.Millisecond),
				effects.WithMiddleOutGradient(tarang.Gradient{}),
			),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})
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
