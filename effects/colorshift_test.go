package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// effectTick is one native terminaltexteffects 60 FPS frame.
const effectTick = time.Second/60 + time.Nanosecond

// driveFinite runs an effect at coarse steps until it reports done and returns
// the player. It is used for outcome assertions, not frame-accurate timing.
func driveFinite(t *testing.T, text string, fx tarang.Effect, opts ...tarang.Option) *tarang.Player {
	t.Helper()
	all := append([]tarang.Option{
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	}, opts...)
	p := tarang.New(text, fx, all...)
	for range 4000 {
		if p.Done() {
			return p
		}
		p.Advance(100 * time.Millisecond)
	}
	t.Fatalf("effect did not finish: view=%q", p.View())
	return p
}

// countNativeTicks drives an effect one 60 FPS tick at a time and returns the
// number of presented frames, counting the post-Init frame as tick 1. Native
// effects present their final frame once more before reporting done.
func countNativeTicks(t *testing.T, text string, fx tarang.Effect, opts ...tarang.Option) int {
	t.Helper()
	all := append([]tarang.Option{
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	}, opts...)
	p := tarang.New(text, fx, all...)
	ticks := 1
	for !p.Done() && ticks < 8000 {
		p.Advance(effectTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 8000 native ticks")
	}
	return ticks
}

func TestColorShiftNativeFrames(t *testing.T) {
	// terminaltexteffects' default ColorShift presents 3 gradient cycles of 85
	// colors at 2 ticks each, then an 18-tick final gradient: 528 frames.
	if got := countNativeTicks(t, "amit", effects.ColorShift()); got != 529 {
		t.Fatalf("native ColorShift ticks = %d, want 529", got)
	}
}

func TestColorShiftNativeDurationDefault(t *testing.T) {
	native := tarang.New("amit\nok", effects.ColorShift(),
		tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	explicitZero := tarang.New("amit\nok", effects.ColorShift(effects.WithColorShiftDuration(0)),
		tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	for tick := 1; tick <= 40; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithColorShiftDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: done = %v, want %v", tick, got, want)
		}
		native.Advance(effectTick)
		explicitZero.Advance(effectTick)
	}
}

func TestColorShiftDurationScaling(t *testing.T) {
	p := tarang.New("amit", effects.ColorShift(effects.WithColorShiftDuration(300*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	if p.Done() {
		t.Fatal("finished before any time elapsed")
	}
	p.Advance(299 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
	}
	batchACheckFinal(t, p, "amit")
}

func TestColorShiftLoop(t *testing.T) {
	p := tarang.New("amit", effects.ColorShift(
		effects.WithColorShiftDuration(200*time.Millisecond),
		effects.WithColorShiftLoop(true),
	), tarang.WithMaxStep(time.Second))

	seen := map[string]bool{p.View(): true}
	for range 4 {
		p.Advance(50 * time.Millisecond)
		seen[p.View()] = true
		if p.Done() {
			t.Fatal("looping ColorShift must never finish")
		}
	}
	if len(seen) < 2 {
		t.Fatalf("expected the gradient to shift, saw %d distinct views", len(seen))
	}
	for range 20 {
		p.Advance(100 * time.Millisecond)
	}
	if p.Done() {
		t.Fatal("looping ColorShift finished after many cycles")
	}
	if got := p.Frame().PlainString(); got != "amit" {
		t.Fatalf("looping glyphs = %q, want %q", got, "amit")
	}
}

func TestColorShiftCustomGradientFinal(t *testing.T) {
	gradient := tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))
	// A single row maps to the first stop of TTE's vertical final gradient.
	single := driveFinite(t, "ab", effects.ColorShift(
		effects.WithColorShiftDuration(100*time.Millisecond),
		effects.WithColorShiftGradient(gradient),
	))
	if got := single.Frame().At(0, 0).Style.FG; got != tarang.RGB(255, 0, 0) {
		t.Fatalf("single-row final FG = %+v, want red", got)
	}

	// The bottom row is 0.0 and the top row is 1.0.
	two := driveFinite(t, "a\nb", effects.ColorShift(
		effects.WithColorShiftDuration(100*time.Millisecond),
		effects.WithColorShiftGradient(gradient),
	))
	if got := two.Frame().At(0, 0).Style.FG; got != tarang.RGB(0, 0, 255) {
		t.Fatalf("top row final FG = %+v, want blue", got)
	}
	if got := two.Frame().At(0, 1).Style.FG; got != tarang.RGB(255, 0, 0) {
		t.Fatalf("bottom row final FG = %+v, want red", got)
	}
}

func TestColorShiftDirection(t *testing.T) {
	// With an explicit horizontal direction the rightmost cell of a two-cell row
	// rotates by half the palette; the first frame stores the rotation.
	p := tarang.New("ab", effects.ColorShift(
		effects.WithColorShiftDuration(100*time.Millisecond),
		effects.WithColorShiftDirection(effects.LeftToRight),
		effects.WithColorShiftGradient(tarang.NewGradient(tarang.RGB(255, 0, 0), tarang.RGB(0, 0, 255))),
	), tarang.WithMaxStep(time.Second))
	firstA := p.Frame().At(0, 0).Style.FG
	firstB := p.Frame().At(1, 0).Style.FG
	if firstA == firstB {
		t.Fatalf("directional palette did not rotate: both %+v", firstA)
	}
	if !p.Done() {
		p.Advance(100 * time.Millisecond)
	}
	if got := p.Frame().PlainString(); got != "ab" {
		t.Fatalf("final plain = %q, want %q", got, "ab")
	}
}

func TestColorShiftEdgeCases(t *testing.T) {
	t.Run("empty text finite", func(t *testing.T) {
		batchACheckEmpty(t, effects.ColorShift())
	})

	t.Run("empty text loop", func(t *testing.T) {
		fx := effects.ColorShift(effects.WithColorShiftLoop(true))
		f := tarang.NewFrame(0, 0)
		fx.Init(tarang.ParseTarget("", 0, 0), 1)
		for i := range 3 {
			if ch, dn := fx.Step(0, f); ch || dn {
				t.Fatalf("step %d = (%v,%v), want (false,false)", i, ch, dn)
			}
		}
	})

	t.Run("single glyph", func(t *testing.T) {
		p := driveFinite(t, "x", effects.ColorShift(effects.WithColorShiftDuration(100*time.Millisecond)))
		if got := p.View(); got != "x" {
			t.Fatalf("final view = %q, want %q", got, "x")
		}
	})

	t.Run("wide glyphs", func(t *testing.T) {
		batchACheckWide(t, func() tarang.Effect {
			return effects.ColorShift(effects.WithColorShiftDuration(200 * time.Millisecond))
		})
	})

	t.Run("tiny bounds", func(t *testing.T) {
		for _, size := range [][2]int{{1, 1}, {2, 1}} {
			p := driveFinite(t, "你好a",
				effects.ColorShift(effects.WithColorShiftDuration(100*time.Millisecond)),
				tarang.WithSize(size[0], size[1]))
			want := tarang.New("你好a", nil, tarang.WithSize(size[0], size[1])).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("%dx%d final plain = %q, want %q", size[0], size[1], got, want)
			}
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := driveFinite(t, "ab", effects.ColorShift(
			effects.WithColorShiftDuration(100*time.Millisecond),
			effects.WithColorShiftGradient(tarang.Gradient{}),
		))
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				if s := p.Frame().At(x, y).Style; !s.IsZero() {
					t.Fatalf("cell (%d,%d) style = %+v, want zero", x, y, s)
				}
			}
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("unstyled view = %q, want %q", got, "ab")
		}
	})
}

func TestColorShiftDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.ColorShift(effects.WithColorShiftDuration(400 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func benchmarkColorShift(b *testing.B, width, height int) {
	b.Helper()
	line := strings.Repeat("x", width)
	text := strings.Repeat(line+"\n", height-1) + line
	// Loop mode keeps the effect running, so the benchmark measures steady-state
	// per-frame cost without resetting between frames.
	p := tarang.New(text,
		effects.ColorShift(effects.WithColorShiftLoop(true)),
		tarang.WithSize(width, height),
	)
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func BenchmarkColorShift80x24(b *testing.B) {
	benchmarkColorShift(b, 80, 24)
}
