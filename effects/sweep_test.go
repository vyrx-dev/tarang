package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSweepCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.Sweep(effects.WithSweepDuration(400*time.Millisecond)),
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
		t.Fatalf("Sweep allocs = %v, want 0", allocs)
	}
}

func TestSweepEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Sweep())
}

func TestSweepDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Sweep(effects.WithSweepDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestSweepWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Sweep(effects.WithSweepDuration(400 * time.Millisecond))
	})
}

func TestSweepOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Sweep(effects.WithSweepDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1399*time.Millisecond, f); dn {
			t.Fatal("finished before the 1400ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1400ms default duration")
		}
	})

	t.Run("direction controls the first pass", func(t *testing.T) {
		left := tarang.New("ab",
			effects.Sweep(
				effects.WithSweepDuration(time.Second),
				effects.WithSweepDirection(effects.LeftToRight),
			),
			tarang.WithMaxStep(2*time.Second),
		)
		left.Advance(250 * time.Millisecond)
		if got := left.Frame().At(0, 0).Rune; got != 'a' {
			t.Fatalf("left-to-right first cell = %q, want %q", got, 'a')
		}
		if got := left.Frame().At(1, 0).Rune; got != ' ' {
			t.Fatalf("left-to-right last cell = %q, want blank", got)
		}

		right := tarang.New("ab",
			effects.Sweep(
				effects.WithSweepDuration(time.Second),
				effects.WithSweepDirection(effects.RightToLeft),
			),
			tarang.WithMaxStep(2*time.Second),
		)
		right.Advance(250 * time.Millisecond)
		if got := right.Frame().At(0, 0).Rune; got != ' ' {
			t.Fatalf("right-to-left first cell = %q, want blank", got)
		}
		if got := right.Frame().At(1, 0).Rune; got != 'b' {
			t.Fatalf("right-to-left last cell = %q, want %q", got, 'b')
		}
	})

	t.Run("second pass paints back to front", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Sweep(
				effects.WithSweepDuration(time.Second),
				effects.WithSweepGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(2*time.Second),
		)
		p.Advance(750 * time.Millisecond)
		if p.Frame().At(0, 0).Style.IsZero() {
			t.Fatal("first glyph should still be dim before the reverse wave reaches it")
		}
		if !p.Frame().At(1, 0).Style.IsZero() {
			t.Fatal("last glyph should be painted unstyled after the reverse wave passes")
		}

		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("final view = %q, want %q", got, "ab")
		}
	})
}

func BenchmarkSweep80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Sweep(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
