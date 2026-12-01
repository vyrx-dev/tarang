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
	for _, prof := range []struct {
		name    string
		profile tarang.ColorProfile
	}{
		{"none", tarang.ProfileNone},
		{"truecolor", tarang.ProfileTrueColor},
	} {
		t.Run(prof.name, func(t *testing.T) {
			p := tarang.New("amit",
				effects.BouncyBalls(effects.WithBouncyBallsDuration(300*time.Millisecond)),
				tarang.WithSeed(7),
				tarang.WithColorProfile(prof.profile),
			)
			bouncyBallsDrive(t, p)
			if got := p.Frame().PlainString(); got != "amit" {
				t.Fatalf("final plain = %q, want %q", got, "amit")
			}
			if prof.profile == tarang.ProfileTrueColor && !strings.Contains(p.View(), "\x1b[38;2;") {
				t.Fatal("default gradient produced no truecolor foreground")
			}
		})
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

// bouncyBallsFrames collects the first n frames after Player start.
func bouncyBallsFrames(t *testing.T, p *tarang.Player, n int) []string {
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

func TestBouncyBallsNativeTiming(t *testing.T) {
	// An unset duration and an explicit non-positive duration both run at
	// terminaltexteffects' native 60 FPS tick speed.
	mk := func(opts ...effects.BouncyBallsOption) *tarang.Player {
		return tarang.New("abcdef",
			effects.BouncyBalls(opts...),
			tarang.WithSeed(11),
			tarang.WithSize(20, 6),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(time.Second/60),
		)
	}
	base := bouncyBallsFrames(t, mk(), 90)
	zero := bouncyBallsFrames(t, mk(effects.WithBouncyBallsDuration(0)), 90)
	neg := bouncyBallsFrames(t, mk(effects.WithBouncyBallsDuration(-time.Second)), 90)
	if len(base) != len(zero) || len(base) != len(neg) {
		t.Fatalf("frame counts = %d/%d/%d, want equal", len(base), len(zero), len(neg))
	}
	for i := range base {
		if base[i] != zero[i] || base[i] != neg[i] {
			t.Fatalf("frame %d differs between default and non-positive duration", i)
		}
	}
}

func TestBouncyBallsDurationScaling(t *testing.T) {
	const d = 700 * time.Millisecond
	p := tarang.New("bouncy",
		effects.BouncyBalls(effects.WithBouncyBallsDuration(d)),
		tarang.WithSeed(3),
		tarang.WithSize(20, 6),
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
	want := tarang.New("bouncy", nil, tarang.WithSize(20, 6)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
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
	if mid1 != mid2 || end1 != end2 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
	if got := tarang.New("amit", nil).Frame().PlainString(); end1 != got {
		t.Fatalf("final = %q, want %q", end1, got)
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

func TestBouncyBallsTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := tarang.New("你a",
				effects.BouncyBalls(effects.WithBouncyBallsDuration(200*time.Millisecond)),
				tarang.WithSize(b.w, b.h),
				tarang.WithSeed(2),
				tarang.WithColorProfile(tarang.ProfileNone),
			)
			bouncyBallsDrive(t, p)
			checkParticleWide(t, p.Frame())
			want := tarang.New("你a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
		})
	}
}

func TestBouncyBallsOptions(t *testing.T) {
	t.Run("custom symbol renders in flight", func(t *testing.T) {
		p := tarang.New("a",
			effects.BouncyBalls(
				effects.WithBouncyBallsDuration(500*time.Millisecond),
				effects.WithBouncyBallsSymbol('@'),
				effects.WithBouncyBallsGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithSize(10, 4),
		)
		found := false
		for range 120 {
			if p.Done() {
				break
			}
			p.Advance(10 * time.Millisecond)
			if strings.Contains(p.View(), "@") {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("custom ball symbol never rendered")
		}
	})

	t.Run("custom gradient settles styled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.BouncyBalls(
				effects.WithBouncyBallsDuration(200*time.Millisecond),
				effects.WithBouncyBallsGradient(tarang.NewGradient(
					tarang.MustHex("#ff0000"),
					tarang.MustHex("#0000ff"),
				)),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithSize(10, 4),
		)
		bouncyBallsDrive(t, p)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatal("custom gradient produced no truecolor foreground")
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.BouncyBalls(
				effects.WithBouncyBallsDuration(200*time.Millisecond),
				effects.WithBouncyBallsGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithSize(10, 4),
		)
		bouncyBallsDrive(t, p)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func TestBouncyBallsZeroAlloc(t *testing.T) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.BouncyBalls(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("BouncyBalls allocs/op = %v, want 0", allocs)
	}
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
