package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestPourNativeFrames(t *testing.T) {
	// A one-row, four-column pour releases two glyphs every other tick and
	// holds the 13-step color scene for six ticks per step: 80 native frames.
	if got := countNativeTicks(t, "amit", effects.Pour()); got != 80 {
		t.Fatalf("native Pour ticks = %d, want 80", got)
	}
}

func TestPourNativeDurationDefault(t *testing.T) {
	mk := func(opts ...effects.PourOption) *tarang.Player {
		return tarang.New("ab\ncd", effects.Pour(opts...),
			tarang.WithSeed(3),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(time.Second),
		)
	}
	native := mk()
	zero := mk(effects.WithPourDuration(0))
	negative := mk(effects.WithPourDuration(-time.Second))
	for tick := 1; tick <= 60; tick++ {
		if got, want := zero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithPourDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := negative.View(), native.View(); got != want {
			t.Fatalf("tick %d: negative duration view = %q, want %q", tick, got, want)
		}
		native.Advance(effectTick)
		zero.Advance(effectTick)
		negative.Advance(effectTick)
	}
}

func TestPourDurationScaling(t *testing.T) {
	const d = 700 * time.Millisecond
	p := tarang.New("amit",
		effects.Pour(effects.WithPourDuration(d)),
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

func TestPourDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Pour(effects.WithPourDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestPourEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Pour())
}

func TestPourWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Pour(effects.WithPourDuration(400 * time.Millisecond))
	})
}

func TestPourTinyBounds(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {2, 1}} {
		p := driveFinite(t, "你好a",
			effects.Pour(effects.WithPourDuration(300*time.Millisecond)),
			tarang.WithSize(size[0], size[1]),
		)
		want := tarang.New("你好a", nil, tarang.WithSize(size[0], size[1])).Frame().PlainString()
		if got := p.Frame().PlainString(); got != want {
			t.Fatalf("%dx%d final plain = %q, want %q", size[0], size[1], got, want)
		}
		checkWideCellInvariant(t, p.Frame())
	}
}

func TestPourOptions(t *testing.T) {
	t.Run("default direction is top to bottom", func(t *testing.T) {
		def := tarang.New("ab\ncd", effects.Pour(effects.WithPourDuration(400*time.Millisecond)),
			tarang.WithSeed(5), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		top := tarang.New("ab\ncd", effects.Pour(
			effects.WithPourDuration(400*time.Millisecond),
			effects.WithPourDirection(effects.TopToBottom),
		), tarang.WithSeed(5), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		for tick := 1; tick <= 30; tick++ {
			if got, want := top.View(), def.View(); got != want {
				t.Fatalf("tick %d: explicit TopToBottom view = %q, want default %q", tick, got, want)
			}
			def.Advance(effectTick)
			top.Advance(effectTick)
		}
	})

	t.Run("directions pour from their edge", func(t *testing.T) {
		mid := make(map[string]bool)
		for _, dir := range []effects.Direction{
			effects.LeftToRight,
			effects.RightToLeft,
			effects.TopToBottom,
			effects.BottomToTop,
			effects.Diagonal,
		} {
			midPlayer := tarang.New("ab\ncd", effects.Pour(
				effects.WithPourDirection(dir),
				effects.WithPourGradient(tarang.Gradient{}),
			), tarang.WithSeed(2), tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second))
			midPlayer.Advance(effectTick)
			midPlayer.Advance(effectTick)
			mid[midPlayer.View()] = true

			p := driveFinite(t, "ab\ncd", effects.Pour(
				effects.WithPourDuration(300*time.Millisecond),
				effects.WithPourDirection(dir),
			), tarang.WithSeed(2))
			batchACheckFinal(t, p, "ab\ncd")
		}
		if len(mid) < 2 {
			t.Fatalf("all pour directions rendered identical frames: %v", mid)
		}
	})

	t.Run("nil ease keeps the default", func(t *testing.T) {
		mk := func(fn ease.Func) *tarang.Player {
			return tarang.New("ab\ncd",
				effects.Pour(
					effects.WithPourDuration(400*time.Millisecond),
					effects.WithPourGradient(tarang.Gradient{}),
					effects.WithPourEase(fn),
				),
				tarang.WithSeed(6), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second),
			)
		}
		// An explicit nil option is ignored; the second player is the default.
		nilEase := mk(nil)
		def := tarang.New("ab\ncd", effects.Pour(
			effects.WithPourDuration(400*time.Millisecond),
			effects.WithPourGradient(tarang.Gradient{}),
		), tarang.WithSeed(6), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		for tick := 1; tick <= 40; tick++ {
			if got, want := nilEase.View(), def.View(); got != want {
				t.Fatalf("tick %d: nil ease view = %q, want %q", tick, got, want)
			}
			nilEase.Advance(effectTick)
			def.Advance(effectTick)
		}
	})

	t.Run("custom ease changes the slide", func(t *testing.T) {
		mk := func(fn ease.Func) *tarang.Player {
			return tarang.New("a\nb\nc\nd\ne",
				effects.Pour(
					effects.WithPourGradient(tarang.Gradient{}),
					effects.WithPourEase(fn),
				),
				tarang.WithSeed(6), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second),
			)
		}
		linear := mk(ease.Linear)
		quad := mk(ease.InQuad)
		differ := false
		for range 8 {
			linear.Advance(effectTick)
			quad.Advance(effectTick)
			if linear.View() != quad.View() {
				differ = true
			}
		}
		if !differ {
			t.Fatal("linear and in_quad easing rendered identical slide frames")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Pour(
				effects.WithPourDuration(400*time.Millisecond),
				effects.WithPourGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(time.Second),
		)
		for range 25 {
			if strings.Contains(p.View(), "\x1b") {
				t.Fatalf("empty gradient produced ANSI: %q", p.View())
			}
			p.Advance(20 * time.Millisecond)
		}
	})

	t.Run("custom gradient paints rows", func(t *testing.T) {
		p := tarang.New("a\nb",
			effects.Pour(
				effects.WithPourDuration(200*time.Millisecond),
				effects.WithPourGradient(tarang.NewGradient(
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

func TestPourZeroAlloc(t *testing.T) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Pour(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Pour allocs/op = %v, want 0", allocs)
	}
}

func BenchmarkPour80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Pour(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
