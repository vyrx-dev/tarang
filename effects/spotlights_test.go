package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSpotlightsNativeDurationDefault(t *testing.T) {
	native := tarang.New("amit", effects.Spotlights(),
		tarang.WithSeed(1), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	explicitZero := tarang.New("amit", effects.Spotlights(effects.WithSpotlightsDuration(0)),
		tarang.WithSeed(1), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	for tick := 1; tick <= 50; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithSpotlightsDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: done = %v, want %v", tick, got, want)
		}
		native.Advance(effectTick)
		explicitZero.Advance(effectTick)
	}
}

func TestSpotlightsNativeCompletes(t *testing.T) {
	// The search runs 550 frames, the center path plays out, and the expansion
	// raises the range once per frame; a seeded run always terminates.
	ticks := countNativeTicks(t, "amit", effects.Spotlights(), tarang.WithSeed(1))
	if ticks < 500 || ticks > 900 {
		t.Fatalf("native Spotlights ticks = %d, want a search-length run", ticks)
	}
}

func TestSpotlightsCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.Spotlights(effects.WithSpotlightsDuration(400*time.Millisecond)),
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(200*time.Millisecond),
	)
	p.Advance(200 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the duration elapsed")
	}
	p.Advance(199 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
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
	t.Run("tiny bounds", func(t *testing.T) {
		for _, size := range [][2]int{{1, 1}, {2, 1}} {
			p := driveFinite(t, "你好a",
				effects.Spotlights(effects.WithSpotlightsDuration(300*time.Millisecond)),
				tarang.WithSize(size[0], size[1]))
			want := tarang.New("你好a", nil, tarang.WithSize(size[0], size[1])).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("%dx%d final plain = %q, want %q", size[0], size[1], got, want)
			}
		}
	})

	t.Run("count clamps to at least one", func(t *testing.T) {
		for _, count := range []int{-3, 0, 1, 2, 5} {
			p := driveFinite(t, "amit", effects.Spotlights(
				effects.WithSpotlightsDuration(200*time.Millisecond),
				effects.WithSpotlightsCount(count),
			), tarang.WithSeed(4))
			batchACheckFinal(t, p, "amit")
		}
	})

	t.Run("custom gradient paints the final frame", func(t *testing.T) {
		gradient := tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))
		p := driveFinite(t, "a\nb", effects.Spotlights(
			effects.WithSpotlightsDuration(300*time.Millisecond),
			effects.WithSpotlightsGradient(gradient),
		), tarang.WithSeed(2))
		// The top row ends blue-leaning and the near-center bottom row is bright
		// red; outer cells may be scaled by the beam falloff.
		top := p.Frame().At(0, 0).Style.FG
		if top.B <= top.R {
			t.Fatalf("top row final FG = %+v, want blue-dominant", top)
		}
		bottom := p.Frame().At(0, 1).Style.FG
		if bottom.R <= bottom.B {
			t.Fatalf("bottom row final FG = %+v, want red-dominant", bottom)
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := driveFinite(t, "ab", effects.Spotlights(
			effects.WithSpotlightsDuration(200*time.Millisecond),
			effects.WithSpotlightsGradient(tarang.Gradient{}),
		), tarang.WithSeed(1))
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				if s := p.Frame().At(x, y).Style; !s.IsZero() {
					t.Fatalf("cell (%d,%d) style = %+v, want zero", x, y, s)
				}
			}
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
