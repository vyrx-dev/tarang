package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestWipeLeftToRightAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Wipe(
			effects.WithWipeDuration(400*time.Millisecond),
			effects.WithWipeDirection(effects.LeftToRight),
			effects.WithWipeEase(ease.Linear),
			effects.WithWipeGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
		// Keep the 200ms steps below from being clamped by the default 100ms cap.
		tarang.WithMaxStep(200*time.Millisecond),
	)
	if got := p.View(); got != "a   " {
		t.Fatalf("t=0 wipe = %q, want %q", got, "a   ")
	}
	p.Advance(200 * time.Millisecond) // p=0.5 -> norms 0, 0.333 <= 0.5 -> "am  "
	if got := p.View(); got != "am  " {
		t.Fatalf("t=200ms wipe = %q, want %q", got, "am  ")
	}
	p.Advance(200 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q", p.Done(), p.View())
	}
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Wipe allocs = %v, want 0", allocs)
	}
}

func TestWipeGoldenANSI(t *testing.T) {
	p := tarang.New("ab",
		effects.Wipe(
			effects.WithWipeDuration(100*time.Millisecond),
			effects.WithWipeEase(ease.Linear),
			effects.WithWipeGradient(tarang.NewGradient(
				tarang.RGB(255, 0, 0),
				tarang.RGB(0, 0, 255),
			)),
		),
	)

	steps := []struct {
		name string
		want string
	}{
		{
			name: "start",
			want: "\x1b[38;2;255;255;255ma\x1b[0m ",
		},
		{
			name: "half",
			want: "\x1b[38;2;255;0;0ma\x1b[0m ",
		},
		{
			name: "done",
			want: "\x1b[38;2;255;0;0ma\x1b[38;2;0;0;255mb\x1b[0m",
		},
	}

	if got := p.View(); got != steps[0].want {
		t.Fatalf("%s view = %q, want %q", steps[0].name, got, steps[0].want)
	}
	for i := 1; i < len(steps); i++ {
		p.Advance(50 * time.Millisecond)
		if got := p.View(); got != steps[i].want {
			t.Fatalf("%s view = %q, want %q", steps[i].name, got, steps[i].want)
		}
	}
	if !p.Done() {
		t.Fatal("expected Done after the final step")
	}
}

func TestWipeDirections(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)
	tests := []struct {
		name  string
		dir   effects.Direction
		start string
		done  string
	}{
		{"left to right", effects.LeftToRight, "a \nc ", "ab\ncd"},
		{"right to left", effects.RightToLeft, " b\n d", "ab\ncd"},
		{"top to bottom", effects.TopToBottom, "ab\n  ", "ab\ncd"},
		{"bottom to top", effects.BottomToTop, "  \ncd", "ab\ncd"},
		{"diagonal", effects.Diagonal, "a \n  ", "ab\ncd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := effects.Wipe(
				effects.WithWipeDuration(100*time.Millisecond),
				effects.WithWipeDirection(tt.dir),
				effects.WithWipeEase(ease.Linear),
				effects.WithWipeGradient(tarang.Gradient{}),
			)
			f := tarang.NewFrame(target.Width, target.Height)
			fx.Init(target, 1)
			fx.Step(0, f)
			if got := f.PlainString(); got != tt.start {
				t.Fatalf("start = %q, want %q", got, tt.start)
			}
			if _, dn := fx.Step(100*time.Millisecond, f); !dn {
				t.Fatal("did not finish at the configured duration")
			}
			if got := f.PlainString(); got != tt.done {
				t.Fatalf("done = %q, want %q", got, tt.done)
			}
		})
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
		p := tarang.New("x",
			effects.Wipe(
				effects.WithWipeDuration(100*time.Millisecond),
				effects.WithWipeEase(ease.Linear),
				effects.WithWipeGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "x" {
			t.Fatalf("t=0 view = %q, want %q", got, "x")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Wipe(
				effects.WithWipeDuration(100*time.Millisecond),
				effects.WithWipeEase(ease.Linear),
				effects.WithWipeGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "中" {
			t.Fatalf("t=0 view = %q, want %q", got, "中")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Wipe(
				effects.WithWipeDuration(100*time.Millisecond),
				effects.WithWipeEase(ease.Linear),
				effects.WithWipeGradient(tarang.Gradient{}),
			),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "a" {
			t.Fatalf("t=0 view = %q, want %q", got, "a")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Wipe(
			effects.WithWipeDuration(0),
			effects.WithWipeGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(799*time.Millisecond, f); dn {
			t.Fatal("finished before the 800ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 800ms default duration")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		fx := effects.Wipe(
			effects.WithWipeDuration(100*time.Millisecond),
			effects.WithWipeEase(nil),
			effects.WithWipeGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != "a " {
			t.Fatalf("t=0 frame = %q, want %q", got, "a ")
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Wipe(
				effects.WithWipeDuration(100*time.Millisecond),
				effects.WithWipeEase(ease.Linear),
				effects.WithWipeGradient(tarang.Gradient{}),
			),
		)
		if got := p.View(); got != "a " {
			t.Fatalf("t=0 view = %q, want %q", got, "a ")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Wipe(
			effects.WithWipeDuration(100*time.Millisecond),
			effects.WithWipeEase(ease.Linear),
			effects.WithWipeGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		fx.Step(100*time.Millisecond, f)
		if _, dn := fx.Step(time.Second, f); !dn {
			t.Fatal("post-done step must stay done")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("post-done frame = %q, want %q", got, "ab")
		}
	})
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
