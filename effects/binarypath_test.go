package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestBinaryPathCompletionAndReset(t *testing.T) {
	t.Run("final text", func(t *testing.T) {
		batchFCheckFinal(t, effects.BinaryPath())
	})
	t.Run("determinism", func(t *testing.T) {
		batchFCheckDeterminism(t, func() tarang.Effect { return effects.BinaryPath() })
	})
	t.Run("reset", func(t *testing.T) {
		batchFCheckReset(t, func() tarang.Effect { return effects.BinaryPath() })
	})
	t.Run("zero alloc", func(t *testing.T) {
		batchFCheckZeroAlloc(t, effects.BinaryPath())
	})
}

func TestBinaryPathEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchFCheckEmpty(t, effects.BinaryPath())
	})
	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.BinaryPath())
	})
	t.Run("tiny bounds", func(t *testing.T) {
		for _, tc := range []struct {
			w, h int
			text string
			want string
		}{
			{1, 1, "a", "a"},
			{2, 1, "ab", "ab"},
			{1, 2, "a\nb", "a\nb"},
		} {
			fx := effects.BinaryPath()
			target := tarang.ParseTarget(tc.text, tc.w, tc.h)
			f := tarang.NewFrame(tc.w, tc.h)
			fx.Init(target, 3)
			for range 600 {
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
	})
}

func TestBinaryPathNativeAndDuration(t *testing.T) {
	t.Run("zero duration matches default at 60 fps", func(t *testing.T) {
		target := tarang.ParseTarget("hello\nworld", 10, 5)
		def := effects.BinaryPath()
		zero := effects.BinaryPath(effects.WithBinaryPathDuration(0))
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
					t.Fatalf("default BinaryPath finished after only %d frames", frame)
				}
				return
			}
		}
		t.Fatal("default BinaryPath did not finish within 4000 frames")
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.BinaryPath(effects.WithBinaryPathDuration(2 * time.Second))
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

func TestBinaryPathOptions(t *testing.T) {
	t.Run("bit color is applied", func(t *testing.T) {
		bit := tarang.RGB(7, 8, 9)
		p := tarang.New(strings.Repeat("x", 20),
			effects.BinaryPath(
				effects.WithBinaryPathDuration(500*time.Millisecond),
				effects.WithBinaryPathBitColor(bit),
			),
			tarang.WithMaxStep(time.Second),
		)
		found := false
		for range 600 {
			if frameHasColor(p.Frame(), bit) {
				found = true
				break
			}
			if p.Done() {
				break
			}
			p.Advance(10 * time.Millisecond)
		}
		if !found {
			t.Fatal("traveling bits never used the configured bit color")
		}

		plain := strings.Repeat("x", 20)
		unset := tarang.New(plain,
			effects.BinaryPath(
				effects.WithBinaryPathDuration(100*time.Millisecond),
				effects.WithBinaryPathBitColor(tarang.Color{}),
			),
			tarang.WithMaxStep(time.Second),
		)
		for {
			for y := range unset.Frame().Height() {
				for x := range unset.Frame().Width() {
					c := unset.Frame().At(x, y)
					if (c.Rune == '0' || c.Rune == '1') && c.Style.FG.Set {
						t.Fatalf("bit cell (%d,%d) painted despite an unset bit color", x, y)
					}
				}
			}
			if unset.Done() {
				break
			}
			unset.Advance(10 * time.Millisecond)
		}
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.BinaryPath(
				effects.WithBinaryPathDuration(500*time.Millisecond),
				effects.WithBinaryPathGradient(g),
			),
			tarang.WithSeed(1),
			tarang.WithMaxStep(time.Second),
		)
		p.Advance(500 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the configured duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.BinaryPath(
				effects.WithBinaryPathDuration(500*time.Millisecond),
				effects.WithBinaryPathGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithMaxStep(time.Second),
		)
		p.Advance(500 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the configured duration")
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("empty gradient final view = %q, want unstyled %q", got, "ab")
		}
	})
}

func BenchmarkBinaryPath80x24(b *testing.B) {
	benchmarkBatchF(b, effects.BinaryPath())
}
