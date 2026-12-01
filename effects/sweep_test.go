package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSweepNativeFrames(t *testing.T) {
	// Both 100-step in-out-circ easing passes plus the trailing scene make 220
	// terminaltexteffects frames; Tarang presents one extra host step.
	if got := countNativeTicks(t, "ab", effects.Sweep(), tarang.WithSeed(1)); got != 221 {
		t.Fatalf("native Sweep ticks = %d, want 221", got)
	}
}

func TestSweepNativeDurationDefault(t *testing.T) {
	native := tarang.New("amit", effects.Sweep(),
		tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	explicitZero := tarang.New("amit", effects.Sweep(effects.WithSweepDuration(0)),
		tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	for tick := 1; tick <= 50; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithSweepDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: done = %v, want %v", tick, got, want)
		}
		native.Advance(effectTick)
		explicitZero.Advance(effectTick)
	}
}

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
	t.Run("tiny bounds", func(t *testing.T) {
		for _, size := range [][2]int{{1, 1}, {2, 1}} {
			p := driveFinite(t, "你好a",
				effects.Sweep(effects.WithSweepDuration(200*time.Millisecond)),
				tarang.WithSize(size[0], size[1]))
			want := tarang.New("你好a", nil, tarang.WithSize(size[0], size[1])).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("%dx%d final plain = %q, want %q", size[0], size[1], got, want)
			}
		}
	})

	t.Run("direction controls the first pass", func(t *testing.T) {
		drive := func(dir effects.Direction) *tarang.Player {
			return tarang.New("ab",
				effects.Sweep(effects.WithSweepDirection(dir)),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second),
			)
		}
		// With two groups the in-out-circ easer reveals the first group on frame
		// 49: one sweep symbol at the leading edge of the chosen direction.
		left := drive(effects.LeftToRight)
		for range 49 {
			left.Advance(effectTick)
		}
		if got := left.Frame().At(0, 0).Rune; got != '█' {
			t.Fatalf("left-to-right first cell = %q, want sweep symbol", got)
		}
		if got := left.Frame().At(1, 0).Rune; got != ' ' {
			t.Fatalf("left-to-right last cell = %q, want blank", got)
		}

		right := drive(effects.RightToLeft)
		for range 49 {
			right.Advance(effectTick)
		}
		if got := right.Frame().At(0, 0).Rune; got != ' ' {
			t.Fatalf("right-to-left first cell = %q, want blank", got)
		}
		if got := right.Frame().At(1, 0).Rune; got != '█' {
			t.Fatalf("right-to-left last cell = %q, want sweep symbol", got)
		}
	})

	t.Run("custom gradient paints the final frame", func(t *testing.T) {
		gradient := tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))
		p := driveFinite(t, "a\nb", effects.Sweep(
			effects.WithSweepDuration(200*time.Millisecond),
			effects.WithSweepGradient(gradient),
		))
		if got := p.Frame().At(0, 0).Style.FG; got != tarang.RGB(0, 0, 255) {
			t.Fatalf("top row final FG = %+v, want blue", got)
		}
		if got := p.Frame().At(0, 1).Style.FG; got != tarang.RGB(255, 0, 0) {
			t.Fatalf("bottom row final FG = %+v, want red", got)
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := driveFinite(t, "ab", effects.Sweep(
			effects.WithSweepDuration(200*time.Millisecond),
			effects.WithSweepGradient(tarang.Gradient{}),
		))
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				if s := p.Frame().At(x, y).Style; !s.IsZero() {
					t.Fatalf("cell (%d,%d) style = %+v, want zero", x, y, s)
				}
			}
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
