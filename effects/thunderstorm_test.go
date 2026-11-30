package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestThunderstormCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Thunderstorm(effects.WithThunderstormDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)

	sawStorm := false
	for !p.Done() {
		p.Advance(20 * time.Millisecond)
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				switch p.Frame().At(x, y).Rune {
				case '/', '│', '╲', '╱':
					sawStorm = true
				}
			}
		}
	}
	if !sawStorm {
		t.Fatal("expected rain or lightning before the storm cleared")
	}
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
		t.Fatalf("Thunderstorm allocs = %v, want 0", allocs)
	}
}

func TestThunderstormColors(t *testing.T) {
	const text = "abcdefghijklmnopqrst"

	t.Run("rain color", func(t *testing.T) {
		rain := tarang.RGB(1, 2, 3)
		p := tarang.New(text,
			effects.Thunderstorm(
				effects.WithThunderstormDuration(time.Second),
				effects.WithThunderstormRainColor(rain),
			),
			tarang.WithSize(20, 5),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		p.Advance(200 * time.Millisecond)

		found := false
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				c := p.Frame().At(x, y)
				if (c.Rune == '/' || c.Rune == '│') && c.Style.FG == rain {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("expected rain streaks in the custom rain color")
		}
	})

	t.Run("bolt color", func(t *testing.T) {
		bolt := tarang.RGB(9, 8, 7)
		p := tarang.New(text,
			effects.Thunderstorm(
				effects.WithThunderstormDuration(time.Second),
				effects.WithThunderstormBoltColor(bolt),
			),
			tarang.WithSize(20, 5),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		// The first bolt strikes at 10% of the duration.
		p.Advance(100 * time.Millisecond)

		found := false
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				c := p.Frame().At(x, y)
				switch c.Rune {
				case '╲', '╱', '│':
					if c.Style.FG == bolt {
						found = true
					}
				}
			}
		}
		if !found {
			t.Fatal("expected a lightning bolt in the custom bolt color")
		}
	})
}

func TestThunderstormDeterminismAndReset(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Thunderstorm(effects.WithThunderstormDuration(400*time.Millisecond)),
			tarang.WithSeed(29),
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
	for !p1.Done() {
		p1.Advance(50 * time.Millisecond)
	}
	for !p2.Done() {
		p2.Advance(50 * time.Millisecond)
	}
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
	for !p3.Done() {
		p3.Advance(50 * time.Millisecond)
	}
	if got := p3.Frame().PlainString(); got != "amit" {
		t.Fatalf("post-Reset final text = %q, want %q", got, "amit")
	}
}

func TestThunderstormEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Thunderstorm()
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
			effects.Thunderstorm(effects.WithThunderstormDuration(100*time.Millisecond)),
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
			effects.Thunderstorm(effects.WithThunderstormDuration(100*time.Millisecond)),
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
			effects.Thunderstorm(effects.WithThunderstormDuration(100*time.Millisecond)),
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
			effects.Thunderstorm(effects.WithThunderstormDuration(100*time.Millisecond)),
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
		fx := effects.Thunderstorm(effects.WithThunderstormDuration(100 * time.Millisecond))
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

	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Thunderstorm(effects.WithThunderstormDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1799*time.Millisecond, f); dn {
			t.Fatal("finished before the 1800ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1800ms default duration")
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Thunderstorm(
				effects.WithThunderstormDuration(100*time.Millisecond),
				effects.WithThunderstormGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		p.Advance(100 * time.Millisecond)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func BenchmarkThunderstorm80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Thunderstorm(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
