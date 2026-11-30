package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func crumbleDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 500 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("Crumble did not finish")
}

func TestCrumbleFinalFrame(t *testing.T) {
	p := tarang.New("amit",
		effects.Crumble(effects.WithCrumbleDuration(400*time.Millisecond)),
		tarang.WithSeed(7),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	crumbleDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}
}

func TestCrumbleEmptyText(t *testing.T) {
	fx := effects.Crumble()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestCrumbleDeterminism(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Crumble(effects.WithCrumbleDuration(900*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 8 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		crumbleDrive(t, p)
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit",
		effects.Crumble(effects.WithCrumbleDuration(900*time.Millisecond)),
		tarang.WithSeed(42),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	p.Advance(150 * time.Millisecond)
	want := p.View()
	p.Reset()
	p.Advance(150 * time.Millisecond)
	if got := p.View(); got != want {
		t.Fatalf("view after Reset = %q, want %q", got, want)
	}
}

func TestCrumbleWideGlyphs(t *testing.T) {
	text := "你a👨‍👩‍👧‍👦b"
	p := tarang.New(text,
		effects.Crumble(effects.WithCrumbleDuration(500*time.Millisecond)),
		tarang.WithSize(20, 4),
		tarang.WithSeed(3),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for range 25 {
		if p.Done() {
			break
		}
		p.Advance(20 * time.Millisecond)
		checkParticleWide(t, p.Frame())
	}
	crumbleDrive(t, p)
	checkParticleWide(t, p.Frame())
	want := tarang.New(text, nil, tarang.WithSize(20, 4)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestCrumbleOptions(t *testing.T) {
	t.Run("starts with the full text", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Crumble(effects.WithCrumbleDuration(900*time.Millisecond)),
			tarang.WithSeed(5),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "amit" {
			t.Fatalf("initial view = %q, want %q", got, "amit")
		}
	})

	t.Run("dust phase renders dust", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Crumble(effects.WithCrumbleDuration(1000*time.Millisecond)),
			tarang.WithSeed(5),
			tarang.WithMaxStep(2*time.Second),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(500 * time.Millisecond)
		if !strings.ContainsAny(p.View(), "·.˙") {
			t.Fatalf("mid view = %q, want dust glyphs", p.View())
		}
	})

	t.Run("duration", func(t *testing.T) {
		p := tarang.New("a",
			effects.Crumble(effects.WithCrumbleDuration(100*time.Millisecond)),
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
			effects.Crumble(
				effects.WithCrumbleDuration(400*time.Millisecond),
				effects.WithCrumbleGradient(tarang.Gradient{}),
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

func BenchmarkCrumble80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Crumble(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
