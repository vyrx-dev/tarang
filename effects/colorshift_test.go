package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestColorShiftFiniteAndLoop(t *testing.T) {
	t.Run("finite completes and keeps glyphs", func(t *testing.T) {
		p := tarang.New("amit",
			effects.ColorShift(effects.WithColorShiftDuration(300*time.Millisecond)),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		p.Advance(100 * time.Millisecond)
		if p.Done() {
			t.Fatal("finished before the configured duration")
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() {
			t.Fatal("expected Done at the configured duration")
		}
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("final glyphs = %q, want %q", got, "amit")
		}
	})

	t.Run("loop never finishes and shifts colors", func(t *testing.T) {
		p := tarang.New("amit",
			effects.ColorShift(
				effects.WithColorShiftDuration(200*time.Millisecond),
				effects.WithColorShiftLoop(true),
			),
		)
		start := p.View()
		seen := map[string]bool{start: true}
		for range 4 {
			p.Advance(50 * time.Millisecond)
			seen[p.View()] = true
			if p.Done() {
				t.Fatal("looping ColorShift must never finish")
			}
		}
		if len(seen) < 2 {
			t.Fatalf("expected the gradient to shift across steps, saw %d distinct views", len(seen))
		}
		for range 8 {
			p.Advance(100 * time.Millisecond)
		}
		if p.Done() {
			t.Fatal("looping ColorShift finished after 3 durations")
		}
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("looping glyphs = %q, want %q", got, "amit")
		}
	})

	t.Run("zero allocs in steady state", func(t *testing.T) {
		p := tarang.New("amit\ntarang animation",
			effects.ColorShift(effects.WithColorShiftLoop(true)),
		)
		buf := make([]byte, 0, 4096)
		allocs := testing.AllocsPerRun(50, func() {
			p.Reset()
			p.Advance(33 * time.Millisecond)
			buf = p.AppendANSI(buf[:0])
		})
		if allocs != 0 {
			t.Fatalf("ColorShift allocs = %v, want 0", allocs)
		}
	})
}

func TestColorShiftGoldenANSI(t *testing.T) {
	p := tarang.New("ab",
		effects.ColorShift(
			effects.WithColorShiftDuration(100*time.Millisecond),
			effects.WithColorShiftGradient(tarang.NewGradient(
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
			// Both glyphs wrap to the gradient start because the right edge
			// coordinate is 1 and the cyclic sample is mod 1.
			want: "\x1b[38;2;255;0;0mab\x1b[0m",
		},
		{
			name: "half",
			want: "\x1b[38;2;128;0;128mab\x1b[0m",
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

func TestColorShiftDirection(t *testing.T) {
	p := tarang.New("ab",
		effects.ColorShift(
			effects.WithColorShiftDuration(100*time.Millisecond),
			effects.WithColorShiftDirection(effects.RightToLeft),
			effects.WithColorShiftGradient(tarang.NewGradient(
				tarang.RGB(255, 0, 0),
				tarang.RGB(0, 0, 255),
			)),
		),
	)
	p.Advance(100 * time.Millisecond)
	want := "\x1b[38;2;0;0;255ma\x1b[38;2;255;0;0mb\x1b[0m"
	if !p.Done() || p.View() != want {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), want)
	}
}

func TestColorShiftDefaults(t *testing.T) {
	p := tarang.New("amit", effects.ColorShift())
	if p.View() == "" {
		t.Fatal("default effect rendered nothing")
	}
	for range 15 {
		p.Advance(100 * time.Millisecond)
	}
	if !p.Done() {
		t.Fatal("default 1500ms duration did not finish")
	}
	if got := p.Frame().PlainString(); got != "amit" {
		t.Fatalf("final glyphs = %q, want %q", got, "amit")
	}
}

func TestColorShiftEdgeCases(t *testing.T) {
	t.Run("empty text finite", func(t *testing.T) {
		fx := effects.ColorShift()
		f := tarang.NewFrame(0, 0)
		fx.Init(tarang.ParseTarget("", 0, 0), 1)
		if ch, dn := fx.Step(0, f); !ch || !dn {
			t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
		}
		if ch, dn := fx.Step(0, f); ch || !dn {
			t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
		}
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
		p := tarang.New("x",
			effects.ColorShift(effects.WithColorShiftDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.ColorShift(effects.WithColorShiftDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.ColorShift(effects.WithColorShiftDuration(50*time.Millisecond)),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		p.Advance(50 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.ColorShift(effects.WithColorShiftDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1499*time.Millisecond, f); dn {
			t.Fatal("finished before the 1500ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1500ms default duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.ColorShift(
				effects.WithColorShiftDuration(100*time.Millisecond),
				effects.WithColorShiftGradient(tarang.Gradient{}),
			),
		)
		if got := p.View(); got != "ab" {
			t.Fatalf("unstyled view = %q, want %q", got, "ab")
		}
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				if s := p.Frame().At(x, y).Style; !s.IsZero() {
					t.Fatalf("cell (%d,%d) style = %+v, want zero", x, y, s)
				}
			}
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.ColorShift(effects.WithColorShiftDuration(100 * time.Millisecond))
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
