package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// checkParticleWide asserts every cell is a coherent narrow cell, wide lead
// with its continuation partner, or a continuation owned by a wide lead.
func checkParticleWide(t *testing.T, f *tarang.Frame) {
	t.Helper()
	w, h := f.Width(), f.Height()
	for y := range h {
		for x := range w {
			c := f.At(x, y)
			switch c.Width {
			case 0:
				if x == 0 || f.At(x-1, y).Width != 2 {
					t.Fatalf("orphan continuation cell at (%d,%d)", x, y)
				}
			case 1:
				if c.Rune == 0 && c.Extra == "" {
					t.Fatalf("narrow cell at (%d,%d) has no content", x, y)
				}
			case 2:
				if x+1 >= w || f.At(x+1, y).Width != 0 {
					t.Fatalf("wide lead at (%d,%d) lacks a continuation partner", x, y)
				}
			default:
				t.Fatalf("cell at (%d,%d) has width %d, want 0..2", x, y, c.Width)
			}
		}
	}
}

func bouncyBallsDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 400 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("BouncyBalls did not finish")
}

func TestBouncyBallsFinalFrame(t *testing.T) {
	p := tarang.New("amit",
		effects.BouncyBalls(effects.WithBouncyBallsDuration(300*time.Millisecond)),
		tarang.WithSeed(7),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	bouncyBallsDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}
}

func TestBouncyBallsEmptyText(t *testing.T) {
	fx := effects.BouncyBalls()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestBouncyBallsDeterminism(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.BouncyBalls(effects.WithBouncyBallsDuration(600*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 6 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		bouncyBallsDrive(t, p)
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit",
		effects.BouncyBalls(effects.WithBouncyBallsDuration(600*time.Millisecond)),
		tarang.WithSeed(42),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	p.Advance(90 * time.Millisecond)
	want := p.View()
	p.Reset()
	p.Advance(90 * time.Millisecond)
	if got := p.View(); got != want {
		t.Fatalf("view after Reset = %q, want %q", got, want)
	}
}

func TestBouncyBallsWideGlyphs(t *testing.T) {
	text := "你a👨‍👩‍👧‍👦b"
	p := tarang.New(text,
		effects.BouncyBalls(effects.WithBouncyBallsDuration(300*time.Millisecond)),
		tarang.WithSize(20, 4),
		tarang.WithSeed(3),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for range 15 {
		if p.Done() {
			break
		}
		p.Advance(20 * time.Millisecond)
		checkParticleWide(t, p.Frame())
	}
	bouncyBallsDrive(t, p)
	checkParticleWide(t, p.Frame())
	want := tarang.New(text, nil, tarang.WithSize(20, 4)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestBouncyBallsOptions(t *testing.T) {
	t.Run("custom symbol renders in flight", func(t *testing.T) {
		p := tarang.New("a",
			effects.BouncyBalls(
				effects.WithBouncyBallsDuration(500*time.Millisecond),
				effects.WithBouncyBallsSymbol('o'),
				effects.WithBouncyBallsGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		found := false
		for range 60 {
			if p.Done() {
				break
			}
			p.Advance(10 * time.Millisecond)
			if strings.Contains(p.View(), "o") {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("custom ball symbol never rendered")
		}
	})

	t.Run("duration", func(t *testing.T) {
		p := tarang.New("a",
			effects.BouncyBalls(effects.WithBouncyBallsDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(99 * time.Millisecond)
		if p.Done() {
			t.Fatal("finished before the configured duration")
		}
		p.Advance(time.Millisecond)
		if !p.Done() {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient stays unstyled", func(t *testing.T) {
		p := tarang.New("a",
			effects.BouncyBalls(
				effects.WithBouncyBallsDuration(400*time.Millisecond),
				effects.WithBouncyBallsGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		for range 50 {
			if p.Done() {
				break
			}
			p.Advance(10 * time.Millisecond)
			if strings.Contains(p.View(), "\x1b") {
				t.Fatalf("empty gradient produced ANSI: %q", p.View())
			}
		}
	})
}

func BenchmarkBouncyBalls80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.BouncyBalls(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
