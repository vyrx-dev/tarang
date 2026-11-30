package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSpotlightsCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.Spotlights(effects.WithSpotlightsDuration(400*time.Millisecond)),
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
		t.Fatalf("Spotlights allocs = %v, want 0", allocs)
	}
}

func TestSpotlightsEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Spotlights())
}

func TestSpotlightsDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Spotlights(effects.WithSpotlightsDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestSpotlightsWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Spotlights(effects.WithSpotlightsDuration(400 * time.Millisecond))
	})
}

func TestSpotlightsOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Spotlights(effects.WithSpotlightsDuration(0))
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
		for _, count := range []int{0, -3} {
			p := batchADriveToDone(t, "ab",
				effects.Spotlights(
					effects.WithSpotlightsDuration(200*time.Millisecond),
					effects.WithSpotlightsCount(count),
				),
			)
			batchACheckFinal(t, p, "ab")
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Spotlights(
				effects.WithSpotlightsDuration(100*time.Millisecond),
				effects.WithSpotlightsGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("final view = %q, want %q", got, "ab")
		}
	})
}

func BenchmarkSpotlights80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Spotlights(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
