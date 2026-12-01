package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// driveFrames renders every frame of fx at the native 60 FPS tick rate and
// returns the rendered views, including the initial frame.
func driveFrames(t *testing.T, fx tarang.Effect, width, height int) []string {
	t.Helper()
	p := tarang.New("amit", fx,
		tarang.WithSeed(1),
		tarang.WithSize(width, height),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(time.Second),
	)
	views := []string{p.View()}
	for range 2000 {
		if p.Done() {
			return views
		}
		p.Advance(time.Second / 60)
		views = append(views, p.View())
	}
	t.Fatal("effect did not finish")
	return nil
}

func TestSmokeCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Smoke(),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(100*time.Millisecond),
	)

	sawSmoke := false
	for !p.Done() {
		p.Advance(20 * time.Millisecond)
		for y := range p.Frame().Height() {
			for x := range p.Frame().Width() {
				switch p.Frame().At(x, y).Rune {
				case '░', '▒', '▓':
					sawSmoke = true
				}
			}
		}
	}
	if !sawSmoke {
		t.Fatal("expected billowing smoke glyphs before the font colorized")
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
		t.Fatalf("Smoke allocs = %v, want 0", allocs)
	}
}

func TestSmokeNativeTimingMatchesDefault(t *testing.T) {
	def := driveFrames(t, effects.Smoke(), 4, 1)
	zero := driveFrames(t, effects.Smoke(effects.WithSmokeDuration(0)), 4, 1)
	if len(def) != len(zero) {
		t.Fatalf("default frames = %d, WithSmokeDuration(0) frames = %d; want equal", len(def), len(zero))
	}
	for i := range def {
		if def[i] != zero[i] {
			t.Fatalf("frame %d differs between default and zero duration", i)
		}
	}
}

func TestSmokeDurationScaling(t *testing.T) {
	fx := effects.Smoke(effects.WithSmokeDuration(500 * time.Millisecond))
	f := tarang.NewFrame(8, 1)
	fx.Init(tarang.ParseTarget("abcdefgh", 8, 1), 1)
	if ch, dn := fx.Step(0, f); !ch || dn {
		t.Fatalf("first step = (%v,%v), want (true,false)", ch, dn)
	}
	if _, dn := fx.Step(250*time.Millisecond, f); dn {
		t.Fatal("finished before half the configured duration")
	}
	if _, dn := fx.Step(249*time.Millisecond, f); dn {
		t.Fatal("finished before the configured duration")
	}
	if _, dn := fx.Step(time.Millisecond, f); !dn {
		t.Fatal("did not finish at the configured duration")
	}
	if got := f.PlainString(); got != "abcdefgh" {
		t.Fatalf("final frame = %q, want %q", got, "abcdefgh")
	}
}

func TestSmokeDeterminismAndReset(t *testing.T) {
	newPlayer := func() *tarang.Player {
		return tarang.New("amit",
			effects.Smoke(effects.WithSmokeDuration(400*time.Millisecond)),
			tarang.WithSeed(17),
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

func TestSmokeEdgeCases(t *testing.T) {
	t.Run("empty text", func(t *testing.T) {
		fx := effects.Smoke()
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
		fx := effects.Smoke()
		f := tarang.NewFrame(1, 1)
		fx.Init(tarang.ParseTarget("x", 1, 1), 1)
		ch, dn := fx.Step(0, f)
		if !ch || dn {
			t.Fatalf("first step = (%v,%v), want (true,false)", ch, dn)
		}
		for !dn {
			_, dn = fx.Step(time.Second/60, f)
		}
		if got := f.PlainString(); got != "x" {
			t.Fatalf("final frame = %q, want %q", got, "x")
		}
	})

	t.Run("wide cjk emoji", func(t *testing.T) {
		batchFCheckWide(t, effects.Smoke())
	})

	t.Run("tiny bounds", func(t *testing.T) {
		p := tarang.New("amit",
			effects.Smoke(),
			tarang.WithSize(1, 1),
			tarang.WithColorProfile(tarang.ProfileNone),
			tarang.WithMaxStep(100*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "a" {
			t.Fatalf("final view = %q, want %q", got, "a")
		}
	})

	t.Run("post-done steps keep the final frame", func(t *testing.T) {
		fx := effects.Smoke()
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		fx.Step(0, f)
		for i := range 200 {
			if _, dn := fx.Step(time.Second/60, f); dn {
				break
			}
			if i == 199 {
				t.Fatal("effect did not finish")
			}
		}
		if _, dn := fx.Step(time.Second, f); !dn {
			t.Fatal("post-done step must stay done")
		}
		if got := f.PlainString(); got != "ab" {
			t.Fatalf("post-done frame = %q, want %q", got, "ab")
		}
	})
}

func TestSmokeOptions(t *testing.T) {
	t.Run("starting color tints idle text", func(t *testing.T) {
		start := tarang.RGB(1, 2, 3)
		fx := effects.Smoke(effects.WithSmokeColor(start))
		f := tarang.NewFrame(6, 1)
		fx.Init(tarang.ParseTarget("abcdef", 6, 1), 1)
		fx.Step(0, f)
		if !frameHasColor(f, start) {
			t.Fatal("idle glyphs were not drawn in the starting color")
		}
	})

	t.Run("custom gradient settles", func(t *testing.T) {
		g := tarang.NewGradient(tarang.RGB(9, 8, 7))
		p := tarang.New("ab",
			effects.Smoke(effects.WithSmokeGradient(g)),
			tarang.WithSeed(1),
			tarang.WithMaxStep(3*time.Second),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if !strings.Contains(p.View(), "38;2;9;8;7") {
			t.Fatalf("final view missing custom gradient: %q", p.View())
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Smoke(effects.WithSmokeGradient(tarang.Gradient{})),
			tarang.WithMaxStep(3*time.Second),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("settled view contains ANSI: %q", p.View())
		}
	})

	t.Run("unset starting color leaves idle glyphs unstyled", func(t *testing.T) {
		fx := effects.Smoke(effects.WithSmokeColor(tarang.Color{}))
		f := tarang.NewFrame(6, 1)
		fx.Init(tarang.ParseTarget("abcdef", 6, 1), 1)
		fx.Step(0, f)
		idle := 0
		for y := range f.Height() {
			for x := range f.Width() {
				c := f.At(x, y)
				switch c.Rune {
				case '░', '▒', '▓':
					continue
				}
				idle++
				if !c.Style.IsZero() {
					t.Fatalf("idle glyph at (%d,%d) is styled: %+v", x, y, c.Style)
				}
			}
		}
		if idle == 0 {
			t.Fatal("expected at least one idle glyph on the first frame")
		}
	})
}

func BenchmarkSmoke80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Smoke(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
