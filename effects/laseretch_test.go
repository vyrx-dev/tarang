package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestLaserEtchCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.LaserEtch(effects.WithLaserEtchDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(200*time.Millisecond),
	)
	p.Advance(200 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the duration elapsed")
	}
	for !p.Done() {
		p.Advance(100 * time.Millisecond)
	}
	batchACheckFinal(t, p, "amit")

	buf := make([]byte, 0, 1<<10)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("LaserEtch allocs = %v, want 0", allocs)
	}
}

func TestLaserEtchEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.LaserEtch())
}

func TestLaserEtchDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.LaserEtch(effects.WithLaserEtchDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestLaserEtchWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.LaserEtch(effects.WithLaserEtchDuration(400 * time.Millisecond))
	})
}

func TestLaserEtchTinyBounds(t *testing.T) {
	for _, tc := range []struct {
		w, h int
		text string
		want string
	}{
		{1, 1, "a", "a"},
		{2, 1, "ab", "ab"},
		{1, 2, "a\nb", "a\nb"},
	} {
		fx := effects.LaserEtch()
		target := tarang.ParseTarget(tc.text, tc.w, tc.h)
		f := tarang.NewFrame(tc.w, tc.h)
		fx.Init(target, 3)
		for range 1200 {
			_, done := fx.Step(25*time.Millisecond, f)
			checkWideCellInvariant(t, f)
			if done {
				break
			}
		}
		if got := f.PlainString(); got != tc.want {
			t.Fatalf("%dx%d final = %q, want %q", tc.w, tc.h, got, tc.want)
		}
	}
}

func TestLaserEtchNativeAndDuration(t *testing.T) {
	t.Run("zero duration matches default at 60 fps", func(t *testing.T) {
		target := tarang.ParseTarget("hello\nworld", 10, 5)
		def := effects.LaserEtch()
		zero := effects.LaserEtch(effects.WithLaserEtchDuration(0))
		def.Init(target, 11)
		zero.Init(target, 11)
		fd := tarang.NewFrame(10, 5)
		fz := tarang.NewFrame(10, 5)
		step := time.Second / 60
		for frame := range 4000 {
			cd, dd := def.Step(step, fd)
			cz, dz := zero.Step(step, fz)
			if cd != cz || dd != dz || fd.PlainString() != fz.PlainString() {
				t.Fatalf("frame %d diverged: default=(%v,%v) zero=(%v,%v)", frame, cd, dd, cz, dz)
			}
			if dd {
				if frame < 100 {
					t.Fatalf("default LaserEtch finished after only %d frames", frame)
				}
				return
			}
		}
		t.Fatal("default LaserEtch did not finish within 4000 frames")
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.LaserEtch(effects.WithLaserEtchDuration(2 * time.Second))
		target := tarang.ParseTarget("ab", 2, 1)
		f := tarang.NewFrame(2, 1)
		fx.Init(target, 1)
		if _, done := fx.Step(1999*time.Millisecond, f); done {
			t.Fatal("finished before the configured 2s duration")
		}
		if _, done := fx.Step(time.Millisecond, f); !done {
			t.Fatal("did not finish at the configured 2s duration")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("final plain = %q, want %q", got, "ab")
		}
	})
}

func TestLaserEtchOptions(t *testing.T) {
	t.Run("beam color is drawn", func(t *testing.T) {
		p := tarang.New("ab",
			effects.LaserEtch(
				effects.WithLaserEtchDuration(time.Second),
				effects.WithLaserEtchBeamColor(tarang.RGB(1, 2, 3)),
			),
			tarang.WithMaxStep(2*time.Second),
		)
		if !strings.Contains(p.View(), "38;2;1;2;3") {
			t.Fatalf("initial view = %q, want the custom beam color", p.View())
		}
	})

	t.Run("spawn mark follows the beam", func(t *testing.T) {
		fx := effects.LaserEtch(effects.WithLaserEtchDuration(time.Second))
		target := tarang.ParseTarget("ab", 2, 1)
		f := tarang.NewFrame(2, 1)
		fx.Init(target, 1)
		mark := false
		for range 20 {
			fx.Step(time.Second/60, f)
			for y := range f.Height() {
				for x := range f.Width() {
					if f.At(x, y).Rune == '^' {
						mark = true
					}
				}
			}
			if mark {
				return
			}
		}
		t.Fatal("etched glyphs never showed the spawn mark")
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.LaserEtch(
				effects.WithLaserEtchDuration(100*time.Millisecond),
				effects.WithLaserEtchGradient(g),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.LaserEtch(
				effects.WithLaserEtchDuration(100*time.Millisecond),
				effects.WithLaserEtchGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("empty gradient final view = %q, want %q", got, "ab")
		}
	})
}

func BenchmarkLaserEtch80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.LaserEtch(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
