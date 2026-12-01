package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

// sliceTick advances exactly one authentic 60 FPS frame.
const sliceTick = time.Second/60 + time.Nanosecond

func sliceTicks(t *testing.T, text string, fx tarang.Effect) int {
	t.Helper()
	p := tarang.New(text, fx, tarang.WithColorProfile(tarang.ProfileNone))
	ticks := 1
	for !p.Done() && ticks < 2000 {
		p.Advance(sliceTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 2000 native ticks")
	}
	return ticks
}

func sliceViews(t *testing.T, text string, fx tarang.Effect, n int) []string {
	t.Helper()
	p := tarang.New(text, fx, tarang.WithColorProfile(tarang.ProfileNone))
	views := make([]string, 0, n)
	views = append(views, p.View())
	for len(views) < n && !p.Done() {
		p.Advance(sliceTick)
		views = append(views, p.View())
	}
	return views
}

func TestSliceNativeDefaults(t *testing.T) {
	t.Run("authentic tick counts", func(t *testing.T) {
		// A single row left half travels 2 cells at 0.25 cells per frame
		// (terminal row scale 2): 2*2/0.25 = 8 frames.
		if got := sliceTicks(t, "amit", effects.Slice()); got != 8 {
			t.Fatalf("native ticks for amit = %d, want 8", got)
		}
		if got := sliceTicks(t, "ab\ncd", effects.Slice()); got != 16 {
			t.Fatalf("native ticks for 2 rows = %d, want 16", got)
		}
	})

	t.Run("duration zero matches default", func(t *testing.T) {
		base := sliceViews(t, "ab\ncd", effects.Slice(), 16)
		zero := sliceViews(t, "ab\ncd", effects.Slice(effects.WithSliceDuration(0)), 16)
		if len(base) != len(zero) {
			t.Fatalf("frame counts differ: %d vs %d", len(base), len(zero))
		}
		for i := range base {
			if base[i] != zero[i] {
				t.Fatalf("frame %d differs: %q vs %q", i, base[i], zero[i])
			}
		}
	})

	t.Run("default is vertical", func(t *testing.T) {
		base := sliceViews(t, "ab\ncd", effects.Slice(), 16)
		vertical := sliceViews(t, "ab\ncd", effects.Slice(effects.WithSliceDirection(effects.TopToBottom)), 16)
		for i := range base {
			if base[i] != vertical[i] {
				t.Fatalf("frame %d = %q, want default %q", i, vertical[i], base[i])
			}
		}
	})

	t.Run("final frame", func(t *testing.T) {
		p := tarang.New("amit", effects.Slice())
		driveToDone(t, p)
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("final plain = %q, want %q", got, "amit")
		}
		checkWideCellInvariant(t, p.Frame())
	})
}

func TestSliceDurationScaling(t *testing.T) {
	t.Run("finishes at the requested duration", func(t *testing.T) {
		fx := effects.Slice(
			effects.WithSliceDuration(100*time.Millisecond),
			effects.WithSliceGradient(tarang.Gradient{}),
		)
		target := tarang.ParseTarget("ab\ncd", 0, 0)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		if _, dn := fx.Step(100*time.Millisecond-time.Nanosecond, f); dn {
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
		fx := effects.Slice(
			effects.WithSliceDuration(10*time.Millisecond),
			effects.WithSliceGradient(tarang.Gradient{}),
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

func TestSliceDirectionOrder(t *testing.T) {
	tests := []struct {
		name  string
		dir   effects.Direction
		first string
	}{
		// Horizontal: bottom rows enter from the left, top rows from the right.
		{"left to right", effects.LeftToRight, " b\n  "},
		{"right to left", effects.RightToLeft, "  \n d"},
		// Vertical: left columns enter from above, right columns from below.
		{"top to bottom", effects.TopToBottom, "a \n  "},
		{"bottom to top", effects.BottomToTop, " b\n  "},
		// Diagonal pairs interleave from the bottom-left and top-right.
		{"diagonal", effects.Diagonal, "ab\n  "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tarang.New("ab\ncd",
				effects.Slice(
					effects.WithSliceDirection(tt.dir),
					effects.WithSliceGradient(tarang.Gradient{}),
				),
				tarang.WithColorProfile(tarang.ProfileNone),
			)
			for range 400 {
				if strings.TrimSpace(p.View()) != "" {
					break
				}
				p.Advance(sliceTick)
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

func TestSliceComplementaryDirections(t *testing.T) {
	text := "abc\ndef\nghi"
	pairs := [][2]effects.Direction{
		{effects.LeftToRight, effects.RightToLeft},
		{effects.TopToBottom, effects.BottomToTop},
	}
	for _, pair := range pairs {
		a := sliceViews(t, text, effects.Slice(effects.WithSliceDirection(pair[0]), effects.WithSliceGradient(tarang.Gradient{})), 20)
		b := sliceViews(t, text, effects.Slice(effects.WithSliceDirection(pair[1]), effects.WithSliceGradient(tarang.Gradient{})), 20)
		same := true
		for i := range a {
			if a[i] != b[i] {
				same = false
				break
			}
		}
		if same {
			t.Fatalf("%v and %v produced identical frames", pair[0], pair[1])
		}
	}
}

func TestSliceGradient(t *testing.T) {
	// Slice's final gradient is diagonal: the top-left is the final stop and
	// the bottom-right the first stop.
	fx := effects.Slice(
		effects.WithSliceDuration(time.Second),
		effects.WithSliceGradient(tarang.NewGradient(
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

func TestSliceEaseChangesMotion(t *testing.T) {
	text := "ab\ncd"
	def := sliceViews(t, text, effects.Slice(effects.WithSliceGradient(tarang.Gradient{})), 16)
	linear := sliceViews(t, text, effects.Slice(
		effects.WithSliceEase(ease.Linear),
		effects.WithSliceGradient(tarang.Gradient{}),
	), 16)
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
		t.Fatal("linear and in-out-expo produced identical frame sequences")
	}
}

func TestSliceEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Slice()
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
		p := tarang.New("x", effects.Slice(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "x" {
			t.Fatalf("final view = %q, want %q", got, "x")
		}
	})

	t.Run("wide glyphs", func(t *testing.T) {
		const text = "你👨‍👩‍👧‍👦"
		p := tarang.New(text, effects.Slice(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)

		want := tarang.New(text, nil).Frame().PlainString()
		if got := p.Frame().PlainString(); got != want {
			t.Fatalf("final plain = %q, want %q", got, want)
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit", effects.Slice(),
			tarang.WithSize(1, 1), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		if got := p.View(); got != "a" {
			t.Fatalf("final view = %q, want %q", got, "a")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		base := sliceViews(t, "ab\ncd", effects.Slice(), 16)
		nilEase := sliceViews(t, "ab\ncd", effects.Slice(effects.WithSliceEase(nil)), 16)
		for i := range base {
			if base[i] != nilEase[i] {
				t.Fatalf("frame %d = %q, want default %q", i, nilEase[i], base[i])
			}
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab", effects.Slice(effects.WithSliceGradient(tarang.Gradient{})))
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
			return tarang.New("amit", effects.Slice(), tarang.WithSeed(5), tarang.WithColorProfile(tarang.ProfileNone))
		}
		p := newPlayer()
		p.Advance(3 * sliceTick)
		mid := p.View()
		p.Reset()
		p.Advance(3 * sliceTick)
		if got := p.View(); got != mid {
			t.Fatalf("view after Reset = %q, want %q", got, mid)
		}
		other := newPlayer()
		other.Advance(3 * sliceTick)
		if got := other.View(); got != mid {
			t.Fatalf("same-seed view = %q, want %q", got, mid)
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		p := tarang.New("ab", effects.Slice(), tarang.WithColorProfile(tarang.ProfileNone))
		driveToDone(t, p)
		before := p.View()
		for _, dt := range []time.Duration{sliceTick, 0, -sliceTick, time.Hour} {
			if p.Advance(dt) {
				t.Fatalf("Advance(%v) after Done reported a change", dt)
			}
		}
		if got := p.View(); got != before {
			t.Fatalf("post-done view = %q, want %q", got, before)
		}
	})
}

func TestSliceZeroAlloc(t *testing.T) {
	cases := []struct {
		name string
		fx   tarang.Effect
	}{
		{"vertical", effects.Slice()},
		{"horizontal fills", effects.Slice(effects.WithSliceDirection(effects.LeftToRight))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := tarang.New("amit", tc.fx)
			buf := make([]byte, 0, 1<<20)
			allocs := testing.AllocsPerRun(50, func() {
				p.Reset()
				p.Advance(33 * time.Millisecond)
				buf = p.AppendANSI(buf[:0])
			})
			if allocs != 0 {
				t.Fatalf("Slice allocs = %v, want 0", allocs)
			}
		})
	}
}

func benchmarkSlice(b *testing.B, width, height int) {
	b.Helper()
	line := strings.Repeat("x", width)
	text := strings.Repeat(line+"\n", height-1) + line
	p := tarang.New(text, effects.Slice(), tarang.WithSize(width, height))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func BenchmarkSlice80x24(b *testing.B) {
	benchmarkSlice(b, 80, 24)
}

func BenchmarkSlice200x60(b *testing.B) {
	benchmarkSlice(b, 200, 60)
}
