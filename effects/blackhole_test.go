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
		def := effects.Blackhole()
		zero := effects.Blackhole(effects.WithBlackholeDuration(0))
		fDef := tarang.NewFrame(2, 1)
		fZero := tarang.NewFrame(2, 1)
		target := tarang.ParseTarget("ab", 2, 1)
		def.Init(target, 1)
		zero.Init(target, 1)

		var doneDef, doneZero bool
		for range 1200 {
			_, doneDef = def.Step(16666667*time.Nanosecond, fDef)
			_, doneZero = zero.Step(16666667*time.Nanosecond, fZero)
			if doneDef != doneZero {
				t.Fatalf("WithBlackholeDuration(0) completion diverged from default: def=%v zero=%v", doneDef, doneZero)
			}
			if doneDef {
				break
			}
		}
		if !doneDef {
			t.Fatal("default Blackhole did not finish within 20s")
		}
		if fDef.PlainString() != fZero.PlainString() {
			t.Fatalf("final frame diverged: def=%q zero=%q", fDef.PlainString(), fZero.PlainString())
		}
	})
	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.Blackhole(effects.WithBlackholeDuration(2 * time.Second))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1999*time.Millisecond, f); dn {
			t.Fatal("finished before explicit 2s duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at explicit 2s duration")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("final plain = %q, want %q", got, "ab")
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
		p := tarang.New("ab", effects.Blackhole(effects.WithBlackholeGradient(g)), tarang.WithSeed(1), tarang.WithMaxStep(time.Second))
		for range 30 {
			if p.Done() {
				break
			}
			p.Advance(500 * time.Millisecond)
		}
		if !p.Done() {
			t.Fatal("effect did not finish within 15s")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func BenchmarkBlackhole80x24(b *testing.B) {
	benchmarkBatchF(b, effects.Blackhole())
}
