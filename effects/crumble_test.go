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
	for range 800 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("Crumble did not finish")
}

func TestCrumbleFinalFrame(t *testing.T) {
	for _, prof := range []struct {
		name    string
		profile tarang.ColorProfile
	}{
		{"none", tarang.ProfileNone},
		{"truecolor", tarang.ProfileTrueColor},
	} {
		t.Run(prof.name, func(t *testing.T) {
			p := tarang.New("amit",
				effects.Crumble(effects.WithCrumbleDuration(400*time.Millisecond)),
				tarang.WithSeed(7),
				tarang.WithColorProfile(prof.profile),
			)
			crumbleDrive(t, p)
			if got := p.Frame().PlainString(); got != "amit" {
				t.Fatalf("final plain = %q, want %q", got, "amit")
			}
			if prof.profile == tarang.ProfileTrueColor && !strings.Contains(p.View(), "\x1b[38;2;") {
				t.Fatal("default gradient produced no truecolor foreground")
			}
		})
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

// crumbleFrames collects the first n frames after Player start.
func crumbleFrames(t *testing.T, p *tarang.Player, n int) []string {
	t.Helper()
	frames := []string{p.View()}
	for range n {
		if p.Done() {
			break
		}
		p.Advance(time.Second / 60)
		frames = append(frames, p.View())
	}
	return frames
}

func TestCrumbleNativeTiming(t *testing.T) {
	mk := func(opts ...effects.CrumbleOption) *tarang.Player {
		return tarang.New("abcdef",
			effects.Crumble(opts...),
			tarang.WithSeed(11),
			tarang.WithSize(20, 6),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(time.Second/60),
		)
	}
	base := crumbleFrames(t, mk(), 150)
	zero := crumbleFrames(t, mk(effects.WithCrumbleDuration(0)), 150)
	neg := crumbleFrames(t, mk(effects.WithCrumbleDuration(-time.Second)), 150)
	if len(base) != len(zero) || len(base) != len(neg) {
		t.Fatalf("frame counts = %d/%d/%d, want equal", len(base), len(zero), len(neg))
	}
	for i := range base {
		if base[i] != zero[i] || base[i] != neg[i] {
			t.Fatalf("frame %d differs between default and non-positive duration", i)
		}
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
	if mid1 != mid2 || end1 != end2 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
	if got := tarang.New("amit", nil).Frame().PlainString(); end1 != got {
		t.Fatalf("final = %q, want %q", end1, got)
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

func TestCrumbleTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := tarang.New("你a",
				effects.Crumble(effects.WithCrumbleDuration(300*time.Millisecond)),
				tarang.WithSize(b.w, b.h),
				tarang.WithSeed(2),
				tarang.WithColorProfile(tarang.ProfileNone),
			)
			crumbleDrive(t, p)
			checkParticleWide(t, p.Frame())
			want := tarang.New("你a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
		})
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
			tarang.WithMaxStep(20*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		found := false
		for range 300 {
			if p.Done() {
				break
			}
			p.Advance(20 * time.Millisecond)
			if strings.ContainsAny(p.Frame().PlainString(), "*.,") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("never saw dust glyphs, frame = %q", p.Frame().PlainString())
		}
		crumbleDrive(t, p)
	})

	t.Run("duration", func(t *testing.T) {
		const d = 600 * time.Millisecond
		p := tarang.New("a",
			effects.Crumble(effects.WithCrumbleDuration(d)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(time.Second),
		)
		p.Advance(d - time.Millisecond)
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
		crumbleDrive(t, p)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})

	t.Run("custom gradient settles styled", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Crumble(
				effects.WithCrumbleDuration(400*time.Millisecond),
				effects.WithCrumbleGradient(tarang.NewGradient(
					tarang.MustHex("#ff0000"),
					tarang.MustHex("#0000ff"),
				)),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
		)
		crumbleDrive(t, p)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatal("custom gradient produced no truecolor foreground")
		}
	})
}

func TestCrumbleZeroAlloc(t *testing.T) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Crumble(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Crumble allocs/op = %v, want 0", allocs)
	}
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
