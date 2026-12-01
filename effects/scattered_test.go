package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestScatteredNativeFrames(t *testing.T) {
	// A one-row four-character input holds its scattered start for 25 frames,
	// then every glyph converges in six eased steps: 31 native frames.
	if got := countNativeTicks(t, "amit", effects.Scattered()); got != 31 {
		t.Fatalf("native Scattered ticks = %d, want 31", got)
	}
}

func TestScatteredNativeDurationDefault(t *testing.T) {
	mk := func(opts ...effects.ScatteredOption) *tarang.Player {
		return tarang.New("amit", effects.Scattered(opts...),
			tarang.WithSeed(3),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(time.Second),
		)
	}
	native := mk()
	zero := mk(effects.WithScatteredDuration(0))
	negative := mk(effects.WithScatteredDuration(-time.Second))
	for tick := 1; tick <= 40; tick++ {
		if got, want := zero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithScatteredDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := negative.View(), native.View(); got != want {
			t.Fatalf("tick %d: negative duration view = %q, want %q", tick, got, want)
		}
		native.Advance(effectTick)
		zero.Advance(effectTick)
		negative.Advance(effectTick)
	}
}

func TestScatteredDurationScaling(t *testing.T) {
	const d = 700 * time.Millisecond
	p := tarang.New("amit",
		effects.Scattered(effects.WithScatteredDuration(d)),
		tarang.WithSeed(4),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	p.Advance(d - time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
	}
	batchACheckFinal(t, p, "amit")
}

func TestScatteredDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Scattered(effects.WithScatteredDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)

	first := tarang.New("abcdef", effects.Scattered(effects.WithScatteredDuration(600*time.Millisecond)),
		tarang.WithSeed(9), tarang.WithSize(10, 4), tarang.WithColorProfile(tarang.ProfileNone))
	second := tarang.New("abcdef", effects.Scattered(effects.WithScatteredDuration(600*time.Millisecond)),
		tarang.WithSeed(10), tarang.WithSize(10, 4), tarang.WithColorProfile(tarang.ProfileNone))
	if first.View() == second.View() {
		t.Fatal("different seeds produced the same scattered start")
	}
}

func TestScatteredOpensWithHold(t *testing.T) {
	p := tarang.New("abcdef",
		effects.Scattered(),
		tarang.WithSeed(5), tarang.WithSize(10, 5), tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	start := p.View()
	// terminaltexteffects presents 25 unchanged held frames before moving.
	for range 24 {
		if p.Done() {
			t.Fatal("finished during the opening hold")
		}
		p.Advance(effectTick)
		if got := p.View(); got != start {
			t.Fatalf("held frame changed during the opening hold: %q", got)
		}
	}
	if p.Done() {
		t.Fatal("finished during the opening hold")
	}
}

func TestScatteredEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Scattered())
}

func TestScatteredWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Scattered(effects.WithScatteredDuration(400 * time.Millisecond))
	})
}

func TestScatteredTinyBounds(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {2, 1}} {
		p := driveFinite(t, "你好a",
			effects.Scattered(effects.WithScatteredDuration(300*time.Millisecond)),
			tarang.WithSize(size[0], size[1]),
		)
		want := tarang.New("你好a", nil, tarang.WithSize(size[0], size[1])).Frame().PlainString()
		if got := p.Frame().PlainString(); got != want {
			t.Fatalf("%dx%d final plain = %q, want %q", size[0], size[1], got, want)
		}
		checkWideCellInvariant(t, p.Frame())
	}
}

func TestScatteredOptions(t *testing.T) {
	t.Run("nil ease keeps the default", func(t *testing.T) {
		mk := func(opts ...effects.ScatteredOption) *tarang.Player {
			return tarang.New("ab\ncd", effects.Scattered(opts...),
				tarang.WithSeed(6), tarang.WithSize(10, 5), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
		}
		nilEase := mk(effects.WithScatteredDuration(500*time.Millisecond),
			effects.WithScatteredEase(nil), effects.WithScatteredGradient(tarang.Gradient{}))
		def := mk(effects.WithScatteredDuration(500*time.Millisecond),
			effects.WithScatteredGradient(tarang.Gradient{}))
		for tick := 1; tick <= 60; tick++ {
			if got, want := nilEase.View(), def.View(); got != want {
				t.Fatalf("tick %d: nil ease view = %q, want %q", tick, got, want)
			}
			nilEase.Advance(effectTick)
			def.Advance(effectTick)
		}
	})

	t.Run("custom ease changes the trajectory", func(t *testing.T) {
		mk := func(fn ease.Func) *tarang.Player {
			return tarang.New("ab\ncd", effects.Scattered(
				effects.WithScatteredDuration(500*time.Millisecond),
				effects.WithScatteredGradient(tarang.Gradient{}),
				effects.WithScatteredEase(fn),
			), tarang.WithSeed(6), tarang.WithSize(10, 5), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
		}
		linear := mk(ease.Linear)
		def := mk(nil)
		differ := false
		for range 40 {
			linear.Advance(effectTick)
			def.Advance(effectTick)
			if linear.View() != def.View() {
				differ = true
			}
		}
		if !differ {
			t.Fatal("linear and in_out_back easing rendered identical trajectories")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Scattered(
				effects.WithScatteredDuration(400*time.Millisecond),
				effects.WithScatteredGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(time.Second),
		)
		for range 30 {
			if strings.Contains(p.View(), "\x1b") {
				t.Fatalf("empty gradient produced ANSI: %q", p.View())
			}
			p.Advance(20 * time.Millisecond)
		}
	})

	t.Run("custom gradient paints rows", func(t *testing.T) {
		p := tarang.New("a\nb",
			effects.Scattered(
				effects.WithScatteredDuration(300*time.Millisecond),
				effects.WithScatteredGradient(tarang.NewGradient(
					tarang.MustHex("#ff0000"),
					tarang.MustHex("#0000ff"),
				)),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(time.Second),
		)
		for !p.Done() {
			p.Advance(50 * time.Millisecond)
		}
		top := p.Frame().At(0, 0).Style.FG
		bottom := p.Frame().At(0, 1).Style.FG
		if top.B <= top.R {
			t.Fatalf("top row final FG = %+v, want blue-dominant", top)
		}
		if bottom.R <= bottom.B {
			t.Fatalf("bottom row final FG = %+v, want red-dominant", bottom)
		}
	})
}

func TestScatteredZeroAlloc(t *testing.T) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Scattered(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Scattered allocs/op = %v, want 0", allocs)
	}
}

func BenchmarkScattered80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Scattered(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
