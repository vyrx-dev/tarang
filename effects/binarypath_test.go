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
}

func TestBinaryPathOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.BinaryPath(effects.WithBinaryPathDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1599*time.Millisecond, f); dn {
			t.Fatal("finished before the 1600ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1600ms default duration")
		}
	})
	t.Run("bit color is applied", func(t *testing.T) {
		bit := tarang.RGB(7, 8, 9)
		fx := effects.BinaryPath(effects.WithBinaryPathBitColor(bit))
		f := tarang.NewFrame(20, 1)
		fx.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 1), 1)
		fx.Step(400*time.Millisecond, f)
		if !frameHasAnyColor(f) {
			t.Fatal("traveling bits were not painted")
		}

		plain := effects.BinaryPath(effects.WithBinaryPathBitColor(tarang.Color{}))
		plain.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 1), 1)
		plain.Step(400*time.Millisecond, f)
		if frameHasAnyColor(f) {
			t.Fatal("bits were painted despite an unset bit color")
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab", effects.BinaryPath(effects.WithBinaryPathGradient(g)), tarang.WithSeed(1), tarang.WithMaxStep(3*time.Second))
		p.Advance(1600 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the default duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func BenchmarkBinaryPath80x24(b *testing.B) {
	benchmarkBatchF(b, effects.BinaryPath())
}
