package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func fireworksDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 500 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("Fireworks did not finish")
}

func TestFireworksFinalFrame(t *testing.T) {
	p := tarang.New("amit",
		effects.Fireworks(effects.WithFireworksDuration(400*time.Millisecond)),
		tarang.WithSeed(7),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	fireworksDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}
}

func TestFireworksEmptyText(t *testing.T) {
	fx := effects.Fireworks()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestFireworksDeterminism(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Fireworks(effects.WithFireworksDuration(700*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 8 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		fireworksDrive(t, p)
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit",
		effects.Fireworks(effects.WithFireworksDuration(700*time.Millisecond)),
		tarang.WithSeed(42),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	p.Advance(120 * time.Millisecond)
	want := p.View()
	p.Reset()
	p.Advance(120 * time.Millisecond)
	if got := p.View(); got != want {
		t.Fatalf("view after Reset = %q, want %q", got, want)
	}
}

func TestFireworksWideGlyphs(t *testing.T) {
	text := "你a👨‍👩‍👧‍👦b"
	p := tarang.New(text,
		effects.Fireworks(effects.WithFireworksDuration(400*time.Millisecond)),
		tarang.WithSize(20, 4),
		tarang.WithSeed(3),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for range 20 {
		if p.Done() {
			break
		}
		p.Advance(20 * time.Millisecond)
		checkParticleWide(t, p.Frame())
	}
	fireworksDrive(t, p)
	checkParticleWide(t, p.Frame())
	want := tarang.New(text, nil, tarang.WithSize(20, 4)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestFireworksOptions(t *testing.T) {
	newPlayer := func(shells int) *tarang.Player {
		return tarang.New("amit",
			effects.Fireworks(
				effects.WithFireworksDuration(800*time.Millisecond),
				effects.WithFireworksShells(shells),
			),
			tarang.WithSeed(9),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
	}

	t.Run("shell count clamps to one", func(t *testing.T) {
		one := newPlayer(1)
		zero := newPlayer(0)
		one.Advance(250 * time.Millisecond)
		zero.Advance(250 * time.Millisecond)
		if one.View() != zero.View() {
			t.Fatalf("shells=0 view = %q, want the shells=1 view %q", zero.View(), one.View())
		}
	})

	t.Run("shell count changes the display", func(t *testing.T) {
		one := newPlayer(1)
		many := newPlayer(4)
		one.Advance(300 * time.Millisecond)
		many.Advance(300 * time.Millisecond)
		if one.View() == many.View() {
			t.Fatal("shells=1 and shells=4 rendered identical frames")
		}
	})

	t.Run("duration", func(t *testing.T) {
		p := tarang.New("a",
			effects.Fireworks(effects.WithFireworksDuration(100*time.Millisecond)),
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
		p := tarang.New("amit",
			effects.Fireworks(
				effects.WithFireworksDuration(500*time.Millisecond),
				effects.WithFireworksGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		for range 60 {
			if p.Done() {
				break
			}
			p.Advance(10 * time.Millisecond)
			if strings.Contains(p.View(), "\x1b") {
				t.Fatalf("empty gradient produced ANSI: %q", p.View())
			}
		}
	})

	t.Run("non-positive duration keeps native timing and launch symbol", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Fireworks(effects.WithFireworksDuration(0)),
			tarang.WithSize(10, 8),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if !strings.Contains(p.View(), "o") {
			t.Fatalf("expected launch shell symbol 'o' at tick 0, got %q", p.View())
		}
		for range 500 {
			if p.Done() {
				break
			}
			p.Advance(50 * time.Millisecond)
		}
		if !p.Done() {
			t.Fatal("Fireworks native timing did not complete")
		}
		if got := strings.TrimSpace(p.View()); got != "amit" {
			t.Fatalf("final view = %q, want %q", got, "amit")
		}
	})

	t.Run("zero alloc in steady state", func(t *testing.T) {
		line := strings.Repeat("x", 40)
		text := strings.Repeat(line+"\n", 9) + line
		p := tarang.New(text, effects.Fireworks(), tarang.WithSize(40, 10), tarang.WithSeed(1))
		buf := make([]byte, 0, 1<<18)
		allocs := testing.AllocsPerRun(20, func() {
			p.Reset()
			p.Advance(33 * time.Millisecond)
			buf = p.AppendANSI(buf[:0])
		})
		if allocs != 0 {
			t.Fatalf("Fireworks allocs = %v, want 0", allocs)
		}
	})
}

func BenchmarkFireworks80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Fireworks(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
