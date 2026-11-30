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
- create `effects/decrypt.go`: `Decrypt`, `DecryptOption`, `WithDecryptDuration`, `WithDecryptSymbols`, `WithDecryptRate`, `WithDecryptGradient`
- create `effects/decrypt_test.go`: acceptance tests below, determinism check, edge cases, zero-alloc test
- create `effects/rain.go`: `Rain`, `RainOption`, `WithRainDuration`, `WithRainEase`, `WithRainDropColor`, `WithRainGradient`
- create `effects/rain_test.go`: acceptance tests below, determinism check, edge cases, zero-alloc test

## Behavior
1. **`Decrypt`**:
   - Defaults: `duration = 1200ms`, `symbols = []rune("!@#$%^&*0123456789ABCDEFabcdef<>?/")`, `rate = 45ms`, `gradient = defaultGradient()`.
   - In `Init(target, seed)`: seed `rng := newRNG(seed)`; preallocate per-glyph `lockAt []time.Duration` spread across `[duration*0.25, duration]` via deterministic shuffle of glyph indices so every glyph locks by `duration`, plus `curSym []rune` initialized from `symbols`.
   - In `Step(dt, dst)`: advance `elapsed` and `scrambleAccum`. Whenever `scrambleAccum >= rate`, subtract `rate` (loop or modulo) and pick new random rune from `symbols` for every unlocked glyph (`elapsed < lockAt[i]`).
   - Clear `dst`: unlocked glyphs draw `curSym[i]` with dim/muted color (`RGB(100, 120, 140)` or zero under empty gradient) and width 1 (wide glyphs draw 1-width scramble symbol safely at `(g.X, g.Y)` until locked); locked glyphs (`elapsed >= lockAt[i]`) draw target `g` with `finalColor`.
   - Done when `elapsed >= duration` (all glyphs locked to exact target).
   - `Reset()`: re-seed `rng` from stored `seed`, reset `elapsed = 0`, `scrambleAccum = 0`, and re-initialize `curSym` identically (100% reproducible after `Reset()`!).
2. **`Rain`**:
   - Defaults: `duration = 1200ms`, `easeFn = ease.OutQuad`, `dropColor = tarang.MustHex("#38bdf8")`, `gradient = defaultGradient()`.
   - In `Init(target, seed)`: seed `rng := newRNG(seed)`; preallocate per-glyph `delay []time.Duration` uniformly in `[0, duration*0.5]` and `fallDur []time.Duration` in `[duration*0.35, duration*0.5]` so `delay[i]+fallDur[i] <= duration`.
   - In `Step(dt, dst)`: clear `dst`. For each glyph:
     - If `elapsed < delay[i]`: not spawned yet.
     - Else if `elapsed < delay[i]+fallDur[i]`: `t := easeFn(float64(elapsed-delay[i]) / float64(fallDur[i]))`; `y := int(math.Round(float64(-1) + t*float64(g.Y+1)))`; draw raindrop glyph `'|'` (or `g` once `t > 0.8`) at `(g.X, y)` colored `dropColor.Lerp(finalColor, t)`.
     - Else: draw final `g` at `(g.X, g.Y)` with `finalColor`.
   - Done when `elapsed >= duration`. `Reset()` rewinds timers deterministically without reallocating.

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
