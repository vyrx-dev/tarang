package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestOrbitingVolleyCompletionAndReset(t *testing.T) {
	t.Run("final text", func(t *testing.T) {
		batchFCheckFinal(t, effects.OrbitingVolley())
	})
	t.Run("determinism", func(t *testing.T) {
		batchFCheckDeterminism(t, func() tarang.Effect { return effects.OrbitingVolley() })
	})
	t.Run("reset", func(t *testing.T) {
		batchFCheckReset(t, func() tarang.Effect { return effects.OrbitingVolley() })
	})
	t.Run("zero alloc", func(t *testing.T) {
		batchFCheckZeroAlloc(t, effects.OrbitingVolley())
	})
}

func TestOrbitingVolleyEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchFCheckEmpty(t, effects.OrbitingVolley())
	})
	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.OrbitingVolley())
	})
}

func TestOrbitingVolleyOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1799*time.Millisecond, f); dn {
			t.Fatal("finished before the 1800ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1800ms default duration")
		}
	})
	t.Run("launcher color is applied", func(t *testing.T) {
		color := tarang.RGB(8, 6, 4)
		fx := effects.OrbitingVolley(effects.WithOrbitingVolleyLauncherColor(color))
		f := tarang.NewFrame(20, 10)
		fx.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		fx.Step(100*time.Millisecond, f)
		if !frameHasLauncher(f, color) {
			t.Fatal("launchers were not painted in the launcher color")
		}

		plain := effects.OrbitingVolley(effects.WithOrbitingVolleyLauncherColor(tarang.Color{}))
		plain.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		plain.Step(100*time.Millisecond, f)
		if !frameHasLauncher(f, tarang.Color{}) {
			t.Fatal("launchers were not drawn when the launcher color is unset")
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab", effects.OrbitingVolley(effects.WithOrbitingVolleyGradient(g)), tarang.WithSeed(1), tarang.WithMaxStep(3*time.Second))
		p.Advance(1800 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the default duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func frameHasLauncher(f *tarang.Frame, color tarang.Color) bool {
	for y := range f.Height() {
		for x := range f.Width() {
			c := f.At(x, y)
			if c.Rune == '◆' && c.Style.FG == color {
				return true
			}
		}
	}
	return false
}

func BenchmarkOrbitingVolley80x24(b *testing.B) {
	benchmarkBatchF(b, effects.OrbitingVolley())
}
