package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func batchFPlayer(text string, fx tarang.Effect) *tarang.Player {
	return tarang.New(text, fx,
		tarang.WithSeed(42),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
}

func batchFDrive(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range 1500 {
		if p.Done() {
			return
		}
		p.Advance(25 * time.Millisecond)
	}
	t.Fatalf("effect did not finish within 1500 steps")
}

func batchFCheckFinal(t *testing.T, fx tarang.Effect) {
	t.Helper()
	const text = "amit"
	p := batchFPlayer(text, fx)
	batchFDrive(t, p)
	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func batchFCheckWide(t *testing.T, fx tarang.Effect) {
	t.Helper()
	const text = "你好👨‍👩‍👧‍👦a"
	p := batchFPlayer(text, fx)
	for range 1500 {
		checkWideCellInvariant(t, p.Frame())
		if p.Done() {
			break
		}
		p.Advance(25 * time.Millisecond)
	}
	if !p.Done() {
		t.Fatal("effect did not finish")
	}
	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

func batchFCheckEmpty(t *testing.T, fx tarang.Effect) {
	t.Helper()
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	f := tarang.NewFrame(0, 0)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(time.Second, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

func batchFCheckDeterminism(t *testing.T, newFx func() tarang.Effect) {
	t.Helper()
	run := func() (string, string) {
		p := batchFPlayer("amit", newFx())
		for range 10 {
			p.Advance(50 * time.Millisecond)
		}
		mid := p.View()
		batchFDrive(t, p)
		return mid, p.Frame().PlainString()
	}
	mid1, end1 := run()
	mid2, end2 := run()
	if mid1 != mid2 || end1 != end2 {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
	if end1 != "amit" || end2 != "amit" {
		t.Fatalf("final text = %q / %q, want %q", end1, end2, "amit")
	}
}

func batchFCheckReset(t *testing.T, newFx func() tarang.Effect) {
	t.Helper()
	p := batchFPlayer("amit", newFx())
	for range 10 {
		p.Advance(50 * time.Millisecond)
	}
	first := p.View()
	p.Reset()
	for range 10 {
		p.Advance(50 * time.Millisecond)
	}
	if got := p.View(); got != first {
		t.Fatalf("view after Reset = %q, want %q", got, first)
	}
}

func batchFCheckZeroAlloc(t *testing.T, fx tarang.Effect) {
	t.Helper()
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, fx, tarang.WithSize(80, 24), tarang.WithSeed(1))
	buf := make([]byte, 0, 1<<20)
	allocs := testing.AllocsPerRun(20, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("allocs/op = %v, want 0", allocs)
	}
}

func benchmarkBatchF(b *testing.B, fx tarang.Effect) {
	b.Helper()
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line
	p := tarang.New(text, fx, tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}

func frameHasColor(f *tarang.Frame, c tarang.Color) bool {
	for y := range f.Height() {
		for x := range f.Width() {
			if f.At(x, y).Style.FG == c {
				return true
			}
		}
	}
	return false
}

func frameHasAnyColor(f *tarang.Frame) bool {
	for y := range f.Height() {
		for x := range f.Width() {
			if f.At(x, y).Style.FG.Set {
				return true
			}
		}
	}
	return false
}

func TestMatrixCompletionAndReset(t *testing.T) {
	t.Run("final text", func(t *testing.T) {
		batchFCheckFinal(t, effects.Matrix())
	})
	t.Run("determinism", func(t *testing.T) {
		batchFCheckDeterminism(t, func() tarang.Effect { return effects.Matrix() })
	})
	t.Run("reset", func(t *testing.T) {
		batchFCheckReset(t, func() tarang.Effect { return effects.Matrix() })
	})
	t.Run("zero alloc", func(t *testing.T) {
		batchFCheckZeroAlloc(t, effects.Matrix())
	})
}

func TestMatrixEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		batchFCheckEmpty(t, effects.Matrix())
	})
	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.Matrix())
	})
}

func TestMatrixOptions(t *testing.T) {
	t.Run("non-positive duration keeps native timing", func(t *testing.T) {
		fx := effects.Matrix(effects.WithMatrixDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(10*time.Second, f); dn {
			t.Fatal("finished before native 15s rain phase")
		}
		if _, dn := fx.Step(20*time.Second, f); !dn {
			t.Fatal("did not finish after native Matrix duration")
		}
	})
	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.Matrix(effects.WithMatrixDuration(1800 * time.Millisecond))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1799*time.Millisecond, f); dn {
			t.Fatal("finished before the configured 1800ms duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the configured 1800ms duration")
		}
	})
	t.Run("rain colors are applied", func(t *testing.T) {
		head := tarang.RGB(1, 2, 3)
		rain := tarang.RGB(4, 5, 6)
		fx := effects.Matrix(
			effects.WithMatrixHeadColor(head),
			effects.WithMatrixRainColor(rain),
		)
		f := tarang.NewFrame(20, 10)
		fx.Init(tarang.ParseTarget(strings.Repeat("x", 20), 20, 10), 1)
		fx.Step(0, f)
		if !frameHasColor(f, head) {
			t.Fatal("no cell painted with the head color")
		}
		if !frameHasAnyColor(f) {
			t.Fatal("rain frame has no colors")
		}
	})
	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.Matrix(
				effects.WithMatrixDuration(1800*time.Millisecond),
				effects.WithMatrixGradient(g),
			),
			tarang.WithSeed(1),
			tarang.WithMaxStep(3*time.Second),
		)
		p.Advance(1800 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the configured duration")
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Matrix(
				effects.WithMatrixDuration(500*time.Millisecond),
				effects.WithMatrixGradient(tarang.Gradient{}),
			),
			tarang.WithSeed(1),
			tarang.WithMaxStep(time.Second),
		)
		p.Advance(500 * time.Millisecond)
		if !p.Done() {
			t.Fatal("effect did not finish at the configured duration")
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("empty gradient final view = %q, want unstyled %q", got, "ab")
		}
	})
}

func BenchmarkMatrix80x24(b *testing.B) {
	benchmarkBatchF(b, effects.Matrix())
}
