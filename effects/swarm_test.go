package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestSwarmCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Swarm(effects.WithSwarmDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)
	if got := p.View(); got != "    " {
		t.Fatalf("start view = %q, want %q", got, "    ")
	}

	for !p.Done() {
		p.Advance(20 * time.Millisecond)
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
		t.Fatalf("Swarm allocs = %v, want 0", allocs)
	}
}

func TestSwarmFlightColor(t *testing.T) {
	flight := tarang.RGB(4, 5, 6)
	p := tarang.New("abcdefgh",
		effects.Swarm(
			effects.WithSwarmDuration(400*time.Millisecond),
			effects.WithSwarmColor(flight),
		),
		tarang.WithMaxStep(100*time.Millisecond),
	)

	found := false
	for !p.Done() && !found {
		p.Advance(10 * time.Millisecond)
		found = frameHasColor(p.Frame(), flight)
	}
	if !found {
		t.Fatal("expected a glyph in the custom swarm flash color during flight")
	}
}

func TestSwarmDeterminismAndReset(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Swarm(effects.WithSwarmDuration(400*time.Millisecond)),
			tarang.WithSeed(31),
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

func TestSwarmEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Swarm()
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
			effects.Swarm(effects.WithSwarmDuration(100*time.Millisecond)),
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
			effects.Swarm(effects.WithSwarmDuration(100*time.Millisecond)),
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
			effects.Swarm(effects.WithSwarmDuration(100*time.Millisecond)),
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
			effects.Swarm(effects.WithSwarmDuration(100*time.Millisecond)),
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
		fx := effects.Swarm(effects.WithSwarmDuration(100 * time.Millisecond))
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

	t.Run("zero duration keeps native 60 FPS timing", func(t *testing.T) {
		newPlayer := func(fx tarang.Effect) *tarang.Player {
			return tarang.New("amit", fx,
				tarang.WithSeed(7),
				tarang.WithColorProfile(tarang.ProfileNone),
				tarang.WithMaxStep(time.Second),
			)
		}
		def := newPlayer(effects.Swarm())
		zero := newPlayer(effects.Swarm(effects.WithSwarmDuration(0)))
		for step := 0; ; step++ {
			if def.Done() != zero.Done() {
				t.Fatalf("step %d: done default=%v zero=%v", step, def.Done(), zero.Done())
			}
			if def.View() != zero.View() {
				t.Fatalf("step %d: views differ", step)
			}
			if def.Done() {
				break
			}
			if step > 4000 {
				t.Fatal("effect did not finish")
			}
			def.Advance(time.Second / 60)
			zero.Advance(time.Second / 60)
		}
		if got := def.Frame().PlainString(); got != "amit" {
			t.Fatalf("final text = %q, want %q", got, "amit")
		}
	})

	t.Run("explicit duration scales the timeline", func(t *testing.T) {
		d := 300 * time.Millisecond
		p := tarang.New("amit",
			effects.Swarm(effects.WithSwarmDuration(d)),
			tarang.WithSeed(1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(d),
		)
		p.Advance(d - time.Millisecond)
		if p.Done() {
			t.Fatal("finished before the explicit duration")
		}
		p.Advance(time.Millisecond)
		if !p.Done() {
			t.Fatal("did not finish at the explicit duration")
		}
		if got := p.Frame().PlainString(); got != "amit" {
			t.Fatalf("final text = %q, want %q", got, "amit")
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		d := 300 * time.Millisecond
		p := tarang.New("ab",
			effects.Swarm(
				effects.WithSwarmDuration(d),
				effects.WithSwarmGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(d),
		)
		p.Advance(d)
		if !p.Done() {
			t.Fatal("effect did not finish")
		}
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})
}

func TestSwarmOptions(t *testing.T) {
	t.Run("custom gradient settles", func(t *testing.T) {
		d := 300 * time.Millisecond
		g := tarang.NewGradient(tarang.RGB(7, 6, 5))
		p := tarang.New("ab",
			effects.Swarm(effects.WithSwarmDuration(d), effects.WithSwarmGradient(g)),
			tarang.WithSeed(1),
			tarang.WithMaxStep(d),
		)
		p.Advance(d)
		if !p.Done() {
			t.Fatal("effect did not finish")
		}
		if !strings.Contains(p.View(), "38;2;7;6;5") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})
}

func BenchmarkSwarm80x24(b *testing.B) {
	benchmarkBatchF(b, effects.Swarm())
}
