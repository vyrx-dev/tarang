package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func sprayDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 400 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("Spray did not finish")
}

func TestSprayFinalFrame(t *testing.T) {
	p := tarang.New("amit",
		effects.Spray(effects.WithSprayDuration(300*time.Millisecond)),
		tarang.WithSeed(7),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	sprayDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}
}

func TestSprayEmptyText(t *testing.T) {
	fx := effects.Spray()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestSprayDeterminism(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Spray(effects.WithSprayDuration(600*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 6 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		sprayDrive(t, p)
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit",
		effects.Spray(effects.WithSprayDuration(600*time.Millisecond)),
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

func TestSprayWideGlyphs(t *testing.T) {
	text := "你a👨‍👩‍👧‍👦b"
	p := tarang.New(text,
		effects.Spray(effects.WithSprayDuration(400*time.Millisecond)),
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
	sprayDrive(t, p)
	checkParticleWide(t, p.Frame())
	want := tarang.New(text, nil, tarang.WithSize(20, 4)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestSprayOptions(t *testing.T) {
	newPlayer := func(dir effects.Direction) *tarang.Player {
		return tarang.New("amit",
			effects.Spray(
				effects.WithSprayDuration(800*time.Millisecond),
				effects.WithSprayDirection(dir),
			),
			tarang.WithSeed(11),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
	}

	t.Run("direction moves the nozzle", func(t *testing.T) {
		left := newPlayer(effects.LeftToRight)
		top := newPlayer(effects.TopToBottom)
		left.Advance(250 * time.Millisecond)
		top.Advance(250 * time.Millisecond)
		if left.View() == top.View() {
			t.Fatal("left and top spray nozzles rendered identical frames")
		}
	})

	t.Run("nil ease keeps the default", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Spray(
				effects.WithSprayDuration(150*time.Millisecond),
				effects.WithSprayEase(nil),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		sprayDrive(t, p)
		if got := p.View(); got != "amit" {
			t.Fatalf("final view = %q, want %q", got, "amit")
		}
	})

	t.Run("duration", func(t *testing.T) {
		p := tarang.New("a",
			effects.Spray(effects.WithSprayDuration(100*time.Millisecond)),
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
			effects.Spray(
				effects.WithSprayDuration(400*time.Millisecond),
				effects.WithSprayGradient(tarang.Gradient{}),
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

func BenchmarkSpray80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Spray(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
