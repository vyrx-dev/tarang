package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// randomSequenceTick is one native terminaltexteffects 60 FPS frame.
const randomSequenceTick = time.Second/60 + time.Nanosecond

func randomSequenceTicks(t *testing.T, text string, fx tarang.Effect, opts ...tarang.Option) int {
	t.Helper()
	all := append([]tarang.Option{tarang.WithColorProfile(tarang.ProfileNone)}, opts...)
	p := tarang.New(text, fx, all...)
	ticks := 1
	for !p.Done() && ticks < 4000 {
		p.Advance(randomSequenceTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 4000 native ticks")
	}
	return ticks
}

func TestRandomSequenceNativeTicks(t *testing.T) {
	// TTE reveals ceil(n / chars_per_tick) strides, then plays out the last
	// glyph's 8-frame, 8-tick fade (63 further ticks). Tarang reports
	// completion one host step after the final frame.
	if got := randomSequenceTicks(t, "abc", effects.RandomSequence()); got != 67 {
		t.Fatalf("native ticks for abc = %d, want 67", got)
	}
	if got := randomSequenceTicks(t, "amit", effects.RandomSequence()); got != 68 {
		t.Fatalf("native ticks for amit = %d, want 68", got)
	}
}

func TestRandomSequenceFirstFrames(t *testing.T) {
	p := tarang.New("abc", effects.RandomSequence())
	if got, want := p.View(), "\x1b[38;2;0;0;0ma\x1b[0m  "; got != want {
		t.Fatalf("first view = %q, want %q", got, want)
	}

	plain := tarang.New("abc", effects.RandomSequence(), tarang.WithColorProfile(tarang.ProfileNone))
	want := []string{"a  ", "a c", "abc"}
	for i, w := range want {
		if got := plain.View(); got != w {
			t.Fatalf("frame %d = %q, want %q", i+1, got, w)
		}
		if plain.Done() {
			t.Fatalf("finished on frame %d", i+1)
		}
		plain.Advance(randomSequenceTick)
	}
}

func TestRandomSequenceNativeDurationDefault(t *testing.T) {
	native := tarang.New("abcd", effects.RandomSequence(), tarang.WithColorProfile(tarang.ProfileNone))
	explicitZero := tarang.New("abcd",
		effects.RandomSequence(effects.WithRandomSequenceDuration(0)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for tick := 1; tick <= 30; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithRandomSequenceDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: WithRandomSequenceDuration(0) done = %v, want %v", tick, got, want)
		}
		native.Advance(randomSequenceTick)
		explicitZero.Advance(randomSequenceTick)
	}
}

func TestRandomSequenceDurationScaling(t *testing.T) {
	p := tarang.New("abcd",
		effects.RandomSequence(effects.WithRandomSequenceDuration(500*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	if p.Done() {
		t.Fatal("finished before any time elapsed")
	}
	p.Advance(499 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
	}
	if got := p.View(); got != "abcd" {
		t.Fatalf("final view = %q, want %q", got, "abcd")
	}
}

func TestRandomSequenceFinalGradient(t *testing.T) {
	// The vertical final gradient runs from #8A008A at the bottom row to
	// #FFFFFF at the top row of the text bounding box.
	p := tarang.New("a\nb", effects.RandomSequence())
	driveToDone(t, p)
	want := "\x1b[38;2;255;255;255ma\x1b[0m\n\x1b[38;2;138;0;138mb\x1b[0m"
	if got := p.View(); got != want {
		t.Fatalf("final view = %q, want %q", got, want)
	}
}

func TestRandomSequenceDeterminismAndReset(t *testing.T) {
	run := func() []string {
		p := tarang.New("amit\ntarang", effects.RandomSequence(), tarang.WithColorProfile(tarang.ProfileNone))
		views := make([]string, 0, 40)
		for range 40 {
			views = append(views, p.View())
			p.Advance(randomSequenceTick)
		}
		return views
	}
	first := run()
	second := run()
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("determinism failed at frame %d: %q vs %q", i, first[i], second[i])
		}
	}

	p := tarang.New("amit\ntarang", effects.RandomSequence(), tarang.WithColorProfile(tarang.ProfileNone))
	for range 20 {
		p.Advance(randomSequenceTick)
	}
	before := p.View()
	p.Reset()
	for range 20 {
		p.Advance(randomSequenceTick)
	}
	if got := p.View(); got != before {
		t.Fatalf("view after Reset = %q, want %q", got, before)
	}
}

func TestRandomSequenceCustomHighlight(t *testing.T) {
	p := tarang.New("abc",
		effects.RandomSequence(effects.WithRandomSequenceHighlight(tarang.RGB(255, 0, 0))),
	)
	if got := p.View(); !strings.Contains(got, "\x1b[38;2;255;0;0m") {
		t.Fatalf("first view %q lacks the custom highlight color", got)
	}
}

func TestRandomSequenceEmptyGradientSettlesUnstyled(t *testing.T) {
	p := tarang.New("abcd",
		effects.RandomSequence(effects.WithRandomSequenceGradient(tarang.Gradient{})),
		tarang.WithSeed(1),
	)
	for !p.Done() {
		if got := p.View(); strings.Contains(got, "\x1b") {
			t.Fatalf("frame %q contains ANSI styling with an empty gradient", got)
		}
		p.Advance(randomSequenceTick)
	}
	if got := p.View(); got != "abcd" {
		t.Fatalf("final view = %q, want %q", got, "abcd")
	}
}

func TestRandomSequenceEmptyText(t *testing.T) {
	fx := effects.RandomSequence()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestRandomSequenceWideGlyphs(t *testing.T) {
	const text = "你好👨‍👩‍👧‍👦a"
	p := tarang.New(text, effects.RandomSequence(), tarang.WithColorProfile(tarang.ProfileNone))
	for !p.Done() {
		checkWideCellInvariant(t, p.Frame())
		p.Advance(randomSequenceTick)
	}
	checkWideCellInvariant(t, p.Frame())
	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestRandomSequenceTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := tarang.New("你好a", effects.RandomSequence(),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithSize(b.w, b.h),
			)
			driveToDone(t, p)
			want := tarang.New("你好a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
			if got := p.Frame().PlainString(); got != want {
				t.Fatalf("final plain = %q, want %q", got, want)
			}
			checkWideCellInvariant(t, p.Frame())
		})
	}
}

func TestRandomSequenceZeroAlloc(t *testing.T) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.RandomSequence(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("RandomSequence allocs = %v, want 0", allocs)
	}
}

func BenchmarkRandomSequence80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.RandomSequence(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
