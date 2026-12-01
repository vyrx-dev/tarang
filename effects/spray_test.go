package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSprayNativeFrames(t *testing.T) {
	// One glyph is released per tick, then its eight-color scene plays for 160
	// ticks: four characters release on ticks 1-4 and finish on frame 163.
	if got := countNativeTicks(t, "amit", effects.Spray()); got != 163 {
		t.Fatalf("native Spray ticks = %d, want 163", got)
	}
}

func TestSprayNativeDurationDefault(t *testing.T) {
	mk := func(opts ...effects.SprayOption) *tarang.Player {
		return tarang.New("amit", effects.Spray(opts...),
			tarang.WithSeed(3),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(time.Second),
		)
	}
	native := mk()
	zero := mk(effects.WithSprayDuration(0))
	negative := mk(effects.WithSprayDuration(-time.Second))
	for tick := 1; tick <= 60; tick++ {
		if got, want := zero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithSprayDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := negative.View(), native.View(); got != want {
			t.Fatalf("tick %d: negative duration view = %q, want %q", tick, got, want)
		}
		native.Advance(effectTick)
		zero.Advance(effectTick)
		negative.Advance(effectTick)
	}
}

func TestSprayDurationScaling(t *testing.T) {
	const d = 700 * time.Millisecond
	p := tarang.New("amit",
		effects.Spray(effects.WithSprayDuration(d)),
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

func TestSprayDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Spray(effects.WithSprayDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)

	first := tarang.New("abcdefghij", effects.Spray(effects.WithSprayDuration(600*time.Millisecond)),
		tarang.WithSeed(9), tarang.WithSize(20, 8), tarang.WithColorProfile(tarang.ProfileNone))
	second := tarang.New("abcdefghij", effects.Spray(effects.WithSprayDuration(600*time.Millisecond)),
		tarang.WithSeed(10), tarang.WithSize(20, 8), tarang.WithColorProfile(tarang.ProfileNone))
	if first.View() == second.View() {
		t.Fatal("different seeds produced the same spray start")
	}
}

func TestSprayEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Spray())
}

func TestSprayWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Spray(effects.WithSprayDuration(400 * time.Millisecond))
	})
}

func TestSprayTinyBounds(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {2, 1}} {
		p := driveFinite(t, "你好a",
			effects.Spray(effects.WithSprayDuration(300*time.Millisecond)),
			tarang.WithSize(size[0], size[1]),
		)
		want := tarang.New("你好a", nil, tarang.WithSize(size[0], size[1])).Frame().PlainString()
		if got := p.Frame().PlainString(); got != want {
			t.Fatalf("%dx%d final plain = %q, want %q", size[0], size[1], got, want)
		}
		checkWideCellInvariant(t, p.Frame())
	}
}

func TestSprayOptions(t *testing.T) {
	t.Run("default nozzle is the right edge", func(t *testing.T) {
		mk := func(explicit bool) *tarang.Player {
			opts := []effects.SprayOption{effects.WithSprayDuration(400 * time.Millisecond)}
			if explicit {
				opts = append(opts, effects.WithSprayDirection(effects.RightToLeft))
			}
			return tarang.New("amit", effects.Spray(opts...),
				tarang.WithSeed(5), tarang.WithSize(10, 4), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
		}
		def := mk(false)
		right := mk(true)
		for tick := 1; tick <= 30; tick++ {
			if got, want := right.View(), def.View(); got != want {
				t.Fatalf("tick %d: explicit RightToLeft view = %q, want default %q", tick, got, want)
			}
			def.Advance(effectTick)
			right.Advance(effectTick)
		}
	})

	t.Run("directions move the nozzle", func(t *testing.T) {
		mid := make(map[string]bool)
		for _, dir := range []effects.Direction{
			effects.LeftToRight,
			effects.RightToLeft,
			effects.TopToBottom,
			effects.BottomToTop,
			effects.Diagonal,
		} {
			p := tarang.New("ab\ncd", effects.Spray(
				effects.WithSprayDirection(dir),
				effects.WithSprayGradient(tarang.Gradient{}),
			), tarang.WithSeed(2), tarang.WithSize(12, 5), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
			p.Advance(effectTick)
			p.Advance(effectTick)
			mid[p.View()] = true

			done := driveFinite(t, "ab\ncd", effects.Spray(
				effects.WithSprayDuration(300*time.Millisecond),
				effects.WithSprayDirection(dir),
			), tarang.WithSeed(2), tarang.WithSize(12, 5))
			want := tarang.New("ab\ncd", nil, tarang.WithSize(12, 5)).Frame().PlainString()
			if got := done.Frame().PlainString(); got != want {
				t.Fatalf("direction %d final plain = %q, want %q", dir, got, want)
			}
		}
		if len(mid) < 2 {
			t.Fatalf("all spray directions rendered identical frames: %v", mid)
		}
	})

	t.Run("nil ease keeps the default", func(t *testing.T) {
		mk := func(opts ...effects.SprayOption) *tarang.Player {
			return tarang.New("ab\ncd", effects.Spray(opts...),
				tarang.WithSeed(6), tarang.WithSize(12, 5), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
		}
		nilEase := mk(effects.WithSprayDuration(400*time.Millisecond), effects.WithSprayEase(nil),
			effects.WithSprayGradient(tarang.Gradient{}))
		def := mk(effects.WithSprayDuration(400*time.Millisecond), effects.WithSprayGradient(tarang.Gradient{}))
		for tick := 1; tick <= 40; tick++ {
			if got, want := nilEase.View(), def.View(); got != want {
				t.Fatalf("tick %d: nil ease view = %q, want %q", tick, got, want)
			}
			nilEase.Advance(effectTick)
			def.Advance(effectTick)
		}
	})

	t.Run("custom ease changes the flight", func(t *testing.T) {
		mk := func(fn ease.Func) *tarang.Player {
			return tarang.New("ab\ncd", effects.Spray(
				effects.WithSprayDuration(400*time.Millisecond),
				effects.WithSprayGradient(tarang.Gradient{}),
				effects.WithSprayEase(fn),
			), tarang.WithSeed(6), tarang.WithSize(12, 5), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
		}
		linear := mk(ease.Linear)
		def := mk(nil)
		differ := false
		for range 25 {
			linear.Advance(effectTick)
			def.Advance(effectTick)
			if linear.View() != def.View() {
				differ = true
			}
		}
		if !differ {
			t.Fatal("linear and quadratic easing rendered identical flight frames")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Spray(
				effects.WithSprayDuration(400*time.Millisecond),
				effects.WithSprayGradient(tarang.Gradient{}),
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
			effects.Spray(
				effects.WithSprayDuration(300*time.Millisecond),
				effects.WithSprayGradient(tarang.NewGradient(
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

func TestSprayZeroAlloc(t *testing.T) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Spray(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Spray allocs/op = %v, want 0", allocs)
	}
}

func BenchmarkSpray80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Spray(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
