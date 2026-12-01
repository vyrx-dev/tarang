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
	t.Run("single glyph", func(t *testing.T) {
		p := tarang.New("x",
			effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(150*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(150*time.Millisecond),
		)
		p.Advance(150 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})
	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(150*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(150*time.Millisecond),
		)
		p.Advance(150 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})
	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(150*time.Millisecond)),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(150*time.Millisecond),
		)
		p.Advance(150 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})
	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(150 * time.Millisecond))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		fx.Step(150*time.Millisecond, f)
		if _, dn := fx.Step(time.Second, f); !dn {
			t.Fatal("post-done step must stay done")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("post-done frame = %q, want %q", got, "ab")
		}
	})
	t.Run("zero duration keeps native 60 FPS timing", func(t *testing.T) {
		newPlayer := func(fx tarang.Effect) *tarang.Player {
			return tarang.New("amit", fx,
				tarang.WithSeed(7),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second),
			)
		}
		def := newPlayer(effects.OrbitingVolley())
		zero := newPlayer(effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(0)))
		for step := 0; ; step++ {
			if def.Done() != zero.Done() {
				t.Fatalf("step %d: done default=%v zero=%v", step, def.Done(), zero.Done())
			}
			if def.View() != zero.View() {
				t.Fatalf("step %d: views differ", step)
			}
			if def.Done() {
				break
			}
			if step > 1000 {
				t.Fatal("effect did not finish")
			}
			def.Advance(time.Second / 60)
			zero.Advance(time.Second / 60)
		}
		if got := def.Frame().PlainString(); got != "amit" {
			t.Fatalf("final text = %q, want %q", got, "amit")
		}
	})
	t.Run("explicit duration scales the timeline", func(t *testing.T) {
		d := 300 * time.Millisecond
		p := tarang.New("amit",
			effects.OrbitingVolley(effects.WithOrbitingVolleyDuration(d)),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(d),
		)
		p.Advance(d - time.Millisecond)
		if p.Done() {
			t.Fatal("finished before the explicit duration")
		}
		p.Advance(time.Millisecond)
		if !p.Done() {
			t.Fatal("did not finish at the explicit duration")
		}
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("final text = %q, want %q", got, "amit")
		}
	})
}

func TestOrbitingVolleyOptions(t *testing.T) {
	t.Run("launcher color is applied", func(t *testing.T) {
		color := tarang.RGB(8, 6, 4)
		fx := effects.OrbitingVolley(effects.WithOrbitingVolleyLauncherColor(color))
		f := tarang.NewFrame(20, 10)
		fx.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		fx.Step(0, f)
		if !frameHasLauncher(f, color) {
			t.Fatal("launchers were not painted in the launcher color")
		}

		plain := effects.OrbitingVolley(effects.WithOrbitingVolleyLauncherColor(tarang.Color{}))
		plain.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		plain.Step(0, f)
		if !frameHasLauncherColor(f) {
			t.Fatal("launchers were not drawn with gradient colors")
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		d := 150 * time.Millisecond
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.OrbitingVolley(
				effects.WithOrbitingVolleyDuration(d),
				effects.WithOrbitingVolleyGradient(g),
			),
			tarang.WithSeed(1),
			tarang.WithMaxStep(d),
		)
		p.Advance(d)
		if !p.Done() {
			t.Fatal("effect did not finish")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		d := 150 * time.Millisecond
		p := tarang.New("ab",
			effects.OrbitingVolley(
				effects.WithOrbitingVolleyDuration(d),
				effects.WithOrbitingVolleyGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(d),
		)
		p.Advance(d)
		if !p.Done() {
			t.Fatal("effect did not finish")
		}
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func frameHasLauncher(f *tarang.Frame, color tarang.Color) bool {
	for y := range f.Height() {
		for x := range f.Width() {
			c := f.At(x, y)
			if c.Rune == '█' && c.Style.FG == color {
				return true
			}
		}
	}
	return false
}

func frameHasLauncherColor(f *tarang.Frame) bool {
	for y := range f.Height() {
		for x := range f.Width() {
			c := f.At(x, y)
			if c.Rune == '█' && c.Style.FG.Set {
				return true
			}
		}
	}
	return false
}

func BenchmarkOrbitingVolley80x24(b *testing.B) {
	benchmarkBatchF(b, effects.OrbitingVolley())
}
