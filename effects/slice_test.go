package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSliceTerminatesAndResets(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Slice(effects.WithSliceDuration(400*time.Millisecond)),
			tarang.WithSeed(5),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
	}

	p := newPlayer()
	p.Advance(200 * time.Millisecond)
	mid := p.View()
	driveToDone(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}

	p.Reset()
	if got := p.View(); got == "amit" {
		t.Fatal("Reset left the settled text in place")
	}
	p.Advance(200 * time.Millisecond)
	if got := p.View(); got != mid {
		t.Fatalf("view after Reset = %q, want %q", got, mid)
	}

	other := newPlayer()
	other.Advance(200 * time.Millisecond)
	if got := other.View(); got != mid {
		t.Fatalf("same-seed mid view = %q, want %q", got, mid)
	}
}

func TestSliceEmptyText(t *testing.T) {
	fx := effects.Slice()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestSliceWideGlyphs(t *testing.T) {
	const text = "你👨‍👩‍👧‍👦"
	p := tarang.New(text,
		effects.Slice(effects.WithSliceDuration(200*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	driveToDone(t, p)

	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func TestSliceDirections(t *testing.T) {
	target := tarang.ParseTarget("ab\ncd", 0, 0)
	tests := []struct {
		name string
		dir  effects.Direction
		half string
	}{
		{"left to right", effects.LeftToRight, "b \n c"},
		{"right to left", effects.RightToLeft, " a\nd "},
		{"top to bottom", effects.TopToBottom, "c \n b"},
		{"bottom to top", effects.BottomToTop, " d\na "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := effects.Slice(
				effects.WithSliceDuration(100*time.Millisecond),
				effects.WithSliceDirection(tt.dir),
				effects.WithSliceEase(ease.Linear),
				effects.WithSliceGradient(tarang.Gradient{}),
			)
			f := tarang.NewFrame(target.Width, target.Height)
			fx.Init(target, 1)
			fx.Step(0, f)
			if got := f.PlainString(); got != "  \n  " {
				t.Fatalf("t=0 frame = %q, want both halves off-frame", got)
			}
			fx.Step(50*time.Millisecond, f)
			if got := f.PlainString(); got != tt.half {
				t.Fatalf("halfway frame = %q, want %q", got, tt.half)
			}
			if _, dn := fx.Step(50*time.Millisecond, f); !dn {
				t.Fatal("did not finish at the configured duration")
			}
			if got := f.PlainString(); got != "ab\ncd" {
				t.Fatalf("final frame = %q, want %q", got, "ab\ncd")
			}
		})
	}

	t.Run("diagonal", func(t *testing.T) {
		fx := effects.Slice(
			effects.WithSliceDuration(100*time.Millisecond),
			effects.WithSliceDirection(effects.Diagonal),
			effects.WithSliceEase(ease.Linear),
			effects.WithSliceGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(target.Width, target.Height)
		fx.Init(target, 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != "  \n  " {
			t.Fatalf("t=0 frame = %q, want both halves off-frame", got)
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
		if got := f.PlainString(); got != "ab\ncd" {
			t.Fatalf("final frame = %q, want %q", got, "ab\ncd")
		}
	})
}

func TestSliceFallbackSplit(t *testing.T) {
	p := tarang.New("amit",
		effects.Slice(
			effects.WithSliceDuration(100*time.Millisecond),
			effects.WithSliceGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	if got := p.View(); got != "    " {
		t.Fatalf("t=0 view = %q, want both halves off-frame", got)
	}
	p.Advance(100 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "amit")
	}
}

func TestSliceOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Slice(effects.WithSliceDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1099*time.Millisecond, f); dn {
			t.Fatal("finished before the 1100ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1100ms default duration")
		}
	})

	t.Run("nil ease keeps default", func(t *testing.T) {
		fx := effects.Slice(
			effects.WithSliceDuration(100*time.Millisecond),
			effects.WithSliceEase(nil),
			effects.WithSliceGradient(tarang.Gradient{}),
		)
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		if got := f.PlainString(); got != "  " {
			t.Fatalf("t=0 frame = %q, want both halves off-frame", got)
		}
		if _, dn := fx.Step(100*time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured duration")
		}
	})

	t.Run("empty gradient is unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Slice(
				effects.WithSliceDuration(100*time.Millisecond),
				effects.WithSliceGradient(tarang.Gradient{}),
			),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "ab" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "ab")
		}
	})
}

func TestSliceZeroAlloc(t *testing.T) {
	p := tarang.New("amit", effects.Slice())
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Slice allocs = %v, want 0", allocs)
	}
}

func BenchmarkSlice80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Slice(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
