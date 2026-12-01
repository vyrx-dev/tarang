package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestWavesCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Waves(effects.WithWavesDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(200*time.Millisecond),
	)
	p.Advance(200 * time.Millisecond)
	mid := p.View()
	if mid == "amit" || mid == "    " {
		t.Fatalf("expected active wave symbols at midpoint, got %q", mid)
	}
	p.Advance(200 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "amit")
	}
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Waves allocs = %v, want 0", allocs)
	}
}

func TestWavesGoldenANSI(t *testing.T) {
	p := tarang.New("x",
		effects.Waves(
			effects.WithWavesDuration(1450*time.Millisecond),
			effects.WithWavesCount(2),
			effects.WithWavesWaveGradient(tarang.NewGradient(tarang.RGB(10, 20, 30))),
			effects.WithWavesGradient(tarang.Gradient{}),
		),
		tarang.WithMaxStep(2*time.Second),
	)
	if got, want := p.View(), "\x1b[38;2;10;20;30m▁\x1b[0m"; got != want {
		t.Fatalf("start view = %q, want %q", got, want)
	}

	// Mid-wave displays a block symbol colored with the single-stop wave gradient.
	p.Advance(200 * time.Millisecond)
	mid := p.View()
	if !strings.HasPrefix(mid, "\x1b[38;2;10;20;30m") || !strings.HasSuffix(mid, "\x1b[0m") || strings.Contains(mid, "x") {
		t.Fatalf("mid-wave view = %q, want styled wave symbol", mid)
	}

	p.Advance(1250 * time.Millisecond)
	if !p.Done() || p.View() != "x" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
	}
}

func TestWavesDefaults(t *testing.T) {
	p := tarang.New("amit", effects.Waves(), tarang.WithColorProfile(tarang.ProfileNone))
	// Tick 0 activates the center ring ("mi") while outer glyphs remain blank.
	if got := p.View(); got != " ▁▁ " {
		t.Fatalf("start view = %q, want %q", got, " ▁▁ ")
	}
	for range 120 {
		if p.Done() {
			break
		}
		p.Advance(100 * time.Millisecond)
	}
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "amit")
	}
}

func TestWavesCircleRipple(t *testing.T) {
	p := tarang.New("abcde\nfghij\nklmno",
		effects.Waves(),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	// At tick 0 only the center cell ('h' at (2,1)) is active; corners are blank.
	if got := p.Frame().At(2, 1).Rune; got != '▁' {
		t.Fatalf("center rune at tick 0 = %q, want '▁'", got)
	}
	if got := p.Frame().At(0, 0).Rune; got != ' ' {
		t.Fatalf("top-left corner rune at tick 0 = %q, want blank", got)
	}
	if got := p.Frame().At(4, 2).Rune; got != ' ' {
		t.Fatalf("bottom-right corner rune at tick 0 = %q, want blank", got)
	}
}

func TestWavesEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Waves()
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
			effects.Waves(
				effects.WithWavesDuration(100*time.Millisecond),
				effects.WithWavesGradient(tarang.Gradient{}),
				effects.WithWavesWaveGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		if got := p.View(); got != "▁" {
			t.Fatalf("t=0 view = %q, want %q", got, "▁")
		}
		p.Advance(50 * time.Millisecond)
		if got := p.View(); got == " " {
			t.Fatal("expected a wave symbol at the midpoint")
		}
		p.Advance(50 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Waves(
				effects.WithWavesDuration(100*time.Millisecond),
				effects.WithWavesGradient(tarang.Gradient{}),
			),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Waves(
				effects.WithWavesDuration(50*time.Millisecond),
				effects.WithWavesGradient(tarang.Gradient{}),
			),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(50 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("non-positive duration keeps native timing", func(t *testing.T) {
		fx := effects.Waves(effects.WithWavesDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		// "ab" has 1 ring -> 350 wave ticks + 130 settle ticks = 480 ticks (8.0s).
		if _, dn := fx.Step(7*time.Second, f); dn {
			t.Fatal("finished before native 60 FPS duration")
		}
		if _, dn := fx.Step(2*time.Second, f); !dn {
			t.Fatal("did not finish after native 60 FPS duration")
		}
	})

	t.Run("count clamps to at least one", func(t *testing.T) {
		for _, count := range []int{0, -3} {
			p := tarang.New("ab",
				effects.Waves(
					effects.WithWavesDuration(100*time.Millisecond),
					effects.WithWavesCount(count),
				),
				tarang.WithColorProfile(tarang.ProfileNone),
			)
			p.Advance(50 * time.Millisecond)
			p.Advance(50 * time.Millisecond)
			if !p.Done() || p.View() != "ab" {
				t.Fatalf("count=%d: done=%v view=%q", count, p.Done(), p.View())
			}
		}
	})

	t.Run("empty gradients are unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Waves(
				effects.WithWavesDuration(100*time.Millisecond),
				effects.WithWavesGradient(tarang.Gradient{}),
				effects.WithWavesWaveGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		p.Advance(50 * time.Millisecond)
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				if s := p.Frame().At(x, y).Style; !s.IsZero() {
					t.Fatalf("cell (%d,%d) style = %+v, want zero", x, y, s)
				}
			}
		}
		p.Advance(50 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Waves(
			effects.WithWavesDuration(100*time.Millisecond),
			effects.WithWavesGradient(tarang.Gradient{}),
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

func benchmarkWaves(b *testing.B, width, height int) {
	b.Helper()
	line := strings.Repeat("x", width)
	text := strings.Repeat(line+"\n", height-1) + line
	p := tarang.New(text, effects.Waves(), tarang.WithSize(width, height))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func BenchmarkWaves80x24(b *testing.B) {
	benchmarkWaves(b, 80, 24)
}
