---
id: T08
title: Decrypt and Rain effects
branch: feat/m3-decrypt-rain
depends: [T05T, T05P]
effort: high
parallel_safe: true
---
## Goal
Implement clean-room `Decrypt` and `Rain` effects in `effects/` using seeded `math/rand/v2.PCG`, zero steady-state allocations, and deterministic tests.

## Contract
`docs/ARCHITECTURE.md` §2.6, §7; `docs/API.md`; ADR-0006.

## Files
- create `effects/decrypt.go`: `Decrypt(opts ...DecryptOption) tarang.Effect`, `DecryptOption`, `WithDecryptDuration(d time.Duration)`, `WithDecryptSymbols(symbols []rune)`, `WithDecryptRate(d time.Duration)`, `WithDecryptGradient(g tarang.Gradient)`
- create `effects/decrypt_test.go`: acceptance tests below, determinism check, edge cases, zero-alloc test
- create `effects/rain.go`: `Rain(opts ...RainOption) tarang.Effect`, `RainOption`, `WithRainDuration(d time.Duration)`, `WithRainEase(fn ease.Func)`, `WithRainDropColor(c tarang.Color)`, `WithRainGradient(g tarang.Gradient)`
- create `effects/rain_test.go`: acceptance tests below, determinism check, edge cases, zero-alloc test

## Behavior
1. **`Decrypt`**:
   - Defaults: `duration = 1200ms`, `symbols = []rune("!@#$%^&*0123456789ABCDEFabcdef<>?/")`, `rate = 45ms`, `gradient = defaultGradient()`. Ignore `duration <= 0`, `rate <= 0`, or `len(symbols) == 0`.
   - In `Init(target, seed)`: store `target`, `seed`; preallocate `lockAt` and `curSym` (`len = n = len(target.Glyphs)`), plus `d.scramblePCG = rand.NewPCG(0, 0)` and `d.scrambleRNG = rand.New(d.scramblePCG)`. Using `lockRNG := newRNG(seed)` (separate from scramble RNG!), shuffle indices `0..n-1` into `order`: if `n == 1`, `lockAt[0] = duration`; if `n > 1`, `lockAt[order[k]] = duration/4 + time.Duration(float64(duration*3/4)*float64(k)/float64(n-1))`. Then call `d.Reset()`.
   - `Reset()`: re-seed in place via `d.scramblePCG.Seed(d.seed^0x5555555555555555, d.seed^0x9e3779b97f4a7c15)` (0 allocs!), set `d.elapsed = 0`, `d.scrambleAccum = 0`, `d.done = false`, and initialize every `d.curSym[i] = symbols[d.scrambleRNG.IntN(len(symbols))]`. Calling `Init` then `Reset()` produces 100% identical scramble sequences with 0 allocations.
   - In `Step(dt, dst)`:
     - If `len(target.Glyphs) == 0`: clear `dst`, mark `done = true`, return `(true, true)` on first call and `(false, true)` thereafter.
     - Advance `elapsed += dt` and `scrambleAccum += dt`. While `scrambleAccum >= rate`, subtract `rate` and assign `curSym[i] = symbols[scrambleRNG.IntN(len(symbols))]` for each unlocked glyph (`elapsed < lockAt[i]`).
     - Clear `dst`: unlocked glyphs draw `curSym[i]` with `Style{FG: RGB(100, 120, 140)}` (or zero `Style{}` if `len(gradient.Stops) == 0`) at `(g.X, g.Y)` width 1; locked glyphs (`elapsed >= lockAt[i]`) draw target `g` with `Style{FG: finalColor(gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)}`.
     - Set `done = elapsed >= duration` and return `(true, done)`.
2. **`Rain`**:
   - Defaults: `duration = 1200ms`, `easeFn = ease.OutQuad`, `dropColor = tarang.MustHex("#38bdf8")`, `gradient = defaultGradient()`. Ignore `duration <= 0` or `easeFn == nil`.
   - In `Init(target, seed)`: seed `rng := newRNG(seed)`; preallocate per-glyph `delay []time.Duration` uniformly in `[0, duration/2]` and `fallDur []time.Duration` in `[duration*35/100, duration/2]` so `delay[i]+fallDur[i] <= duration` (clamp `fallDur >= 1`). Call `r.Reset()`.
   - In `Step(dt, dst)`:
     - If `len(target.Glyphs) == 0`: clear `dst`, mark `done = true`, return `(true, true)` on first call and `(false, true)` thereafter.
     - Advance `elapsed += dt`; clear `dst`. For each glyph:
       - `fc := finalColor(gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)`.
       - If `elapsed < delay[i]`: not spawned yet.
       - Else if `elapsed < delay[i]+fallDur[i]`: `t := easeFn(float64(elapsed-delay[i]) / float64(fallDur[i]))`; `y := int(math.Round(-1 + t*float64(g.Y+1)))`; color is `dropColor` if `len(gradient.Stops) == 0` else `dropColor.Lerp(fc, t)`; draw `'|'` (or `g` once `t > 0.8`) at `(g.X, y)` with `Style{FG: color}`.
       - Else: draw final `g` at `(g.X, g.Y)` with `Style{FG: fc}`.
     - Set `done = elapsed >= duration` and return `(true, done)`. `Reset()` resets `elapsed = 0`, `done = false` without reallocating.

## Acceptance tests
```go
// effects/decrypt_test.go
package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestDecryptDeterminismAndZeroAlloc(t *testing.T) {
	run := func(seed uint64) (mid, end string) {
		p := tarang.New("amit",
			effects.Decrypt(effects.WithDecryptDuration(600*time.Millisecond)),
			tarang.WithSeed(seed),
			tarang.WithColorProfile(tarang.ProfileNone),
		)
		for range 10 {
			p.Advance(30 * time.Millisecond)
		}
		mid = p.View()
		for !p.Done() {
			p.Advance(30 * time.Millisecond)
		}
		return mid, p.View()
	}
	mid1, end1 := run(42)
	mid2, end2 := run(42)
	if mid1 != mid2 || end1 != "amit" || end2 != "amit" {
		t.Fatalf("determinism failed: (%q,%q) vs (%q,%q)", mid1, end1, mid2, end2)
	}
	p := tarang.New("amit", effects.Decrypt(), tarang.WithSeed(42))
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(50 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Decrypt allocs = %v, want 0", allocs)
	}
}
```
Include analogous `TestRainDeterminismAndZeroAlloc` in `effects/rain_test.go` verifying seed determinism, final settlement to `"amit"`, reset reproducibility, and `0 allocs/op`.

## Benchmarks and budgets
`BenchmarkDecrypt80x24`, `BenchmarkRain80x24`: `0 allocs/op`, `<= 250,000 ns/op`.

## Dependencies
None.

## Commits
1. `feat(effects): add Decrypt effect`: `effects/decrypt.go`, `effects/decrypt_test.go`
2. `feat(effects): add Rain effect`: `effects/rain.go`, `effects/rain_test.go`

## Verify
`go test ./effects -run 'TestDecrypt|TestRain' -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No edits to `effects/common.go` or other effects.
