package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSynthGridCompletionAndReset(t *testing.T) {
	t.Run("final text", func(t *testing.T) {
		batchFCheckFinal(t, effects.SynthGrid())
	})
	t.Run("determinism", func(t *testing.T) {
		batchFCheckDeterminism(t, func() tarang.Effect { return effects.SynthGrid() })
	})
	t.Run("reset", func(t *testing.T) {
		batchFCheckReset(t, func() tarang.Effect { return effects.SynthGrid() })
	})
	t.Run("zero alloc", func(t *testing.T) {
		batchFCheckZeroAlloc(t, effects.SynthGrid())
	})
}

func TestSynthGridEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchFCheckEmpty(t, effects.SynthGrid())
	})
	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.SynthGrid())
	})
	t.Run("single glyph", func(t *testing.T) {
		fx := effects.SynthGrid()
		f := tarang.NewFrame(1, 1)
		fx.Init(tarang.ParseTarget("x", 1, 1), 1)
		if _, dn := fx.Step(0, f); dn {
			t.Fatal("finished on the first frame")
		}
		for range 500 {
			if _, dn := fx.Step(time.Second/60, f); dn {
				if got := f.PlainString(); got != "x" {
					t.Fatalf("final frame = %q, want %q", got, "x")
				}
				return
			}
		}
		t.Fatal("effect did not finish")
	})
	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.SynthGrid(),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "a" {
			t.Fatalf("final view = %q, want %q", got, "a")
		}
	})
	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.SynthGrid()
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		for range 600 {
			if _, dn := fx.Step(time.Second/60, f); dn {
				break
			}
		}
		if _, dn := fx.Step(time.Second, f); !dn {
			t.Fatal("post-done step must stay done")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("post-done frame = %q, want %q", got, "ab")
		}
	})
}

func TestSynthGridOptions(t *testing.T) {
	t.Run("non-positive duration keeps native timing", func(t *testing.T) {
		def := driveFrames(t, effects.SynthGrid(), 20, 5)
		zero := driveFrames(t, effects.SynthGrid(effects.WithSynthGridDuration(0)), 20, 5)
		if len(def) != len(zero) {
			t.Fatalf("default frames = %d, zero duration frames = %d; want equal", len(def), len(zero))
		}
		for i := range def {
			if def[i] != zero[i] {
				t.Fatalf("frame %d differs between default and zero duration", i)
			}
		}
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.SynthGrid(effects.WithSynthGridDuration(500 * time.Millisecond))
		f := tarang.NewFrame(8, 1)
		fx.Init(tarang.ParseTarget("abcdefgh", 8, 1), 1)
		if ch, dn := fx.Step(0, f); !ch || dn {
			t.Fatalf("first step = (%v,%v), want (true,false)", ch, dn)
		}
		if _, dn := fx.Step(499*time.Millisecond, f); dn {
			t.Fatal("finished before the configured duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
		if got := f.PlainString(); got != "abcdefgh" {
			t.Fatalf("final frame = %q, want %q", got, "abcdefgh")
		}
	})

	t.Run("grid color is applied", func(t *testing.T) {
		fx := effects.SynthGrid(effects.WithSynthGridGridColor(tarang.RGB(3, 4, 5)))
		f := tarang.NewFrame(20, 10)
		fx.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		fx.Step(340*time.Millisecond, f)
		if !frameHasColor(f, tarang.RGB(3, 4, 5)) {
			t.Fatal("wireframe was not painted in the custom grid color")
		}

		plain := effects.SynthGrid(effects.WithSynthGridGridColor(tarang.Color{}))
		plain.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		plain.Step(340*time.Millisecond, f)
		if frameHasAnyColor(f) {
			t.Fatal("wireframe was painted despite an unset grid color")
		}
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.SynthGrid(effects.WithSynthGridGradient(g)),
			tarang.WithSeed(1),
			tarang.WithMaxStep(5*time.Second),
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
			effects.SynthGrid(effects.WithSynthGridGradient(tarang.Gradient{})),
			tarang.WithMaxStep(5*time.Second),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("empty gradient final view = %q, want %q", got, "ab")
		}
	})
}

func BenchmarkSynthGrid80x24(b *testing.B) {
	benchmarkBatchF(b, effects.SynthGrid())
}
