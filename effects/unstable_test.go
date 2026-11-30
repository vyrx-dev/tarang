package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func unstableDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 500 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("Unstable did not finish")
}

func TestUnstableFinalFrame(t *testing.T) {
	p := tarang.New("amit",
		effects.Unstable(effects.WithUnstableDuration(400*time.Millisecond)),
		tarang.WithSeed(7),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	unstableDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}
}

func TestUnstableEmptyText(t *testing.T) {
	fx := effects.Unstable()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestUnstableDeterminism(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Unstable(effects.WithUnstableDuration(800*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 8 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		unstableDrive(t, p)
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("amit",
		effects.Unstable(effects.WithUnstableDuration(800*time.Millisecond)),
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

func TestUnstableWideGlyphs(t *testing.T) {
	text := "你a👨‍👩‍👧‍👦b"
	p := tarang.New(text,
		effects.Unstable(effects.WithUnstableDuration(500*time.Millisecond)),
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
	unstableDrive(t, p)
	checkParticleWide(t, p.Frame())
	want := tarang.New(text, nil, tarang.WithSize(20, 4)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestUnstableOptions(t *testing.T) {
	t.Run("hot color changes the heating phase", func(t *testing.T) {
		newPlayer := func(opts ...effects.UnstableOption) *tarang.Player {
			opts = append([]effects.UnstableOption{effects.WithUnstableDuration(1000 * time.Millisecond)}, opts...)
			return tarang.New("amit", effects.Unstable(opts...),
				tarang.WithSeed(3),
				tarang.WithMaxStep(2*time.Second),
			)
		}
		defaultColor := newPlayer()
		customColor := newPlayer(effects.WithUnstableColor(tarang.RGB(1, 2, 3)))
		defaultColor.Advance(150 * time.Millisecond)
		customColor.Advance(150 * time.Millisecond)
		if defaultColor.View() == customColor.View() {
			t.Fatal("custom hot color rendered the default color")
		}
	})

	t.Run("duration", func(t *testing.T) {
		p := tarang.New("a",
			effects.Unstable(effects.WithUnstableDuration(100*time.Millisecond)),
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

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Unstable(
				effects.WithUnstableDuration(200*time.Millisecond),
				effects.WithUnstableGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		unstableDrive(t, p)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func BenchmarkUnstable80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Unstable(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
