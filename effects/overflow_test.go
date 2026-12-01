package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestOverflowCompletion(t *testing.T) {
	p := tarang.New("amit\nok",
		effects.Overflow(effects.WithOverflowDuration(400*time.Millisecond)),
		tarang.WithSeed(11),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	for range 20 {
		if p.Done() {
			break
		}
		p.Advance(50 * time.Millisecond)
	}
	if !p.Done() {
		t.Fatal("Overflow did not finish")
	}
	if want := tarang.New("amit\nok", nil).Frame().PlainString(); p.View() != want {
		t.Fatalf("final view = %q, want %q", p.View(), want)
	}
}

func TestOverflowDeterminismAndReset(t *testing.T) {
	run := func(seed uint64) (string, string) {
		p := tarang.New("ab\ncd\nef",
			effects.Overflow(effects.WithOverflowDuration(500*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(200 * time.Millisecond)
		mid := p.View()
		for !p.Done() {
			p.Advance(50 * time.Millisecond)
		}
		return mid, p.View()
	}
	want := tarang.New("ab\ncd\nef", nil).Frame().PlainString()
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != want || end2 != end1 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}

	p := tarang.New("ab\ncd\nef",
		effects.Overflow(effects.WithOverflowDuration(500*time.Millisecond)),
		tarang.WithSeed(42),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	p.Advance(200 * time.Millisecond)
	first := p.View()
	p.Reset()
	p.Advance(200 * time.Millisecond)
	if got := p.View(); got != first {
		t.Fatalf("view after Reset = %q, want %q", got, first)
	}
}

func TestOverflowEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Overflow()
		f := tarang.NewFrame(0, 0)
		fx.Init(tarang.ParseTarget("", 0, 0), 1)
		if ch, dn := fx.Step(0, f); !ch || !dn {
			t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
		}
		if ch, dn := fx.Step(0, f); ch || !dn {
			t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
		}
	})

	t.Run("wide glyphs", func(t *testing.T) {
		const text = "你好\n👨‍👩‍👧‍👦a"
		p := tarang.New(text,
			effects.Overflow(effects.WithOverflowDuration(200*time.Millisecond)),
			tarang.WithSeed(7),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 20 {
			if p.Done() {
				break
			}
			p.Advance(50 * time.Millisecond)
		}
		if !p.Done() {
			t.Fatal("Overflow did not finish")
		}
		if want := tarang.New(text, nil).Frame().PlainString(); p.View() != want {
			t.Fatalf("final view = %q, want %q", p.View(), want)
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		for _, tc := range []struct {
			w, h int
			text string
			want string
		}{
			{1, 1, "a", "a"},
			{2, 1, "ab", "ab"},
			{1, 2, "a\nb", "a\nb"},
		} {
			fx := effects.Overflow()
			target := tarang.ParseTarget(tc.text, tc.w, tc.h)
			f := tarang.NewFrame(tc.w, tc.h)
			fx.Init(target, 3)
			for range 600 {
				_, done := fx.Step(25*time.Millisecond, f)
				checkWideCellInvariant(t, f)
				if done {
					break
				}
			}
			if got := f.PlainString(); got != tc.want {
				t.Fatalf("%dx%d final = %q, want %q", tc.w, tc.h, got, tc.want)
			}
		}
	})

	t.Run("cycles clamp and empty gradient", func(t *testing.T) {
		p := tarang.New("ab\ncd",
			effects.Overflow(
				effects.WithOverflowDuration(100*time.Millisecond),
				effects.WithOverflowCycles(0),
				effects.WithOverflowGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
		)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("start view contains ANSI: %q", p.View())
		}
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "ab\ncd" {
			t.Fatalf("done=%v view=%q", p.Done(), p.View())
		}
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("final view contains ANSI: %q", p.View())
		}
	})
}

func TestOverflowNativeAndDuration(t *testing.T) {
	t.Run("zero duration matches default at 60 fps", func(t *testing.T) {
		target := tarang.ParseTarget("hello\nworld", 10, 5)
		def := effects.Overflow()
		zero := effects.Overflow(effects.WithOverflowDuration(0))
		def.Init(target, 11)
		zero.Init(target, 11)
		fd := tarang.NewFrame(10, 5)
		fz := tarang.NewFrame(10, 5)
		step := time.Second / 60
		for frame := range 4000 {
			cd, dd := def.Step(step, fd)
			cz, dz := zero.Step(step, fz)
			if cd != cz || dd != dz || fd.PlainString() != fz.PlainString() {
				t.Fatalf("frame %d diverged: default=(%v,%v) zero=(%v,%v)", frame, cd, dd, cz, dz)
			}
			if dd {
				return
			}
		}
		t.Fatal("default Overflow did not finish within 4000 frames")
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.Overflow(effects.WithOverflowDuration(2 * time.Second))
		target := tarang.ParseTarget("ab\ncd", 2, 2)
		f := tarang.NewFrame(2, 2)
		fx.Init(target, 1)
		if _, done := fx.Step(1999*time.Millisecond, f); done {
			t.Fatal("finished before the configured 2s duration")
		}
		if _, done := fx.Step(time.Millisecond, f); !done {
			t.Fatal("did not finish at the configured 2s duration")
		}
		if got := f.PlainString(); got != "ab\ncd" {
			t.Fatalf("final plain = %q, want %q", got, "ab\ncd")
		}
	})
}

func TestOverflowOptions(t *testing.T) {
	t.Run("cycles clamp to one pass", func(t *testing.T) {
		run := func(cycles int) string {
			p := tarang.New("ab\ncd",
				effects.Overflow(
					effects.WithOverflowDuration(300*time.Millisecond),
					effects.WithOverflowCycles(cycles),
				),
				tarang.WithSeed(5),
				tarang.WithMaxStep(100*time.Millisecond),
			)
			p.Advance(100 * time.Millisecond)
			return p.View()
		}
		if got, want := run(0), run(1); got != want {
			t.Fatalf("WithOverflowCycles(0) = %q, want clamped %q", got, want)
		}
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.Overflow(
				effects.WithOverflowDuration(300*time.Millisecond),
				effects.WithOverflowGradient(g),
			),
			tarang.WithSeed(1),
			tarang.WithMaxStep(time.Second),
		)
		p.Advance(300 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the configured duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func TestOverflowZeroAlloc(t *testing.T) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Overflow(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Overflow allocs = %v, want 0", allocs)
	}
}

func BenchmarkOverflow80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Overflow(), tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
