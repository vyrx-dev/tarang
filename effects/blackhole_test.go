package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestBlackholeCompletionAndReset(t *testing.T) {
	t.Run("final text", func(t *testing.T) {
		batchFCheckFinal(t, effects.Blackhole())
	})
	t.Run("determinism", func(t *testing.T) {
		batchFCheckDeterminism(t, func() tarang.Effect { return effects.Blackhole() })
	})
	t.Run("reset", func(t *testing.T) {
		batchFCheckReset(t, func() tarang.Effect { return effects.Blackhole() })
	})
	t.Run("zero alloc", func(t *testing.T) {
		batchFCheckZeroAlloc(t, effects.Blackhole())
	})
}

func TestBlackholeEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchFCheckEmpty(t, effects.Blackhole())
	})
	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.Blackhole())
	})
}

func TestBlackholeOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Blackhole(effects.WithBlackholeDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1899*time.Millisecond, f); dn {
			t.Fatal("finished before the 1900ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1900ms default duration")
		}
	})
	t.Run("star color is applied", func(t *testing.T) {
		fx := effects.Blackhole(effects.WithBlackholeStarColor(tarang.RGB(2, 4, 6)))
		f := tarang.NewFrame(20, 10)
		fx.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		fx.Step(190*time.Millisecond, f)
		if !frameHasAnyColor(f) {
			t.Fatal("starfield was not painted")
		}

		plain := effects.Blackhole(effects.WithBlackholeStarColor(tarang.Color{}))
		plain.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		plain.Step(190*time.Millisecond, f)
		if frameHasAnyColor(f) {
			t.Fatal("starfield was painted despite an unset star color")
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab", effects.Blackhole(effects.WithBlackholeGradient(g)), tarang.WithSeed(1), tarang.WithMaxStep(3*time.Second))
		p.Advance(1900 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the default duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func BenchmarkBlackhole80x24(b *testing.B) {
	benchmarkBatchF(b, effects.Blackhole())
}
