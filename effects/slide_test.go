package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSlideSettlementAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Slide(
			effects.WithSlideDuration(400*time.Millisecond),
			effects.WithSlideDirection(effects.LeftToRight),
			effects.WithSlideEase(ease.Linear),
			effects.WithSlideGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	if got := p.View(); got != "    " {
		t.Fatalf("t=0 slide = %q, want %q", got, "    ")
	}
	p.Advance(100 * time.Millisecond)
	p.Advance(100 * time.Millisecond) // p=0.5 -> glyphs at x=2,3 -> "it  "
	if got := p.View(); got != "it  " {
		t.Fatalf("t=200ms slide = %q, want %q", got, "it  ")
	}
	p.Advance(100 * time.Millisecond)
	p.Advance(100 * time.Millisecond)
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
		t.Fatalf("Slide allocs = %v, want 0", allocs)
	}
}

func TestSlideGoldenANSI(t *testing.T) {
	p := tarang.New("ab",
		effects.Slide(
			effects.WithSlideDuration(100*time.Millisecond),
			effects.WithSlideEase(ease.Linear),
			effects.WithSlideGradient(tarang.NewGradient(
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
			want: "  ",
		},
		{
			name: "half",
			want: "\x1b[38;2;0;0;255mb\x1b[0m ",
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

func TestSlideDirections(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)
	tests := []struct {
		name string
		dir  effects.Direction
	}{
		{"left to right", effects.LeftToRight},
		{"right to left", effects.RightToLeft},
		{"top to bottom", effects.TopToBottom},
		{"bottom to top", effects.BottomToTop},
		{"diagonal", effects.Diagonal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := effects.Slide(
				effects.WithSlideDuration(100*time.Millisecond),
				effects.WithSlideDirection(tt.dir),
				effects.WithSlideEase(ease.Linear),
				effects.WithSlideGradient(tarang.Gradient{}),
			)
			f := tarang.NewFrame(target.Width, target.Height)
			fx.Init(target, 1)
			fx.Step(0, f)
			if got := f.PlainString(); got != "  \n  " {
				t.Fatalf("start = %q, want off-frame start", got)
			}
			if _, dn := fx.Step(200*time.Millisecond, f); !dn {
				t.Fatal("did not finish within the staggered total duration")
			}
			if got := f.PlainString(); got != "ab\ncd" {
				t.Fatalf("done = %q, want %q", got, "ab\ncd")
			}
		})
	}
}

func TestSlideStagger(t *testing.T) {
	p := tarang.New("ab\ncd",
		effects.Slide(
			effects.WithSlideDuration(100*time.Millisecond),
			effects.WithSlideEase(ease.Linear),
			effects.WithSlideStagger(100*time.Millisecond),
			effects.WithSlideGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	if got := p.View(); got != "  \n  " {
		t.Fatalf("t=0 view = %q, want off-frame start", got)
	}
	p.Advance(100 * time.Millisecond)
	if got := p.View(); got != "ab\n  " {
		t.Fatalf("t=100ms view = %q, want %q", got, "ab\n  ")
	}
	p.Advance(100 * time.Millisecond)
	if !p.Done() || p.View() != "ab\ncd" {
		t.Fatalf("done=%v view=%q", p.Done(), p.View())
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
		p := tarang.New("x",
			effects.Slide(
				effects.WithSlideDuration(100*time.Millisecond),
				effects.WithSlideEase(ease.Linear),
				effects.WithSlideGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != " " {
			t.Fatalf("t=0 view = %q, want off-frame start", got)
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Slide(
				effects.WithSlideDuration(100*time.Millisecond),
				effects.WithSlideEase(ease.Linear),
				effects.WithSlideGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "  " {
			t.Fatalf("t=0 view = %q, want off-frame start", got)
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Slide(
				effects.WithSlideDuration(100*time.Millisecond),
				effects.WithSlideEase(ease.Linear),
				effects.WithSlideGradient(tarang.Gradient{}),
			),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != " " {
			t.Fatalf("t=0 view = %q, want off-frame start", got)
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Slide(
			effects.WithSlideDuration(0),
			effects.WithSlideGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(899*time.Millisecond, f); dn {
			t.Fatal("finished before the 900ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 900ms default duration")
		}
	})

	t.Run("negative stagger keeps default", func(t *testing.T) {
		fx := effects.Slide(
			effects.WithSlideDuration(100*time.Millisecond),
			effects.WithSlideStagger(-time.Second),
			effects.WithSlideGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 2)
		fx.Init(tarang.ParseTarget("ab\ncd", 2, 2), 1)
		if _, dn := fx.Step(139*time.Millisecond, f); dn {
			t.Fatal("finished before the default 40ms row stagger elapsed")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at 40ms stagger plus 100ms duration")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		fx := effects.Slide(
			effects.WithSlideDuration(100*time.Millisecond),
			effects.WithSlideEase(nil),
			effects.WithSlideGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != "  " {
			t.Fatalf("t=0 frame = %q, want off-frame start", got)
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Slide(
				effects.WithSlideDuration(100*time.Millisecond),
				effects.WithSlideEase(ease.Linear),
				effects.WithSlideGradient(tarang.Gradient{}),
			),
		)
		if got := p.View(); got != "  " {
			t.Fatalf("t=0 view = %q, want off-frame start", got)
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Slide(
			effects.WithSlideDuration(100*time.Millisecond),
			effects.WithSlideEase(ease.Linear),
			effects.WithSlideGradient(tarang.Gradient{}),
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
