package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

// wipeTick advances exactly one authentic 60 FPS frame.
const wipeTick = time.Second/60 + time.Nanosecond

func wipeTicks(t *testing.T, text string, fx tarang.Effect, opts ...tarang.Option) int {
	t.Helper()
	all := append([]tarang.Option{tarang.WithColorProfile(tarang.ProfileNone)}, opts...)
	p := tarang.New(text, fx, all...)
	ticks := 1 // the post-Init frame is tick 1, matching terminaltexteffects
	for !p.Done() && ticks < 2000 {
		p.Advance(wipeTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 2000 native ticks")
	}
	return ticks
}

func wipeViews(t *testing.T, fx tarang.Effect, n int) []string {
	t.Helper()
	p := tarang.New("ab\ncd", fx, tarang.WithColorProfile(tarang.ProfileNone))
	views := make([]string, 0, n)
	views = append(views, p.View())
	for len(views) < n && !p.Done() {
		p.Advance(wipeTick)
		views = append(views, p.View())
	}
	return views
}

func TestWipeNativeDefaults(t *testing.T) {
	t.Run("authentic tick count", func(t *testing.T) {
		// Wipe reveals 100 eased group steps plus 39 ticks for the last
		// glyph's 13-frame gradient scene.
		if got := wipeTicks(t, "amit", effects.Wipe()); got != 138 {
			t.Fatalf("native ticks = %d, want 138", got)
		}
	})

	t.Run("duration zero matches default", func(t *testing.T) {
		base := wipeViews(t, effects.Wipe(), 60)
		zero := wipeViews(t, effects.Wipe(effects.WithWipeDuration(0)), 60)
		if len(base) != len(zero) {
			t.Fatalf("frame counts differ: %d vs %d", len(base), len(zero))
		}
		for i := range base {
			if base[i] != zero[i] {
				t.Fatalf("frame %d differs: %q vs %q", i, base[i], zero[i])
			}
		}
	})

	t.Run("final frame", func(t *testing.T) {
		p := tarang.New("amit", effects.Wipe())
		driveToDone(t, p)
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("final plain = %q, want %q", got, "amit")
		}
		checkWideCellInvariant(t, p.Frame())
	})
}

func TestWipeDurationScaling(t *testing.T) {
	t.Run("finishes at the requested duration", func(t *testing.T) {
		fx := effects.Wipe(
			effects.WithWipeDuration(500*time.Millisecond),
			effects.WithWipeGradient(tarang.Gradient{}),
		)
		target := tarang.ParseTarget("ab\ncd", 0, 0)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		if _, dn := fx.Step(500*time.Millisecond-time.Nanosecond, f); dn {
			t.Fatal("finished before the configured duration")
		}
		if _, dn := fx.Step(time.Nanosecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
		if got := f.PlainString(); got != "ab\ncd" {
			t.Fatalf("final frame = %q, want %q", got, "ab\ncd")
		}
	})

	t.Run("very short duration still completes", func(t *testing.T) {
		fx := effects.Wipe(
			effects.WithWipeDuration(10*time.Millisecond),
			effects.WithWipeGradient(tarang.Gradient{}),
		)
		target := tarang.ParseTarget("ab", 0, 0)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		if _, dn := fx.Step(9*time.Millisecond, f); dn {
			t.Fatal("finished before 10ms")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at 10ms")
		}
	})
}

func TestWipeDirectionOrder(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)
	tests := []struct {
		name  string
		dir   effects.Direction
		first string
	}{
		// Diagonal is the TTE default group order.
		{"diagonal", effects.Diagonal, "a \n  "},
		// Columns reveal bottom-to-top within a column.
		{"left to right", effects.LeftToRight, "a \nc "},
		{"right to left", effects.RightToLeft, " b\n d"},
		// Rows reveal left-to-right within a row.
		{"top to bottom", effects.TopToBottom, "ab\n  "},
		{"bottom to top", effects.BottomToTop, "  \ncd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := effects.Wipe(
				effects.WithWipeDirection(tt.dir),
				effects.WithWipeEase(ease.Linear),
				effects.WithWipeGradient(tarang.Gradient{}),
			)
			f := tarang.NewFrame(target.Width, target.Height)
			fx.Init(target, 1)
			fx.Step(0, f)
			for range 200 {
				if strings.TrimSpace(f.PlainString()) != "" {
					break
				}
				fx.Step(wipeTick, f)
			}
			if got := f.PlainString(); got != tt.first {
				t.Fatalf("first revealed frame = %q, want %q", got, tt.first)
			}
			for range 400 {
				if _, done := fx.Step(wipeTick, f); done {
					break
				}
			}
			if got := f.PlainString(); got != "ab\ncd" {
				t.Fatalf("final frame = %q, want %q", got, "ab\ncd")
			}
		})
	}
}

func TestWipeGradient(t *testing.T) {
	// Wipe's final gradient is vertical: the top row is the final stop and the
	// bottom row the first stop.
	fx := effects.Wipe(
		effects.WithWipeDuration(time.Second),
		effects.WithWipeGradient(tarang.NewGradient(
			tarang.RGB(255, 0, 0),
			tarang.RGB(0, 0, 255),
		)),
	)
	target := tarang.ParseTarget("a\nb", 0, 0)
	f := tarang.NewFrame(target.Width, target.Height)
	fx.Init(target, 1)
	fx.Step(time.Second, f)

	if got := f.At(0, 0).Style.FG; got != tarang.RGB(0, 0, 255) {
		t.Fatalf("top row color = %v, want blue", got)
	}
	if got := f.At(0, 1).Style.FG; got != tarang.RGB(255, 0, 0) {
		t.Fatalf("bottom row color = %v, want red", got)
	}
}

func TestWipeEaseChangesSchedule(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)
	framesUntilVisible := func(fx tarang.Effect) int {
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		fx.Step(0, f)
		for n := 1; ; n++ {
			if strings.TrimSpace(f.PlainString()) != "" {
				return n
			}
			fx.Step(wipeTick, f)
		}
	}

	def := framesUntilVisible(effects.Wipe(effects.WithWipeGradient(tarang.Gradient{})))
	linear := framesUntilVisible(effects.Wipe(
		effects.WithWipeEase(ease.Linear),
		effects.WithWipeGradient(tarang.Gradient{}),
	))
	if linear >= def {
		t.Fatalf("linear reveal = %d ticks, in-out-circ = %d; want linear earlier", linear, def)
	}
}

func TestWipeEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Wipe()
		f := tarang.NewFrame(0, 0)
		fx.Init(tarang.ParseTarget("", 0, 0), 1)
		if ch, dn := fx.Step(0, f); !ch || !dn {
			t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
		}
		if ch, dn := fx.Step(0, f); ch || !dn {
			t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
		}
	})

	t.Run("single glyph", func(t *testing.T) {
		p := tarang.New("x", effects.Wipe(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "x" {
			t.Fatalf("final view = %q, want %q", got, "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中", effects.Wipe(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "中" {
			t.Fatalf("final view = %q, want %q", got, "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit", effects.Wipe(),
			tarang.WithSize(1, 1), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "a" {
			t.Fatalf("final view = %q, want %q", got, "a")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		base := wipeViews(t, effects.Wipe(), 30)
		nilEase := wipeViews(t, effects.Wipe(effects.WithWipeEase(nil)), 30)
		for i := range base {
			if base[i] != nilEase[i] {
				t.Fatalf("frame %d = %q, want default %q", i, nilEase[i], base[i])
			}
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab", effects.Wipe(effects.WithWipeGradient(tarang.Gradient{})))
		driveToDone(t, p)
		if got := p.View(); got != "ab" {
			t.Fatalf("final view = %q, want %q", got, "ab")
		}
		if strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatalf("unstyled final frame contains color: %q", p.View())
		}
	})

	t.Run("reset and determinism", func(t *testing.T) {
		newPlayer := func() *tarang.Player {
			return tarang.New("amit", effects.Wipe(), tarang.WithSeed(7), tarang.WithColorProfile(tarang.ProfileNone))
		}
		p := newPlayer()
		p.Advance(20 * wipeTick)
		mid := p.View()
		p.Reset()
		p.Advance(20 * wipeTick)
		if got := p.View(); got != mid {
			t.Fatalf("view after Reset = %q, want %q", got, mid)
		}
		if other := newPlayer(); func() string { other.Advance(20 * wipeTick); return other.View() }() != mid {
			t.Fatal("same-seed players diverged")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		p := tarang.New("ab", effects.Wipe(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		before := p.View()
		for _, dt := range []time.Duration{wipeTick, 0, -wipeTick, time.Hour} {
			if p.Advance(dt) {
				t.Fatalf("Advance(%v) after Done reported a change", dt)
			}
		}
		if got := p.View(); got != before {
			t.Fatalf("post-done view = %q, want %q", got, before)
		}
	})
}

func TestWipeZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Wipe())
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Wipe allocs = %v, want 0", allocs)
	}
}

func benchmarkWipe(b *testing.B, width, height int) {
	b.Helper()
	line := strings.Repeat("x", width)
	text := strings.Repeat(line+"\n", height-1) + line
	p := tarang.New(text, effects.Wipe(), tarang.WithSize(width, height))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func BenchmarkWipe80x24(b *testing.B) {
	benchmarkWipe(b, 80, 24)
}

func BenchmarkWipe200x60(b *testing.B) {
	benchmarkWipe(b, 200, 60)
}
