package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// vhsNativeFrames is the frame count terminaltexteffects produces for "amit"
// on its natural 4x1 grid with seed 1.
const vhsNativeFrames = 667

// vhsTotalGlitchFrames is terminaltexteffects' default total_glitch_time.
const vhsTotalGlitchFrames = 600

// vhsSnowGlyphs lists the tracking-noise symbols the tape draws.
const vhsSnowGlyphs = "#*.:"

func vhsDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 4000 {
		if p.Done() {
			return
		}
		p.Advance(time.Second / 60)
	}
	t.Fatal("VHSTape did not finish")
}

// vhsDriveToDone advances at a coarse step until the tape finishes. VHSTape's
// native timeline is long, so the shared short drive helpers are too short.
func vhsDriveToDone(t *testing.T, text string, fx tarang.Effect) *tarang.Player {
	t.Helper()
	p := tarang.New(text, fx, tarang.WithSeed(1), tarang.WithMaxStep(100*time.Millisecond))
	for range 4000 {
		if p.Done() {
			return p
		}
		p.Advance(100 * time.Millisecond)
	}
	t.Fatalf("VHSTape did not finish: view=%q", p.View())
	return nil
}

func TestVHSTapeCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.VHSTape(),
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	vhsDrive(t, p)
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
		t.Fatalf("VHSTape allocs = %v, want 0", allocs)
	}
}

func TestVHSTapeNativeFrameCount(t *testing.T) {
	views := driveFrames(t, effects.VHSTape(), 4, 1)
	if len(views) != vhsNativeFrames {
		t.Fatalf("native frames = %d, want %d terminaltexteffects frames", len(views), vhsNativeFrames)
	}
	if got := views[len(views)-1]; got != "amit" {
		t.Fatalf("final frame = %q, want %q", got, "amit")
	}
}

func TestVHSTapeNativeTimingMatchesZeroDuration(t *testing.T) {
	def := driveFrames(t, effects.VHSTape(), 4, 1)
	zero := driveFrames(t, effects.VHSTape(effects.WithVHSTapeDuration(0)), 4, 1)
	if len(def) != len(zero) {
		t.Fatalf("default frames = %d, WithVHSTapeDuration(0) frames = %d; want equal", len(def), len(zero))
	}
	for i := range def {
		if def[i] != zero[i] {
			t.Fatalf("frame %d differs between default and zero duration", i)
		}
	}
}

func TestVHSTapePhases(t *testing.T) {
	views := driveFrames(t, effects.VHSTape(), 4, 1)
	// terminaltexteffects glitches for 600 frames before the noise and redraw
	// phases, so the native timeline can never be shorter.
	if len(views) < vhsTotalGlitchFrames {
		t.Fatalf("native frames = %d, want at least the %d-frame glitch phase", len(views), vhsTotalGlitchFrames)
	}
	snow := 0
	for _, view := range views {
		if strings.ContainsAny(view, vhsSnowGlyphs) {
			snow++
		}
	}
	if snow == 0 {
		t.Fatal("expected tracking noise glyphs before the redraw")
	}
	if got := views[len(views)-1]; got != "amit" {
		t.Fatalf("final frame = %q, want %q", got, "amit")
	}
}

func TestVHSTapeDurationScaling(t *testing.T) {
	fx := effects.VHSTape(effects.WithVHSTapeDuration(500 * time.Millisecond))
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
		effects.VHSTape(effects.WithVHSTapeDuration(time.Second)),
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	advances := 0
	for !p.Done() {
		p.Advance(20 * time.Millisecond)
		advances++
		if advances > 4000 {
			t.Fatal("scaled VHSTape did not finish")
		}
	}
	if advances != 50 {
		t.Fatalf("1s of 20ms advances = %d, want 50", advances)
	}
}

func TestVHSTapeDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.VHSTape(effects.WithVHSTapeDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)

	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit\ntarang",
			effects.VHSTape(),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(200 * time.Millisecond)
		mid = p.View()
		vhsDrive(t, p)
		return mid, p.Frame().PlainString()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	want := tarang.New("amit\ntarang", nil).Frame().PlainString()
	if mid1 != mid2 || end1 != want || end2 != end1 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
}

func TestVHSTapeEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchACheckEmpty(t, effects.VHSTape())
	})

	t.Run("single glyph", func(t *testing.T) {
		p := vhsDriveToDone(t, "x", effects.VHSTape())
		if got, want := p.Frame().PlainString(), "x"; got != want {
			t.Fatalf("final plain = %q, want %q", got, want)
		}
	})

	t.Run("wide and combining glyphs", func(t *testing.T) {
		for _, text := range []string{"你好", "e\u0301", "👨‍👩‍👧‍👦"} {
			p := vhsDriveToDone(t, text, effects.VHSTape())
			want := tarang.New(text, nil).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
			checkWideCellInvariant(t, p.Frame())
		}
	})

	t.Run("wide glyphs stay whole while glitching", func(t *testing.T) {
		text := "你好👨‍👩‍👧‍👦a"
		p := tarang.New(text,
			effects.VHSTape(),
			tarang.WithSize(20, 4),
			tarang.WithSeed(7),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(time.Second),
		)
		for range 200 {
			if p.Done() {
				break
			}
			p.Advance(time.Second / 60)
			checkParticleWide(t, p.Frame())
		}
		vhsDrive(t, p)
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
				effects.VHSTape(),
				tarang.WithSize(tc.w, tc.h),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second),
			)
			checkWideCellInvariant(t, p.Frame())
			for range 2000 {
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
		p := vhsDriveToDone(t, "amit", effects.VHSTape())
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

func TestVHSTapeOptions(t *testing.T) {
	t.Run("custom glitch color replaces the ramp", func(t *testing.T) {
		glitch := tarang.RGB(1, 2, 3)
		p := tarang.New("amit",
			effects.VHSTape(effects.WithVHSTapeGlitchColor(glitch)),
			tarang.WithSeed(1),
			tarang.WithMaxStep(time.Second),
		)
		sawGlitch := false
		for range 600 {
			if p.Done() {
				break
			}
			p.Advance(time.Second / 60)
			view := p.View()
			if strings.Contains(view, "38;2;0;255;0") {
				t.Fatal("default green glitch color survived the custom ramp")
			}
			if strings.Contains(view, "38;2;1;2;3") {
				sawGlitch = true
			}
		}
		if !sawGlitch {
			t.Fatal("custom glitch color never appeared")
		}
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := vhsDriveToDone(t, "amit", effects.VHSTape(effects.WithVHSTapeGradient(g)))
		if got := p.View(); !strings.Contains(got, "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", got)
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := vhsDriveToDone(t, "amit", effects.VHSTape(effects.WithVHSTapeGradient(tarang.Gradient{})))
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("settled plain = %q, want %q", got, "amit")
		}
	})
}

func BenchmarkVHSTape80x24(b *testing.B) {
	p := tarang.New(benchGrid(80, 24), effects.VHSTape(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
