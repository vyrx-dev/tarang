package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

// slideTick advances exactly one authentic 60 FPS frame.
const slideTick = time.Second/60 + time.Nanosecond

func slideTicks(t *testing.T, text string, fx tarang.Effect) int {
	t.Helper()
	p := tarang.New(text, fx, tarang.WithColorProfile(tarang.ProfileNone))
	ticks := 1
	for !p.Done() && ticks < 2000 {
		p.Advance(slideTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 2000 native ticks")
	}
	return ticks
}

func slideViews(t *testing.T, text string, fx tarang.Effect, n int) []string {
	t.Helper()
	p := tarang.New(text, fx, tarang.WithColorProfile(tarang.ProfileNone))
	views := make([]string, 0, n)
	views = append(views, p.View())
	for len(views) < n && !p.Done() {
		p.Advance(slideTick)
		views = append(views, p.View())
	}
	return views
}

func TestSlideNativeDefaults(t *testing.T) {
	t.Run("authentic tick counts", func(t *testing.T) {
		// One row group starts on frame 3 and reveals one glyph per frame;
		// every glyph then plays an 11-frame gradient for 6 frames each.
		if got := slideTicks(t, "amit", effects.Slide()); got != 71 {
			t.Fatalf("native ticks for amit = %d, want 71", got)
		}
		if got := slideTicks(t, "ab\ncd", effects.Slide()); got != 72 {
			t.Fatalf("native ticks for 2 rows = %d, want 72", got)
		}
	})

	t.Run("duration zero matches default", func(t *testing.T) {
		base := slideViews(t, "ab\ncd", effects.Slide(), 40)
		zero := slideViews(t, "ab\ncd", effects.Slide(effects.WithSlideDuration(0)), 40)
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
		p := tarang.New("amit", effects.Slide())
		driveToDone(t, p)
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("final plain = %q, want %q", got, "amit")
		}
		checkWideCellInvariant(t, p.Frame())
	})
}

func TestSlideDurationScaling(t *testing.T) {
	t.Run("finishes at the requested duration", func(t *testing.T) {
		fx := effects.Slide(
			effects.WithSlideDuration(300*time.Millisecond),
			effects.WithSlideGradient(tarang.Gradient{}),
		)
		target := tarang.ParseTarget("ab\ncd", 0, 0)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		if _, dn := fx.Step(300*time.Millisecond-time.Nanosecond, f); dn {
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
		fx := effects.Slide(
			effects.WithSlideDuration(10*time.Millisecond),
			effects.WithSlideGradient(tarang.Gradient{}),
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

func TestSlideDirectionOrder(t *testing.T) {
	tests := []struct {
		name  string
		dir   effects.Direction
		first string
	}{
		// Rows start at the top; the first row reveals from the left edge.
		{"left to right", effects.LeftToRight, "b \n  "},
		{"right to left", effects.RightToLeft, " a\n  "},
		// Columns start at the left; top rows enter from above.
		{"top to bottom", effects.TopToBottom, "a \n  "},
		{"bottom to top", effects.BottomToTop, "  \nc "},
		// Diagonals enter from the bottom-left.
		{"diagonal", effects.Diagonal, "a \n  "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tarang.New("ab\ncd",
				effects.Slide(
					effects.WithSlideDirection(tt.dir),
					effects.WithSlideGradient(tarang.Gradient{}),
				),
				tarang.WithColorProfile(tarang.ProfileNone),
			)
			for range 400 {
				if strings.TrimSpace(p.View()) != "" {
					break
				}
				p.Advance(slideTick)
			}
			if got := p.View(); got != tt.first {
				t.Fatalf("first visible frame = %q, want %q", got, tt.first)
			}
			driveToDone(t, p)
			if got := p.View(); got != "ab\ncd" {
				t.Fatalf("final view = %q, want %q", got, "ab\ncd")
			}
		})
	}
}

func TestSlideGradient(t *testing.T) {
	// Slide's final gradient is vertical: the top row is the final stop and the
	// bottom row the first stop.
	fx := effects.Slide(
		effects.WithSlideDuration(time.Second),
		effects.WithSlideGradient(tarang.NewGradient(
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

func TestSlideStagger(t *testing.T) {
	// The TTE default gap is two frames; zero frames compresses the schedule
	// and six frames (100ms) stretches it.
	gap0 := slideTicks(t, "ab\ncd", effects.Slide(effects.WithSlideStagger(0)))
	def := slideTicks(t, "ab\ncd", effects.Slide())
	gap6 := slideTicks(t, "ab\ncd", effects.Slide(effects.WithSlideStagger(100*time.Millisecond)))
	if neg := slideTicks(t, "ab\ncd", effects.Slide(effects.WithSlideStagger(-time.Second))); neg != def {
		t.Fatalf("negative stagger ticks = %d, want default %d", neg, def)
	}

	if gap0 >= def || def >= gap6 {
		t.Fatalf("tick counts gap0=%d default=%d gap6=%d, want increasing", gap0, def, gap6)
	}
	if gap0 != 68 {
		t.Fatalf("gap0 ticks = %d, want 68", gap0)
	}
	if gap6 != 80 {
		t.Fatalf("gap6 ticks = %d, want 80", gap6)
	}
}

func TestSlideEaseChangesMotion(t *testing.T) {
	text := "abcdefghij"
	def := slideViews(t, text, effects.Slide(effects.WithSlideGradient(tarang.Gradient{})), 20)
	linear := slideViews(t, text, effects.Slide(
		effects.WithSlideEase(ease.Linear),
		effects.WithSlideGradient(tarang.Gradient{}),
	), 20)
	same := len(def) == len(linear)
	if same {
		for i := range def {
			if def[i] != linear[i] {
				same = false
				break
			}
		}
	}
	if same {
		t.Fatal("linear and in-out-quad produced identical frame sequences")
	}
}

func TestSlideEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Slide()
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
		p := tarang.New("x", effects.Slide(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "x" {
			t.Fatalf("final view = %q, want %q", got, "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中", effects.Slide(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "中" {
			t.Fatalf("final view = %q, want %q", got, "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit", effects.Slide(),
			tarang.WithSize(1, 1), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "a" {
			t.Fatalf("final view = %q, want %q", got, "a")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		base := slideViews(t, "ab\ncd", effects.Slide(), 30)
		nilEase := slideViews(t, "ab\ncd", effects.Slide(effects.WithSlideEase(nil)), 30)
		for i := range base {
			if base[i] != nilEase[i] {
				t.Fatalf("frame %d = %q, want default %q", i, nilEase[i], base[i])
			}
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab", effects.Slide(effects.WithSlideGradient(tarang.Gradient{})))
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
			return tarang.New("amit", effects.Slide(), tarang.WithSeed(7), tarang.WithColorProfile(tarang.ProfileNone))
		}
		p := newPlayer()
		p.Advance(12 * slideTick)
		mid := p.View()
		p.Reset()
		p.Advance(12 * slideTick)
		if got := p.View(); got != mid {
			t.Fatalf("view after Reset = %q, want %q", got, mid)
		}
		other := newPlayer()
		other.Advance(12 * slideTick)
		if got := other.View(); got != mid {
			t.Fatalf("same-seed view = %q, want %q", got, mid)
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		p := tarang.New("ab", effects.Slide(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		before := p.View()
		for _, dt := range []time.Duration{slideTick, 0, -slideTick, time.Hour} {
			if p.Advance(dt) {
				t.Fatalf("Advance(%v) after Done reported a change", dt)
			}
		}
		if got := p.View(); got != before {
			t.Fatalf("post-done view = %q, want %q", got, before)
		}
	})
}

func TestSlideZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Slide())
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Slide allocs = %v, want 0", allocs)
	}
}

func benchmarkSlide(b *testing.B, width, height int) {
	b.Helper()
	line := strings.Repeat("x", width)
	text := strings.Repeat(line+"\n", height-1) + line
	p := tarang.New(text, effects.Slide(), tarang.WithSize(width, height))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func BenchmarkSlide80x24(b *testing.B) {
	benchmarkSlide(b, 80, 24)
}

func BenchmarkSlide200x60(b *testing.B) {
	benchmarkSlide(b, 200, 60)
}
