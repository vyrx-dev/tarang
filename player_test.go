package tarang

import (
	"strings"
	"testing"
	"time"
)

func TestPlayerIdleZeroCost(t *testing.T) {
	fx := &stubEffect{ch: 'X', x: 0, target: 2}
	p := New("hi", fx, WithMaxStep(50*time.Millisecond))
	if p.Done() || p.Elapsed() != 0 {
		t.Fatalf("initial state done=%v elapsed=%v", p.Done(), p.Elapsed())
	}
	if p.Advance(0) || p.Advance(-time.Second) {
		t.Fatal("dt <= 0 must return false")
	}
	p.Pause()
	if p.Advance(20 * time.Millisecond) {
		t.Fatal("paused Advance must return false")
	}
	p.Resume()
	p.Advance(200 * time.Millisecond) // clamped to 50ms
	if p.Elapsed() != 50*time.Millisecond {
		t.Fatalf("elapsed = %v, want 50ms clamp", p.Elapsed())
	}
	p.Advance(20 * time.Millisecond)
	if !p.Done() {
		t.Fatal("expected Done() after 2 steps")
	}
	_ = p.View() // populate cache
	allocsView := testing.AllocsPerRun(100, func() { _ = p.View() })
	allocsAdv := testing.AllocsPerRun(100, func() { _ = p.Advance(16 * time.Millisecond) })
	if allocsView != 0 || allocsAdv != 0 {
		t.Fatalf("idle allocs: view=%v advance=%v, want 0", allocsView, allocsAdv)
	}
}

func TestPlayerViewAllocs(t *testing.T) {
	fx := &stubEffect{ch: 'X', x: 0, target: 1000}
	p := New("hi", fx, WithSize(80, 24))
	_ = p.View() // warmup scratch buffer
	allocs := testing.AllocsPerRun(50, func() {
		p.Advance(16 * time.Millisecond)
		_ = p.View()
	})
	if allocs > 1 {
		t.Fatalf("dirty View() allocs = %v, want <= 1", allocs)
	}
}

func TestPlayerReducedMotion(t *testing.T) {
	fx := &stubEffect{ch: 'X', x: 0, target: 10}
	p := New("amit", fx, WithReducedMotion(true))
	if !p.Done() {
		t.Fatal("reduced motion must start Done")
	}
	if got := p.View(); got != "amit" {
		t.Fatalf("reduced motion view = %q, want %q", got, "amit")
	}
}

func TestPlayerDefaults(t *testing.T) {
	p := New("ab\ncd", &stubEffect{ch: 'X', x: 0, target: 10})
	if p.Done() || p.Paused() || p.Elapsed() != 0 {
		t.Fatalf("initial state done=%v paused=%v elapsed=%v", p.Done(), p.Paused(), p.Elapsed())
	}
	if w, h := p.Size(); w != 2 || h != 2 {
		t.Fatalf("size = %dx%d, want 2x2", w, h)
	}
	if p.profile != ProfileTrueColor {
		t.Fatalf("profile = %v, want ProfileTrueColor", p.profile)
	}
	if p.seed != 1 {
		t.Fatalf("seed = %d, want 1", p.seed)
	}
	if p.maxStep != defaultMaxStep {
		t.Fatalf("maxStep = %v, want %v", p.maxStep, defaultMaxStep)
	}
	if got := p.View(); got != "X \n  " {
		t.Fatalf("initial view = %q, want %q", got, "X \n  ")
	}
}

func TestPlayerPauseResume(t *testing.T) {
	p := New("hi", &stubEffect{ch: 'X', x: 0, target: 5})
	p.Pause()
	if !p.Paused() {
		t.Fatal("Pause must report Paused")
	}
	if p.Advance(10 * time.Millisecond) {
		t.Fatal("paused Advance must return false")
	}
	if p.Elapsed() != 0 {
		t.Fatalf("paused elapsed = %v, want 0", p.Elapsed())
	}
	p.Resume()
	if p.Paused() {
		t.Fatal("Resume must clear Paused")
	}
	if !p.Advance(10 * time.Millisecond) {
		t.Fatal("running Advance must report a change")
	}
	if p.Elapsed() != 10*time.Millisecond {
		t.Fatalf("elapsed = %v, want 10ms", p.Elapsed())
	}
}

func TestPlayerReset(t *testing.T) {
	fx := &stubEffect{ch: 'X', x: 0, target: 2}
	p := New("hi", fx)
	p.Advance(time.Millisecond)
	p.Advance(time.Millisecond)
	if !p.Done() {
		t.Fatal("expected Done before Reset")
	}
	p.Reset()
	if p.Done() || p.Elapsed() != 0 || fx.steps != 0 {
		t.Fatalf("reset state done=%v elapsed=%v steps=%d", p.Done(), p.Elapsed(), fx.steps)
	}
	if got := p.View(); got != "X " {
		t.Fatalf("reset view = %q, want %q", got, "X ")
	}
	if !p.Advance(time.Millisecond) || p.Done() {
		t.Fatal("one step after reset must not finish")
	}
	if !p.Advance(time.Millisecond) || !p.Done() {
		t.Fatal("second step after reset must finish")
	}
}

func TestPlayerResize(t *testing.T) {
	t.Run("running restarts effect", func(t *testing.T) {
		fx := &stubEffect{ch: 'X', x: 0, target: 5}
		p := New("hi", fx)
		p.Advance(time.Millisecond)
		p.Pause()

		p.Resize(4, 2)
		if p.Done() || p.Elapsed() != 0 || fx.steps != 0 {
			t.Fatalf("resize state done=%v elapsed=%v steps=%d", p.Done(), p.Elapsed(), fx.steps)
		}
		if w, h := p.Size(); w != 4 || h != 2 {
			t.Fatalf("size = %dx%d, want 4x2", w, h)
		}
		if !p.Paused() {
			t.Fatal("Resize must preserve paused")
		}
		if got := p.View(); got != "X   \n    " {
			t.Fatalf("view = %q, want %q", got, "X   \n    ")
		}
	})

	t.Run("done redraws static text", func(t *testing.T) {
		p := New("hi", &stubEffect{ch: 'X', x: 0, target: 1}, WithSize(2, 1))
		p.Advance(time.Millisecond)
		p.Resize(4, 1)
		if !p.Done() {
			t.Fatal("resized finished player must stay Done")
		}
		if got := p.View(); got != "hi  " {
			t.Fatalf("view = %q, want %q", got, "hi  ")
		}
	})

	t.Run("non-positive restores natural size", func(t *testing.T) {
		p := New("hello", &stubEffect{ch: 'X', x: 0, target: 5}, WithSize(2, 1))
		p.Resize(0, 0)
		if w, h := p.Size(); w != 5 || h != 1 {
			t.Fatalf("size = %dx%d, want 5x1", w, h)
		}
	})
}

func TestPlayerSetText(t *testing.T) {
	fx := &stubEffect{ch: 'X', x: 0, target: 5}
	p := New("hi", fx)
	p.Advance(time.Millisecond)

	p.SetText("longer")
	if p.Done() || p.Elapsed() != 0 || fx.steps != 0 {
		t.Fatalf("set text state done=%v elapsed=%v steps=%d", p.Done(), p.Elapsed(), fx.steps)
	}
	if w, h := p.Size(); w != 6 || h != 1 {
		t.Fatalf("size = %dx%d, want 6x1", w, h)
	}
	if got := p.View(); got != "X     " {
		t.Fatalf("view = %q, want %q", got, "X     ")
	}

	p.Pause()
	p.SetText("ok")
	if !p.Paused() {
		t.Fatal("SetText must preserve paused")
	}
}

func TestPlayerSetTextReducedMotion(t *testing.T) {
	p := New("amit", &stubEffect{ch: 'X', x: 0, target: 5}, WithReducedMotion(true))
	p.SetText("ok")
	if !p.Done() {
		t.Fatal("reduced motion SetText must stay Done")
	}
	if got := p.View(); got != "ok" {
		t.Fatalf("view = %q, want %q", got, "ok")
	}
}

func TestPlayerNilEffect(t *testing.T) {
	p := New("hi", nil)
	if !p.Done() || p.View() != "hi" {
		t.Fatalf("nil effect player done=%v view=%q", p.Done(), p.View())
	}
	p.Reset()
	if !p.Done() || p.View() != "hi" {
		t.Fatalf("reset nil effect player done=%v view=%q", p.Done(), p.View())
	}
	p.Resize(3, 1)
	if !p.Done() || p.View() != "hi " {
		t.Fatalf("resized nil effect player done=%v view=%q", p.Done(), p.View())
	}
}

func TestPlayerMaxStepIgnoresNonPositive(t *testing.T) {
	tests := []struct {
		name string
		opt  Option
		want time.Duration
	}{
		{"zero keeps default", WithMaxStep(0), defaultMaxStep},
		{"negative keeps default", WithMaxStep(-time.Second), defaultMaxStep},
		{"positive applies", WithMaxStep(25 * time.Millisecond), 25 * time.Millisecond},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := New("hi", &stubEffect{ch: 'X', x: 0, target: 100}, tc.opt)
			p.Advance(200 * time.Millisecond)
			if p.Elapsed() != tc.want {
				t.Fatalf("elapsed = %v, want %v", p.Elapsed(), tc.want)
			}
		})
	}
}

func TestPlayerSeedAndBaseStyle(t *testing.T) {
	fx := &seedEffect{}
	p := New("hi", fx, WithSeed(42))
	if fx.seed != 42 {
		t.Fatalf("seed = %d, want 42", fx.seed)
	}
	if !p.Done() {
		t.Fatal("seedEffect finishes on its first step")
	}

	styled := New("hi", nil, WithReducedMotion(true), WithBaseStyle(Style{}.WithAttr(AttrBold)))
	got := styled.View()
	if !strings.Contains(got, "\x1b[1m") || !strings.Contains(got, "hi") {
		t.Fatalf("styled view = %q, want bold hi", got)
	}
}

func TestPlayerRenderHelpers(t *testing.T) {
	p := New("hi", nil, WithReducedMotion(true))
	view := p.View()

	if got := string(p.AppendANSI(nil)); got != view {
		t.Fatalf("AppendANSI = %q, want %q", got, view)
	}
	if got := string(p.AppendANSI([]byte(">"))); got != ">"+view {
		t.Fatalf("AppendANSI prefix = %q, want %q", got, ">"+view)
	}

	var b strings.Builder
	n, err := p.WriteANSI(&b)
	if err != nil || n != len(view) || b.String() != view {
		t.Fatalf("WriteANSI = (%d, %v) %q, want (%d, nil) %q", n, err, b.String(), len(view), view)
	}
}

func BenchmarkPlayerViewCached(b *testing.B) {
	p := New("hi", &stubEffect{ch: 'X', x: 0, target: 1}, WithSize(80, 24))
	p.Advance(time.Millisecond)
	if !p.Done() {
		b.Fatal("player must be done to measure cached views")
	}
	_ = p.View()

	b.ReportAllocs()
	for b.Loop() {
		_ = p.View()
	}
}

func BenchmarkPlayerAdvanceIdle(b *testing.B) {
	p := New("hi", &stubEffect{ch: 'X', x: 0, target: 1})
	p.Advance(time.Millisecond)
	if !p.Done() {
		b.Fatal("player must be done to measure idle advances")
	}

	b.ReportAllocs()
	for b.Loop() {
		_ = p.Advance(16 * time.Millisecond)
	}
}

func BenchmarkPlayerViewDirty80x24(b *testing.B) {
	p := New(strings.Repeat("a", 80), &stubEffect{ch: 'X', x: 0, target: 1 << 30}, WithSize(80, 24))

	b.ReportAllocs()
	for b.Loop() {
		p.Advance(16 * time.Millisecond)
		_ = p.View()
	}
}
