package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// printTick is one native terminaltexteffects 60 FPS frame.
const printTick = time.Second/60 + time.Nanosecond

// printTicks drives a player one native tick at a time and returns the number
// of frames it presented, counting the post-Init frame as tick 1.
func printTicks(t *testing.T, text string, fx tarang.Effect, opts ...tarang.Option) int {
	t.Helper()
	all := append([]tarang.Option{tarang.WithColorProfile(tarang.ProfileNone)}, opts...)
	p := tarang.New(text, fx, all...)
	ticks := 1
	for !p.Done() && ticks < 4000 {
		p.Advance(printTick)
		ticks++
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within 4000 native ticks")
	}
	return ticks
}

func TestPrintNativeTicks(t *testing.T) {
	// TTE presents 18 ticks for a single two-cell row and 22 for "amit\nok"
	// (typing, one carriage return, and the trailing 18-tick typed scenes).
	// Tarang reports completion one host step after the final frame.
	if got := printTicks(t, "ab", effects.Print()); got != 19 {
		t.Fatalf("native ticks for ab = %d, want 19", got)
	}
	if got := printTicks(t, "amit\nok", effects.Print()); got != 23 {
		t.Fatalf("native ticks for amit/ok = %d, want 23", got)
	}
}

func TestPrintFirstFrames(t *testing.T) {
	p := tarang.New("amit\nok",
		effects.Print(effects.WithPrintHead('#')),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	want := []string{
		"    \n██  ",
		"    \n████",
		"████\n #  ",
	}
	for i, w := range want {
		if got := p.View(); got != w {
			t.Fatalf("frame %d = %q, want %q", i+1, got, w)
		}
		if p.Done() {
			t.Fatalf("finished on frame %d", i+1)
		}
		p.Advance(printTick)
	}
}

func TestPrintNativeDurationDefault(t *testing.T) {
	native := tarang.New("amit\nok", effects.Print(), tarang.WithColorProfile(tarang.ProfileNone))
	explicitZero := tarang.New("amit\nok",
		effects.Print(effects.WithPrintDuration(0)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for tick := 1; tick <= 40; tick++ {
		if got, want := explicitZero.View(), native.View(); got != want {
			t.Fatalf("tick %d: WithPrintDuration(0) view = %q, want %q", tick, got, want)
		}
		if got, want := explicitZero.Done(), native.Done(); got != want {
			t.Fatalf("tick %d: WithPrintDuration(0) done = %v, want %v", tick, got, want)
		}
		native.Advance(printTick)
		explicitZero.Advance(printTick)
	}
}

func TestPrintDurationScaling(t *testing.T) {
	p := tarang.New("amit\nok",
		effects.Print(effects.WithPrintDuration(300*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	if p.Done() {
		t.Fatal("finished before any time elapsed")
	}
	p.Advance(299 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the configured duration")
	}
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("did not finish at the configured duration")
	}
	if got, want := p.View(), "amit\nok  "; got != want {
		t.Fatalf("final view = %q, want %q", got, want)
	}
}

func TestPrintFinalGradient(t *testing.T) {
	// TTE's diagonal final gradient runs from the bottom-left (#02b8bd) to the
	// top-right (#00ffa0) over the text bounding box.
	t.Run("single row", func(t *testing.T) {
		p := tarang.New("ab", effects.Print())
		driveToDone(t, p)
		want := "\x1b[38;2;2;184;189ma\x1b[38;2;0;255;160mb\x1b[0m"
		if got := p.View(); got != want {
			t.Fatalf("final view = %q, want %q", got, want)
		}
	})

	t.Run("two rows", func(t *testing.T) {
		p := tarang.New("a\nb", effects.Print())
		driveToDone(t, p)
		want := "\x1b[38;2;0;255;160ma\x1b[0m\n\x1b[38;2;2;184;189mb\x1b[0m"
		if got := p.View(); got != want {
			t.Fatalf("final view = %q, want %q", got, want)
		}
	})
}

func TestPrintEmptyGradientUnstyled(t *testing.T) {
	p := tarang.New("abcd",
		effects.Print(effects.WithPrintGradient(tarang.Gradient{})),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for !p.Done() {
		if got := p.View(); strings.Contains(got, "\x1b") {
			t.Fatalf("frame %q contains ANSI styling with an empty gradient", got)
		}
		p.Advance(printTick)
	}
	if got := p.View(); got != "abcd" {
		t.Fatalf("final view = %q, want %q", got, "abcd")
	}
}

func TestPrintCustomHead(t *testing.T) {
	p := tarang.New("amit\nok",
		effects.Print(effects.WithPrintHead('#')),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	sawHead := false
	for !p.Done() {
		if strings.Contains(p.View(), "#") {
			sawHead = true
			break
		}
		p.Advance(printTick)
	}
	if !sawHead {
		t.Fatal("custom print head never appeared")
	}

	hidden := tarang.New("amit\nok",
		effects.Print(effects.WithPrintHead(0)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for !hidden.Done() {
		if strings.Contains(hidden.View(), "#") {
			t.Fatalf("disabled print head appeared in %q", hidden.View())
		}
		hidden.Advance(printTick)
	}
	if got, want := hidden.View(), "amit\nok  "; got != want {
		t.Fatalf("final view with hidden head = %q, want %q", got, want)
	}
}

func TestPrintDeterminismAndReset(t *testing.T) {
	run := func() []string {
		p := tarang.New("amit\nok", effects.Print(), tarang.WithColorProfile(tarang.ProfileNone))
		views := make([]string, 0, 30)
		for range 30 {
			views = append(views, p.View())
			p.Advance(printTick)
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

	p := tarang.New("amit\nok", effects.Print(), tarang.WithColorProfile(tarang.ProfileNone))
	for range 12 {
		p.Advance(printTick)
	}
	before := p.View()
	p.Reset()
	for range 12 {
		p.Advance(printTick)
	}
	if got := p.View(); got != before {
		t.Fatalf("view after Reset = %q, want %q", got, before)
	}
}

func TestPrintEmptyText(t *testing.T) {
	fx := effects.Print()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func TestPrintWideGlyphs(t *testing.T) {
	const text = "你好👨‍👩‍👧‍👦a"
	p := tarang.New(text, effects.Print(), tarang.WithColorProfile(tarang.ProfileNone))
	for !p.Done() {
		checkWideCellInvariant(t, p.Frame())
		p.Advance(printTick)
	}
	checkWideCellInvariant(t, p.Frame())
	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
}

func TestPrintTinyBounds(t *testing.T) {
	for _, b := range []struct {
		name string
		w, h int
	}{
		{"1x1", 1, 1},
		{"2x1", 2, 1},
	} {
		t.Run(b.name, func(t *testing.T) {
			p := tarang.New("你好a", effects.Print(),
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

func TestPrintZeroAlloc(t *testing.T) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Print(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Print allocs = %v, want 0", allocs)
	}
}

func BenchmarkPrint80x24(b *testing.B) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, effects.Print(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
