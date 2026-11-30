package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestTypewriterProgressionAndCompletion(t *testing.T) {
	p := tarang.New("amit",
		effects.Typewriter(
			effects.WithTypewriterDuration(400*time.Millisecond),
			effects.WithTypewriterCursor('_'),
			effects.WithTypewriterGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
		// Keep the 200ms step below from being clamped by the default 100ms cap.
		tarang.WithMaxStep(200*time.Millisecond),
	)
	if got := p.View(); got != "_   " {
		t.Fatalf("t=0 view = %q, want %q", got, "_   ")
	}
	p.Advance(100 * time.Millisecond)
	if got := p.View(); got != "a_  " {
		t.Fatalf("t=100ms view = %q, want %q", got, "a_  ")
	}
	p.Advance(100 * time.Millisecond)
	if got := p.View(); got != "am_ " {
		t.Fatalf("t=200ms view = %q, want %q", got, "am_ ")
	}
	p.Advance(200 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "amit")
	}
	p.Reset()
	if p.Done() || p.View() != "_   " {
		t.Fatalf("after Reset: done=%v view=%q", p.Done(), p.View())
	}
}

func TestTypewriterGoldenANSI(t *testing.T) {
	p := tarang.New("ab",
		effects.Typewriter(
			effects.WithTypewriterDuration(100*time.Millisecond),
			effects.WithTypewriterCursor('_'),
			effects.WithTypewriterGradient(tarang.NewGradient(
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
			want: "\x1b[38;2;255;0;0m_\x1b[0m ",
		},
		{
			name: "half",
			want: "\x1b[38;2;255;0;0ma\x1b[38;2;0;0;255m_\x1b[0m",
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

func TestTypewriterZeroAlloc(t *testing.T) {
	p := tarang.New("amit\ntarang animation", effects.Typewriter())
	buf := make([]byte, 0, 4096)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Typewriter step+render allocs = %v, want 0", allocs)
	}
}

func TestTypewriterDefaults(t *testing.T) {
	p := tarang.New("amit", effects.Typewriter())
	if got := p.View(); got != "\x1b[38;2;56;189;248m▌\x1b[0m   " {
		t.Fatalf("default start view = %q", got)
	}
	if !strings.Contains(p.View(), "▌") {
		t.Fatal("default cursor rune missing")
	}
}

func TestTypewriterEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Typewriter()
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
			effects.Typewriter(
				effects.WithTypewriterDuration(100*time.Millisecond),
				effects.WithTypewriterCursor('_'),
				effects.WithTypewriterGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "_" {
			t.Fatalf("t=0 view = %q, want %q", got, "_")
		}
		p.Advance(50 * time.Millisecond)
		if got := p.View(); got != "_" {
			t.Fatalf("t=50ms view = %q, want %q", got, "_")
		}
		p.Advance(50 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Typewriter(
				effects.WithTypewriterDuration(100*time.Millisecond),
				effects.WithTypewriterCursor('_'),
				effects.WithTypewriterGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "_ " {
			t.Fatalf("t=0 view = %q, want %q", got, "_ ")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Typewriter(
				effects.WithTypewriterDuration(50*time.Millisecond),
				effects.WithTypewriterCursor('_'),
				effects.WithTypewriterGradient(tarang.Gradient{}),
			),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "_" {
			t.Fatalf("t=0 view = %q, want %q", got, "_")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("cursor disabled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Typewriter(
				effects.WithTypewriterDuration(100*time.Millisecond),
				effects.WithTypewriterCursor(0),
				effects.WithTypewriterGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "  " {
			t.Fatalf("t=0 view = %q, want %q", got, "  ")
		}
		p.Advance(50 * time.Millisecond)
		if got := p.View(); got != "a " {
			t.Fatalf("t=50ms view = %q, want %q", got, "a ")
		}
		p.Advance(50 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})

	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Typewriter(
			effects.WithTypewriterDuration(0),
			effects.WithTypewriterCursor(0),
			effects.WithTypewriterGradient(tarang.Gradient{}),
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

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Typewriter(
				effects.WithTypewriterDuration(100*time.Millisecond),
				effects.WithTypewriterCursor('_'),
				effects.WithTypewriterGradient(tarang.Gradient{}),
			),
		)
		if got := p.View(); got != "_ " {
			t.Fatalf("t=0 view = %q, want %q", got, "_ ")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Typewriter(
			effects.WithTypewriterDuration(100*time.Millisecond),
			effects.WithTypewriterCursor('_'),
			effects.WithTypewriterGradient(tarang.Gradient{}),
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

func benchmarkTypewriter(b *testing.B, width, height int) {
	b.Helper()
	line := strings.Repeat("x", width)
	text := strings.Repeat(line+"\n", height-1) + line
	p := tarang.New(text, effects.Typewriter(), tarang.WithSize(width, height))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func BenchmarkTypewriter80x24(b *testing.B) {
	benchmarkTypewriter(b, 80, 24)
}

func BenchmarkTypewriter200x60(b *testing.B) {
	benchmarkTypewriter(b, 200, 60)
}
