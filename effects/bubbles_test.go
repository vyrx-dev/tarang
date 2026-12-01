package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func bubblesDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 800 {
		if p.Done() {
			return
		}
		p.Advance(20 * time.Millisecond)
	}
	t.Fatal("Bubbles did not finish")
}

func TestBubblesCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Bubbles(effects.WithBubblesDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	if got := p.View(); got != "    " {
		t.Fatalf("start view = %q, want %q", got, "    ")
	}

	bubblesDrive(t, p)
	if got := p.View(); got != "amit" {
		t.Fatalf("final view = %q, want %q", got, "amit")
	}

	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Bubbles allocs = %v, want 0", allocs)
	}
}

func TestBubblesPopFlash(t *testing.T) {
	p := tarang.New("abcdefgh",
		effects.Bubbles(
			effects.WithBubblesDuration(1200*time.Millisecond),
			effects.WithBubblesCount(1),
		),
		tarang.WithSize(24, 8),
		tarang.WithSeed(4),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(20*time.Millisecond),
	)
	found := false
	for range 400 {
		if p.Done() {
			break
		}
		p.Advance(20 * time.Millisecond)
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				switch p.Frame().At(x, y).Rune {
				case '*', '\'':
					found = true
				}
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatalf("expected a pop flash, frame = %q", p.Frame().PlainString())
	}
	bubblesDrive(t, p)
	want := tarang.New("abcdefgh", nil, tarang.WithSize(24, 8)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

// bubblesFrames collects the first n frames after Player start.
func bubblesFrames(t *testing.T, p *tarang.Player, n int) []string {
	t.Helper()
	frames := []string{p.View()}
	for range n {
		if p.Done() {
			break
		}
		p.Advance(time.Second / 60)
		frames = append(frames, p.View())
	}
	return frames
}

func TestBubblesNativeTiming(t *testing.T) {
	mk := func(opts ...effects.BubblesOption) *tarang.Player {
		return tarang.New("abcdef",
			effects.Bubbles(opts...),
			tarang.WithSeed(11),
			tarang.WithSize(20, 6),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(time.Second/60),
		)
	}
	base := bubblesFrames(t, mk(), 120)
	zero := bubblesFrames(t, mk(effects.WithBubblesDuration(0)), 120)
	neg := bubblesFrames(t, mk(effects.WithBubblesDuration(-time.Second)), 120)
	if len(base) != len(zero) || len(base) != len(neg) {
		t.Fatalf("frame counts = %d/%d/%d, want equal", len(base), len(zero), len(neg))
	}
	for i := range base {
		if base[i] != zero[i] || base[i] != neg[i] {
			t.Fatalf("frame %d differs between default and non-positive duration", i)
		}
	}
}

func TestBubblesDurationScaling(t *testing.T) {
	const d = 900 * time.Millisecond
	p := tarang.New("bubbles",
		effects.Bubbles(effects.WithBubblesDuration(d)),
		tarang.WithSeed(3),
		tarang.WithSize(24, 8),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	p.Advance(d - time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
	}
	want := tarang.New("bubbles", nil, tarang.WithSize(24, 8)).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestBubblesDeterminismAndReset(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Bubbles(effects.WithBubblesDuration(400*time.Millisecond)),
			tarang.WithSeed(23),
			tarang.WithSize(16, 6),
			tarang.WithMaxStep(50*time.Millisecond),
		)
	}
	mid := func(p *tarang.Player) string {
		for range 4 {
			p.Advance(50 * time.Millisecond)
		}
		return p.View()
	}

	p1, p2 := newPlayer(), newPlayer()
	m1, m2 := mid(p1), mid(p2)
	if m1 != m2 {
		t.Fatalf("mid frames differ:\n%q\n%q", m1, m2)
	}
	bubblesDrive(t, p1)
	bubblesDrive(t, p2)
	if p1.View() != p2.View() {
		t.Fatal("final frames differ between identical seeds")
	}

	p3 := newPlayer()
	before := mid(p3)
	p3.Reset()
	after := mid(p3)
	if before != after {
		t.Fatalf("Reset changed the frame:\n%q\n%q", before, after)
	}
	bubblesDrive(t, p3)
	want := tarang.New("amit", nil, tarang.WithSize(16, 6)).Frame().PlainString()
	if got := p3.Frame().PlainString(); got != want {
		t.Fatalf("post-Reset final text = %q, want %q", got, want)
	}
}

func TestBubblesEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Bubbles()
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
			effects.Bubbles(effects.WithBubblesDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "x" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "x")
		}
	})

	t.Run("wide glyph", func(t *testing.T) {
		p := tarang.New("中",
			effects.Bubbles(effects.WithBubblesDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "中" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "中")
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("emoji cluster", func(t *testing.T) {
		const text = "a👨‍👩‍👧‍👦b"
		p := tarang.New(text,
			effects.Bubbles(effects.WithBubblesDuration(100*time.Millisecond)),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != text {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), text)
		}
		checkWideCellInvariant(t, p.Frame())
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Bubbles(effects.WithBubblesDuration(100*time.Millisecond)),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if !p.Done() || p.View() != "a" {
			t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "a")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Bubbles(effects.WithBubblesDuration(100 * time.Millisecond))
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

	t.Run("count clamps to at least one", func(t *testing.T) {
		for _, count := range []int{0, -3, 1} {
			p := tarang.New("ab",
				effects.Bubbles(
					effects.WithBubblesDuration(150*time.Millisecond),
					effects.WithBubblesCount(count),
				),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(150*time.Millisecond),
			)
			p.Advance(150 * time.Millisecond)
			if !p.Done() || p.View() != "ab" {
				t.Fatalf("count=%d: done=%v view=%q", count, p.Done(), p.View())
			}
		}
	})

	t.Run("custom count settles", func(t *testing.T) {
		for _, count := range []int{1, 3, 7} {
			p := tarang.New("bubbles",
				effects.Bubbles(
					effects.WithBubblesDuration(300*time.Millisecond),
					effects.WithBubblesCount(count),
				),
				tarang.WithSize(24, 8),
				tarang.WithSeed(5),
				tarang.WithColorProfile(tarang.ProfileNone),
			)
			bubblesDrive(t, p)
			want := tarang.New("bubbles", nil, tarang.WithSize(24, 8)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("count=%d final plain = %q, want %q", count, got, want)
			}
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Bubbles(
				effects.WithBubblesDuration(100*time.Millisecond),
				effects.WithBubblesGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})

	t.Run("custom gradient settles styled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Bubbles(
				effects.WithBubblesDuration(150*time.Millisecond),
				effects.WithBubblesGradient(tarang.NewGradient(
					tarang.MustHex("#ff0000"),
					tarang.MustHex("#0000ff"),
				)),
			),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithMaxStep(150*time.Millisecond),
		)
		p.Advance(150 * time.Millisecond)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatal("custom gradient produced no truecolor foreground")
		}
	})
}

func BenchmarkBubbles80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Bubbles(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
