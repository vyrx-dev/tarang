package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestRingsCompletionAndReset(t *testing.T) {
	t.Run("final text", func(t *testing.T) {
		batchFCheckFinal(t, effects.Rings())
	})
	t.Run("determinism", func(t *testing.T) {
		batchFCheckDeterminism(t, func() tarang.Effect { return effects.Rings() })
	})
	t.Run("reset", func(t *testing.T) {
		batchFCheckReset(t, func() tarang.Effect { return effects.Rings() })
	})
	t.Run("zero alloc", func(t *testing.T) {
		batchFCheckZeroAlloc(t, effects.Rings())
	})
}

func TestRingsEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchFCheckEmpty(t, effects.Rings())
	})
	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.Rings())
	})
}

func TestRingsOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Rings(effects.WithRingsDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1799*time.Millisecond, f); dn {
			t.Fatal("finished before the 1800ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1800ms default duration")
		}
	})
	t.Run("count clamps to at least one", func(t *testing.T) {
		for _, count := range []int{0, -3, 1, 5} {
			p := tarang.New("amit", effects.Rings(effects.WithRingsCount(count)), tarang.WithSeed(1), tarang.WithMaxStep(time.Second), tarang.WithColorProfile(tarang.ProfileNone))
			batchFDrive(t, p)
			if got := p.Frame().PlainString(); got != "amit" {
				t.Fatalf("count=%d: final text = %q, want %q", count, got, "amit")
			}
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab", effects.Rings(effects.WithRingsGradient(g)), tarang.WithSeed(1), tarang.WithMaxStep(3*time.Second))
		p.Advance(1800 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the default duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func BenchmarkRings80x24(b *testing.B) {
	benchmarkBatchF(b, effects.Rings())
}
