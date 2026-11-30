---
id: T07
title: Wipe and Slide effects
branch: feat/m3-wipe-slide
depends: [T05T, T05P]
effort: high
parallel_safe: true
---
## Goal
Implement clean-room `Wipe` and `Slide` effects in `effects/` with zero steady-state allocations, deterministic behavior, and golden tests.

## Contract
`docs/ARCHITECTURE.md` §2.6, §7; `docs/API.md`; ADR-0006.

## Files
- create `effects/wipe.go`: `Wipe(opts ...WipeOption) tarang.Effect`, `WipeOption`, `WithWipeDuration(d time.Duration)`, `WithWipeDirection(dir Direction)`, `WithWipeEase(fn ease.Func)`, `WithWipeGradient(g tarang.Gradient)`
- create `effects/wipe_test.go`: acceptance tests below, golden checks, edge cases, zero-alloc test
- create `effects/slide.go`: `Slide(opts ...SlideOption) tarang.Effect`, `SlideOption`, `WithSlideDuration(d time.Duration)`, `WithSlideDirection(dir Direction)`, `WithSlideEase(fn ease.Func)`, `WithSlideStagger(d time.Duration)`, `WithSlideGradient(g tarang.Gradient)`
- create `effects/slide_test.go`: acceptance tests below, golden checks, edge cases, zero-alloc test

## Behavior
1. **`Wipe`**:
   - Defaults: `duration = 800ms`, `dir = LeftToRight`, `easeFn = ease.InOutQuad`, `gradient = defaultGradient()`. Ignore `duration <= 0` or `easeFn == nil`.
   - In `Init`, precompute `norm[i] = dirNorm(g.X, g.Y, target.Width, target.Height, dir)` for every glyph `g`.
   - If `len(target.Glyphs) == 0`, `Step` clears `dst` and returns `(true, true)` on first call (`(false, true)` thereafter).
   - In `Step(dt, dst)`: `p := easeFn(clamp(elapsed/duration, 0, 1))`; clear `dst`; for each glyph with `norm[i] <= p`, compute edge highlight factor `edge := clamp((p - norm[i]) / 0.15, 0, 1)`, `fc := finalColor(gradient, g.X, g.Y, target.Width, target.Height, dir)`, blend `RGB(255,255,255).Lerp(fc, edge)` (or zero `Style{}` if `len(gradient.Stops) == 0`), draw glyph at `(g.X, g.Y)`. Done when `elapsed >= duration` (all glyphs rendered with exact `fc`).
2. **`Slide`**:
   - Defaults: `duration = 900ms`, `dir = LeftToRight`, `easeFn = ease.OutCubic`, `stagger = 40ms`, `gradient = defaultGradient()`. Ignore `duration <= 0`, `stagger < 0`, or `easeFn == nil`.
   - If `len(target.Glyphs) == 0`, `Step` clears `dst` and returns `(true, true)` on first call (`(false, true)` thereafter).
   - In `Init`, group stagger delay by row (`g.Y` for horizontal directions) or column (`g.X` for vertical; `g.X+g.Y` for diagonal). Compute start coordinate off-edge:
     - `LeftToRight`: `startX = g.X - target.Width`, `startY = g.Y`
     - `RightToLeft`: `startX = g.X + target.Width`, `startY = g.Y`
     - `TopToBottom`: `startX = g.X`, `startY = g.Y - target.Height`
     - `BottomToTop`: `startX = g.X`, `startY = g.Y + target.Height`
     - `Diagonal`: `startX = g.X - target.Width`, `startY = g.Y - target.Height`
   - Total duration = `maxDelay + duration`. Each glyph interpolates `curX = int(math.Round(lerp(startX, g.X, easeFn(localT))))`, `curY = ...` with `Style{FG: finalColor(gradient, g.X, g.Y, target.Width, target.Height, dir)}`; draw if inside frame bounds. When `elapsed >= totalDuration`, draw all glyphs at exact `(g.X, g.Y)` and return `(true, true)`.

## Acceptance tests
```go
// effects/wipe_test.go
package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
	"github.com/vyrx-dev/tarang/effects"
)

func TestWipeLeftToRightAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Wipe(
			effects.WithWipeDuration(400*time.Millisecond),
			effects.WithWipeDirection(effects.LeftToRight),
			effects.WithWipeEase(ease.Linear),
			effects.WithWipeGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	if got := p.View(); got != "a   " {
		t.Fatalf("t=0 wipe = %q, want %q", got, "a   ")
	}
	p.Advance(200 * time.Millisecond) // p=0.5 -> norms 0, 0.333 <= 0.5 -> "am  "
	if got := p.View(); got != "am  " {
		t.Fatalf("t=200ms wipe = %q, want %q", got, "am  ")
	}
	p.Advance(200 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q", p.Done(), p.View())
	}
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Wipe allocs = %v, want 0", allocs)
	}
}
```
Include analogous `TestSlideSettlementAndZeroAlloc` in `effects/slide_test.go` verifying off-edge start at `t=0`, movement at midpoint, exact `"amit"` at completion, and `0 allocs/op`.

## Benchmarks and budgets
`BenchmarkWipe80x24`, `BenchmarkSlide80x24`: `0 allocs/op`, `<= 250,000 ns/op`.

## Dependencies
None.

## Commits
1. `feat(effects): add Wipe effect`: `effects/wipe.go`, `effects/wipe_test.go`
2. `feat(effects): add Slide effect`: `effects/slide.go`, `effects/slide_test.go`

## Verify
`go test ./effects -run 'TestWipe|TestSlide' -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No edits to `effects/common.go` or other effects.
