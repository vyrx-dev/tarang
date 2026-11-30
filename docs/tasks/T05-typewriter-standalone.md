---
id: T05
title: Typewriter effect and standalone example
branch: feat/m1-typewriter
depends: [T04]
effort: high
parallel_safe: false
---
## Goal
Implement shared `effects` helpers, the `Typewriter` effect (completing the first end-to-end vertical slice), and the standalone runnable example.

## Contract
`docs/ARCHITECTURE.md` §2.6, §7; `docs/API.md`; ADR-0006.

## Files
- create `effects/common.go`: `Direction` constants, `defaultGradient()`, shared helper `finalColor(g tarang.Gradient, x, y, w, h int, dir Direction) tarang.Color`, `newRNG(seed uint64) *rand.Rand`
- create `effects/typewriter.go`: `Typewriter`, `TypewriterOption`, `WithTypewriterDuration`, `WithTypewriterCursor`, `WithTypewriterGradient`
- create `effects/typewriter_test.go`: acceptance tests below, golden ANSI fixture, edge cases, zero-alloc test, and 80x24 benchmark
- create `examples/standalone/main.go`: concise runnable standalone demo animating `"amit"`

## Behavior
1. `defaultGradient()` returns `tarang.NewGradient(tarang.MustHex("#38bdf8"), tarang.MustHex("#818cf8"), tarang.MustHex("#f472b6"))`.
2. `newRNG(seed)` returns `rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))`.
3. `Typewriter` defaults: `duration = 800 * time.Millisecond`, `cursor = '▌'`, `gradient = defaultGradient()`.
4. `WithTypewriterDuration(d)`: ignore `d <= 0`. `WithTypewriterCursor(r)`: `0` disables cursor. `WithTypewriterGradient(g)`: empty gradient falls back to unstyled glyphs.
5. Algorithm (O(N), 0 allocs in `Step`):
   - If `len(target.Glyphs) == 0`, `Step` clears `dst` and returns `(changedOnce, true)`.
   - Compute `progress = clamp(elapsed / duration, 0, 1)`.
   - `revealed = int(math.Floor(progress * float64(n)))` (at `elapsed >= duration`, `revealed = n` and `done = true`).
   - Track `lastRevealed` (initialized to `-1`) so if `revealed == lastRevealed` and `!done`, `Step` skips redraw and returns `(false, false)`.
   - Otherwise clear `dst`, draw `target.Glyphs[0:revealed]` at `(g.X, g.Y)` with `Style{FG: gradient.At(float64(g.Index)/max(1, n-1))}` (or zero style if gradient empty).
   - While `!done && cursor != 0 && revealed < n`, draw `cursor` at `(target.Glyphs[revealed].X, target.Glyphs[revealed].Y)` with `Style{FG: gradient.At(float64(revealed)/max(1, n-1))}`.
   - When `done == true`, draw all `n` target glyphs without cursor and return `(true, true)`.

## Acceptance tests
```go
// effects/typewriter_test.go
package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestTypewriterProgressionAndCompletion(t *testing.T) {
	p := tarang.New("amit",
		effects.Typewriter(
			effects.WithTypewriterDuration(400*time.Millisecond),
			effects.WithTypewriterCursor('_'),
			effects.WithTypewriterGradient(tarang.Gradient{}),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	if got := p.View(); got != "_   " {
		t.Fatalf("t=0 view = %q, want %q", got, "_   ")
	}
	p.Advance(100 * time.Millisecond)
	if got := p.View(); got != "a_  " {
		t.Fatalf("t=100ms view = %q, want %q", got, "a_  ")
	}
	p.Advance(100 * time.Millisecond)
	if got := p.View(); got != "am_ " {
		t.Fatalf("t=200ms view = %q, want %q", got, "am_ ")
	}
	p.Advance(200 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "amit")
	}
	p.Reset()
	if p.Done() || p.View() != "_   " {
		t.Fatalf("after Reset: done=%v view=%q", p.Done(), p.View())
	}
}

func TestTypewriterZeroAlloc(t *testing.T) {
	p := tarang.New("amit\ntarang animation", effects.Typewriter())
	buf := make([]byte, 0, 4096)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Typewriter step+render allocs = %v, want 0", allocs)
	}
}
```

## Benchmarks and budgets
`BenchmarkTypewriter80x24`: `0 allocs/op`, `<= 250,000 ns/op`.

## Dependencies
None.

## Commits
1. `feat(effects): add shared helpers and Typewriter effect`: `effects/common.go`, `effects/typewriter.go`, `effects/typewriter_test.go`
2. `docs(examples): add standalone example`: `examples/standalone/main.go`

## Verify
`go test ./effects -run TestTypewriter -race -count=1` passes; `go build ./examples/standalone` succeeds; `./scripts/gate.sh` passes.

## Out of scope
No other effects (`Wipe`, `Slide`, etc.) and no Bubble Tea adapter yet.
