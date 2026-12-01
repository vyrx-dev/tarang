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
	t.Run("single glyph", func(t *testing.T) {
		p := tarang.New("x",
			effects.Rings(effects.WithRingsDuration(200*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		p.Advance(200 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})
	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Rings(effects.WithRingsDuration(200*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		p.Advance(200 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})
	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Rings(effects.WithRingsDuration(200*time.Millisecond)),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		p.Advance(200 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})
	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Rings(effects.WithRingsDuration(200 * time.Millisecond))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		fx.Step(200*time.Millisecond, f)
		if _, dn := fx.Step(time.Second, f); !dn {
			t.Fatal("post-done step must stay done")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("post-done frame = %q, want %q", got, "ab")
		}
	})
}

func TestRingsOptions(t *testing.T) {
	t.Run("zero duration keeps native 60 FPS timing", func(t *testing.T) {
		newPlayer := func(fx tarang.Effect) *tarang.Player {
			return tarang.New("amit", fx,
				tarang.WithSeed(7),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second),
			)
		}
		def := newPlayer(effects.Rings())
		zero := newPlayer(effects.Rings(effects.WithRingsDuration(0)))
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
			if step > 4000 {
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
			effects.Rings(effects.WithRingsDuration(d)),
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
	t.Run("count caps the ring count", func(t *testing.T) {
		for _, count := range []int{0, -3, 1, 5} {
			p := tarang.New("amit",
				effects.Rings(
					effects.WithRingsCount(count),
					effects.WithRingsDuration(200*time.Millisecond),
				),
				tarang.WithSeed(1),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(200*time.Millisecond),
			)
			batchFDrive(t, p)
			if got := p.Frame().PlainString(); got != "amit" {
				t.Fatalf("count=%d: final text = %q, want %q", count, got, "amit")
			}
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		d := 300 * time.Millisecond
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.Rings(effects.WithRingsDuration(d), effects.WithRingsGradient(g)),
			tarang.WithSeed(1),
			tarang.WithMaxStep(d),
		)
		p.Advance(d)
		if !p.Done() {
			t.Fatal("effect did not finish at the explicit duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		d := 300 * time.Millisecond
		p := tarang.New("ab",
			effects.Rings(
				effects.WithRingsDuration(d),
				effects.WithRingsGradient(tarang.Gradient{}),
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

func BenchmarkRings80x24(b *testing.B) {
	benchmarkBatchF(b, effects.Rings())
}
