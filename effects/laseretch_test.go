package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestLaserEtchCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.LaserEtch(effects.WithLaserEtchDuration(400*time.Millisecond)),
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
		t.Fatalf("LaserEtch allocs = %v, want 0", allocs)
	}
}

func TestLaserEtchEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.LaserEtch())
}

func TestLaserEtchDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.LaserEtch(effects.WithLaserEtchDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestLaserEtchWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.LaserEtch(effects.WithLaserEtchDuration(400 * time.Millisecond))
	})
}

func TestLaserEtchOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.LaserEtch(effects.WithLaserEtchDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1599*time.Millisecond, f); dn {
			t.Fatal("finished before the 1600ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1600ms default duration")
		}
	})

	t.Run("beam color is drawn", func(t *testing.T) {
		p := tarang.New("ab",
			effects.LaserEtch(
				effects.WithLaserEtchDuration(time.Second),
				effects.WithLaserEtchBeamColor(tarang.RGB(1, 2, 3)),
			),
			tarang.WithMaxStep(2*time.Second),
		)
		if !strings.Contains(p.View(), "38;2;1;2;3") {
			t.Fatalf("initial view = %q, want the custom beam color", p.View())
		}
	})

	t.Run("row-by-row etching", func(t *testing.T) {
		p := tarang.New("ab\ncd",
			effects.LaserEtch(effects.WithLaserEtchDuration(time.Second)),
			tarang.WithMaxStep(2*time.Second),
		)
		p.Advance(400 * time.Millisecond)
		if got := p.Frame().At(0, 0).Rune; got != 'a' {
			t.Fatalf("first row first cell = %q, want %q", got, 'a')
		}
		if got := p.Frame().At(1, 0).Rune; got != '+' {
			t.Fatalf("first row second cell = %q, want a cooling spark %q", got, '+')
		}
		if got := p.Frame().At(0, 1).Rune; got != ' ' {
			t.Fatalf("second row first cell = %q, want blank", got)
		}
		if got := p.Frame().At(1, 1).Rune; got != ' ' {
			t.Fatalf("second row second cell = %q, want blank", got)
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.LaserEtch(
				effects.WithLaserEtchDuration(100*time.Millisecond),
				effects.WithLaserEtchGradient(tarang.Gradient{}),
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

func BenchmarkLaserEtch80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.LaserEtch(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
