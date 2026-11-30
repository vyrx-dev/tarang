package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestPourTerminatesAndResets(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Pour(effects.WithPourDuration(400*time.Millisecond)),
			tarang.WithSeed(2),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
	}

	p := newPlayer()
	start := p.View()
	p.Advance(200 * time.Millisecond)
	mid := p.View()
	driveToDone(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}

	p.Reset()
	if got := p.View(); got != start {
		t.Fatalf("view after Reset = %q, want the initial frame %q", got, start)
	}
	p.Advance(200 * time.Millisecond)
	if got := p.View(); got != mid {
		t.Fatalf("view after Reset + Advance = %q, want %q", got, mid)
	}

	other := newPlayer()
	other.Advance(200 * time.Millisecond)
	if got := other.View(); got != mid {
		t.Fatalf("same-seed mid view = %q, want %q", got, mid)
	}
}

func TestPourEmptyText(t *testing.T) {
	fx := effects.Pour()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestPourWideGlyphs(t *testing.T) {
	const text = "你👨‍👩‍👧‍👦"
	p := tarang.New(text,
		effects.Pour(effects.WithPourDuration(200*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	driveToDone(t, p)

	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func TestPourSweepOrder(t *testing.T) {
	fx := effects.Pour(
		effects.WithPourDuration(100*time.Millisecond),
		effects.WithPourGradient(tarang.Gradient{}),
	)
	f := tarang.NewFrame(2, 2)
	fx.Init(tarang.ParseTarget("ab\ncd", 2, 2), 1)

	fx.Step(0, f)
	if got := f.PlainString(); got != "  \n  " {
		t.Fatalf("t=0 frame = %q, want every glyph off-frame", got)
	}
	fx.Step(60*time.Millisecond, f)
	if got := f.PlainString(); got != "ab\n d" {
		t.Fatalf("t=60ms frame = %q, want the first row poured and the second in progress", got)
	}
	fx.Step(20*time.Millisecond, f)
	if got := f.PlainString(); got != "ab\ncd" {
		t.Fatalf("t=80ms frame = %q, want both rows poured", got)
	}
	if _, dn := fx.Step(20*time.Millisecond, f); !dn {
		t.Fatal("did not finish at the configured duration")
	}
	if got := f.PlainString(); got != "ab\ncd" {
		t.Fatalf("final frame = %q, want %q", got, "ab\ncd")
	}
}

func TestPourDirections(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)
	for _, dir := range []effects.Direction{
		effects.LeftToRight,
		effects.RightToLeft,
		effects.TopToBottom,
		effects.BottomToTop,
		effects.Diagonal,
	} {
		fx := effects.Pour(
			effects.WithPourDuration(100*time.Millisecond),
			effects.WithPourDirection(dir),
			effects.WithPourGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != "  \n  " {
			t.Fatalf("direction %d t=0 frame = %q, want every glyph off-frame", dir, got)
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatalf("direction %d did not finish at the configured duration", dir)
		}
		if got := f.PlainString(); got != "ab\ncd" {
			t.Fatalf("direction %d final frame = %q, want %q", dir, got, "ab\ncd")
		}
	}
}

func TestPourOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Pour(effects.WithPourDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1399*time.Millisecond, f); dn {
			t.Fatal("finished before the 1400ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1400ms default duration")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		fx := effects.Pour(
			effects.WithPourDuration(100*time.Millisecond),
			effects.WithPourEase(nil),
			effects.WithPourGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != "  " {
			t.Fatalf("t=0 frame = %q, want every glyph off-frame", got)
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Pour(
				effects.WithPourDuration(100*time.Millisecond),
				effects.WithPourGradient(tarang.Gradient{}),
			),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})
}

func TestPourZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Pour())
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Pour allocs = %v, want 0", allocs)
	}
}

func BenchmarkPour80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Pour(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
