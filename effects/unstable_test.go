package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// unstableNativeFrames is the frame count terminaltexteffects produces for
// "amit" on its natural 4x1 grid with seed 1.
const unstableNativeFrames = 220

func unstableDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 2000 {
		if p.Done() {
			return
		}
		p.Advance(time.Second / 60)
	}
	t.Fatal("Unstable did not finish")
}

// unstableDriveToDone drives at truecolor so final-frame colors can be read.
func unstableDriveToDone(t *testing.T, fx tarang.Effect) *tarang.Player {
	t.Helper()
	p := tarang.New("amit", fx, tarang.WithSeed(1), tarang.WithMaxStep(time.Second))
	unstableDrive(t, p)
	return p
}

func TestUnstableCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Unstable(),
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	unstableDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}

	buf := make([]byte, 0, 1<<10)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Unstable allocs = %v, want 0", allocs)
	}
}

func TestUnstableNativeFrameCount(t *testing.T) {
	views := driveFrames(t, effects.Unstable(), 4, 1)
	if len(views) != unstableNativeFrames {
		t.Fatalf("native frames = %d, want %d terminaltexteffects frames", len(views), unstableNativeFrames)
	}
	if got := views[len(views)-1]; got != "amit" {
		t.Fatalf("final frame = %q, want %q", got, "amit")
	}
}

func TestUnstableRumbleBlastAndReassembly(t *testing.T) {
	p := tarang.New("amit",
		effects.Unstable(),
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	// The rumble phase permutes the glyphs across the four input cells.
	first := p.Frame().PlainString()
	if len(first) != 4 {
		t.Fatalf("first frame = %q, want four glyph cells", first)
	}
	counts := map[rune]int{}
	for _, r := range first {
		counts[r]++
	}
	for _, r := range "amit" {
		if counts[r] != 1 {
			t.Fatalf("first frame = %q, want a permutation of %q", first, "amit")
		}
	}
	// One second in, the glyphs have exploded away from the input cells.
	p.Advance(time.Second)
	if p.Done() {
		t.Fatal("finished inside the rumble phase")
	}
	if got := p.Frame().PlainString(); got == "amit" {
		t.Fatalf("mid frame = %q, want the glyphs scattered", got)
	}
	unstableDrive(t, p)
	if p.Frame().PlainString() != "amit" {
		t.Fatalf("final frame = %q, want %q", p.Frame().PlainString(), "amit")
	}
}

func TestUnstableNativeTimingMatchesZeroDuration(t *testing.T) {
	def := driveFrames(t, effects.Unstable(), 4, 1)
	zero := driveFrames(t, effects.Unstable(effects.WithUnstableDuration(0)), 4, 1)
	if len(def) != len(zero) {
		t.Fatalf("default frames = %d, WithUnstableDuration(0) frames = %d; want equal", len(def), len(zero))
	}
	for i := range def {
		if def[i] != zero[i] {
			t.Fatalf("frame %d differs between default and zero duration", i)
		}
	}
}

func TestUnstableDurationScaling(t *testing.T) {
	fx := effects.Unstable(effects.WithUnstableDuration(500 * time.Millisecond))
	f := tarang.NewFrame(4, 1)
	fx.Init(tarang.ParseTarget("amit", 4, 1), 1)
	if ch, dn := fx.Step(0, f); !ch || dn {
		t.Fatalf("first step = (%v,%v), want (true,false)", ch, dn)
	}
	if _, dn := fx.Step(499*time.Millisecond, f); dn {
		t.Fatal("finished before the configured duration")
	}
	if _, dn := fx.Step(time.Millisecond, f); !dn {
		t.Fatal("did not finish at the configured duration")
	}
	if got := f.PlainString(); got != "amit" {
		t.Fatalf("final frame = %q, want %q", got, "amit")
	}

	p := tarang.New("amit",
		effects.Unstable(effects.WithUnstableDuration(time.Second)),
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	advances := 0
	for !p.Done() {
		p.Advance(20 * time.Millisecond)
		advances++
		if advances > 2000 {
			t.Fatal("scaled Unstable did not finish")
		}
	}
	if advances != 50 {
		t.Fatalf("1s of 20ms advances = %d, want 50", advances)
	}
}

func TestUnstableDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Unstable(effects.WithUnstableDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)

	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Unstable(effects.WithUnstableDuration(800*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(30*time.Millisecond),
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
}

func TestUnstableEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchACheckEmpty(t, effects.Unstable())
	})

	t.Run("single glyph", func(t *testing.T) {
		p := batchADriveToDone(t, "x", effects.Unstable())
		batchACheckFinal(t, p, "x")
	})

	t.Run("wide and combining glyphs", func(t *testing.T) {
		batchACheckWide(t, func() tarang.Effect { return effects.Unstable() })
	})

	t.Run("wide glyphs stay whole while moving", func(t *testing.T) {
		text := "你a👨‍👩‍👧‍👦b"
		p := tarang.New(text,
			effects.Unstable(),
			tarang.WithSize(20, 4),
			tarang.WithSeed(3),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(time.Second),
		)
		for range 40 {
			if p.Done() {
				break
			}
			p.Advance(time.Second / 60)
			checkParticleWide(t, p.Frame())
		}
		unstableDrive(t, p)
		checkParticleWide(t, p.Frame())
		want := tarang.New(text, nil, tarang.WithSize(20, 4)).Frame().PlainString()
		if got := p.Frame().PlainString(); got != want {
			t.Fatalf("final plain = %q, want %q", got, want)
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			w, h int
		}{
			{"1x1", 1, 1},
			{"2x1", 2, 1},
			{"1x2", 1, 2},
		} {
			p := tarang.New("你好a",
				effects.Unstable(),
				tarang.WithSize(tc.w, tc.h),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second),
			)
			checkWideCellInvariant(t, p.Frame())
			for range 1000 {
				if p.Done() {
					break
				}
				p.Advance(time.Second / 60)
				checkWideCellInvariant(t, p.Frame())
			}
			if !p.Done() {
				t.Fatalf("%s: effect did not finish", tc.name)
			}
			want := tarang.New("你好a", nil, tarang.WithSize(tc.w, tc.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("%s: final plain = %q, want %q", tc.name, got, want)
			}
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		p := batchADriveToDone(t, "amit", effects.Unstable())
		before := p.View()
		for _, dt := range []time.Duration{time.Second, 0, -time.Second, time.Hour} {
			if p.Advance(dt) {
				t.Fatalf("Advance(%v) after Done reported a change", dt)
			}
		}
		if got := p.View(); got != before {
			t.Fatalf("post-done view = %q, want %q", got, before)
		}
	})
}

func TestUnstableOptions(t *testing.T) {
	t.Run("hot color changes the heating phase", func(t *testing.T) {
		newPlayer := func(opts ...effects.UnstableOption) *tarang.Player {
			return tarang.New("amit", effects.Unstable(opts...),
				tarang.WithSeed(3),
				tarang.WithMaxStep(time.Second),
			)
		}
		defaultColor := newPlayer()
		customColor := newPlayer(effects.WithUnstableColor(tarang.RGB(1, 2, 3)))
		defaultColor.Advance(1500 * time.Millisecond)
		customColor.Advance(1500 * time.Millisecond)
		if defaultColor.View() == customColor.View() {
			t.Fatal("custom hot color rendered the default color")
		}
		grey := newPlayer(effects.WithUnstableColor(tarang.Color{}))
		for range 1400 {
			if grey.Done() {
				break
			}
			grey.Advance(time.Second / 60)
		}
		if !strings.Contains(grey.View(), "38;2;") {
			t.Fatalf("unset hot color dropped the final gradient: %q", grey.View())
		}
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := unstableDriveToDone(t, effects.Unstable(effects.WithUnstableGradient(g)))
		if got := p.View(); !strings.Contains(got, "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", got)
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Unstable(effects.WithUnstableGradient(tarang.Gradient{})),
			tarang.WithSeed(1),
			tarang.WithMaxStep(time.Second),
		)
		unstableDrive(t, p)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("settled plain = %q, want %q", got, "amit")
		}
	})
}

func BenchmarkUnstable80x24(b *testing.B) {
	p := tarang.New(benchGrid(80, 24), effects.Unstable(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
