package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// batchADriveToDone runs an effect at a coarse step until it finishes and
// returns the player with a plain color profile.
func batchADriveToDone(t *testing.T, text string, fx tarang.Effect) *tarang.Player {
	t.Helper()
	p := tarang.New(text, fx, tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(200*time.Millisecond))
	for range 100 {
		if p.Done() {
			break
		}
		p.Advance(100 * time.Millisecond)
	}
	if !p.Done() {
		t.Fatalf("effect did not finish: view=%q", p.View())
	}
	return p
}

// batchACheckFinal compares the final frame with a static target and checks the
// wide-cell invariant.
func batchACheckFinal(t *testing.T, p *tarang.Player, text string) {
	t.Helper()
	want := tarang.New(text, nil).Frame().PlainString()
	if got := p.Frame().PlainString(); got != want {
		t.Fatalf("final plain = %q, want %q", got, want)
	}
	checkWideCellInvariant(t, p.Frame())
}

// batchACheckEmpty asserts that an effect with an empty target terminates on
// the first step and stays inert afterwards.
func batchACheckEmpty(t *testing.T, fx tarang.Effect) {
	t.Helper()
	f := tarang.NewFrame(0, 0)
	fx.Init(tarang.ParseTarget("", 0, 0), 1)
	if ch, dn := fx.Step(0, f); !ch || !dn {
		t.Fatalf("first step = (%v,%v), want (true,true)", ch, dn)
	}
	if ch, dn := fx.Step(0, f); ch || !dn {
		t.Fatalf("post-done step = (%v,%v), want (false,true)", ch, dn)
	}
}

// Shared timing for the determinism helpers.
const (
	batchAText  = "amit"
	batchAStep  = 50 * time.Millisecond
	batchASteps = 4
)

// batchACheckDeterminism asserts two seeded runs produce identical mid and end
// frames.
func batchACheckDeterminism(t *testing.T, newFX func() tarang.Effect) {
	t.Helper()
	run := func(seed uint64) (mid, end string) {
		p := tarang.New(batchAText, newFX(), tarang.WithSeed(seed))
		for range batchASteps {
			p.Advance(batchAStep)
		}
		mid = p.View()
		for !p.Done() {
			p.Advance(batchAStep)
		}
		return mid, p.Frame().PlainString()
	}
	mid1, end1 := run(9)
	mid2, end2 := run(9)
	if mid1 != mid2 || end1 != end2 || end1 != batchAText {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
}

// batchACheckReset asserts a Reset followed by the same advances reproduces the
// pre-Reset frame.
func batchACheckReset(t *testing.T, newFX func() tarang.Effect) {
	t.Helper()
	p := tarang.New(batchAText, newFX(), tarang.WithSeed(9))
	for range batchASteps {
		p.Advance(batchAStep)
	}
	first := p.View()
	p.Reset()
	for range batchASteps {
		p.Advance(batchAStep)
	}
	if got := p.View(); got != first {
		t.Fatalf("view after Reset = %q, want %q", got, first)
	}
}

// batchACheckWide runs an effect to completion over wide, combining, and ZWJ
// emoji text.
func batchACheckWide(t *testing.T, newFX func() tarang.Effect) {
	t.Helper()
	for _, text := range []string{"你好", "e\u0301", "👨‍👩‍👧‍👦"} {
		p := batchADriveToDone(t, text, newFX())
		batchACheckFinal(t, p, text)
	}
}

func TestBeamsCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.Beams(effects.WithBeamsDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(200*time.Millisecond),
	)
	p.Advance(200 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the duration elapsed")
	}
	for !p.Done() {
		p.Advance(100 * time.Millisecond)
	}
	batchACheckFinal(t, p, "amit")

	buf := make([]byte, 0, 1<<10)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Beams allocs = %v, want 0", allocs)
	}
}

func TestBeamsEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Beams())
}

func TestBeamsDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Beams(effects.WithBeamsDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestBeamsWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Beams(effects.WithBeamsDuration(400 * time.Millisecond))
	})
}

func TestBeamsOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		def := effects.Beams()
		zero := effects.Beams(effects.WithBeamsDuration(0))
		fDef := tarang.NewFrame(2, 1)
		fZero := tarang.NewFrame(2, 1)
		target := tarang.ParseTarget("ab", 2, 1)
		def.Init(target, 1)
		zero.Init(target, 1)

		var doneDef, doneZero bool
		for range 600 {
			_, doneDef = def.Step(16666667*time.Nanosecond, fDef)
			_, doneZero = zero.Step(16666667*time.Nanosecond, fZero)
			if doneDef != doneZero {
				t.Fatalf("WithBeamsDuration(0) diverged from default: def=%v zero=%v", doneDef, doneZero)
			}
			if doneDef {
				break
			}
		}
		if !doneDef {
			t.Fatal("default Beams did not finish within 10s")
		}
		if fDef.PlainString() != fZero.PlainString() {
			t.Fatalf("final frame diverged: def=%q zero=%q", fDef.PlainString(), fZero.PlainString())
		}
	})

	t.Run("explicit duration scales completion", func(t *testing.T) {
		fx := effects.Beams(effects.WithBeamsDuration(2 * time.Second))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1999*time.Millisecond, f); dn {
			t.Fatal("finished before explicit 2s duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at explicit 2s duration")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("final plain = %q, want %q", got, "ab")
		}
	})

	t.Run("beam color flashes", func(t *testing.T) {
		p := tarang.New("x",
			effects.Beams(
				effects.WithBeamsDuration(time.Second),
				effects.WithBeamsColor(tarang.RGB(1, 2, 3)),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		if !strings.Contains(p.View(), "38;2;1;2;3") {
			t.Fatalf("initial view = %q, want the custom beam color", p.View())
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Beams(
				effects.WithBeamsDuration(100*time.Millisecond),
				effects.WithBeamsGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("final view = %q, want %q", got, "ab")
		}
	})
}

func BenchmarkBeams80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Beams(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
