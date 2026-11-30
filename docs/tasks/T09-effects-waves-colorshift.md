---
id: T09
title: Waves and ColorShift effects
branch: feat/m3-waves-colorshift
depends: [T05T, T05P]
effort: high
parallel_safe: true
---
## Goal
Implement clean-room `Waves` (Tarang's signature wave effect) and `ColorShift` (finite or continuous looping gradient wave) with zero steady-state allocations.

## Contract
`docs/ARCHITECTURE.md` §2.6, §7; `docs/API.md`; ADR-0006.

## Files
- create `effects/waves.go`: `Waves`, `WavesOption`, `WithWavesDuration`, `WithWavesCount`, `WithWavesWaveGradient`, `WithWavesGradient`
- create `effects/waves_test.go`: acceptance tests below, golden checks, edge cases, zero-alloc test
- create `effects/colorshift.go`: `ColorShift`, `ColorShiftOption`, `WithColorShiftDuration`, `WithColorShiftLoop`, `WithColorShiftDirection`, `WithColorShiftGradient`
- create `effects/colorshift_test.go`: acceptance tests below (finite + looping), edge cases, zero-alloc test

## Behavior
1. **`Waves`**:
   - Defaults: `duration = 1200ms`, `count = 2` (clamped `>= 1`), `waveGradient = tarang.NewGradient(tarang.MustHex("#facc15"), tarang.MustHex("#38bdf8"), tarang.MustHex("#818cf8"))`, `gradient = defaultGradient()`.
   - Block wave ramp symbols: `waveSymbols = [7]rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇'}`.
   - In `Init`, precompute normalized column coordinate `colNorm[i] = float64(g.X) / max(1, target.Width-1)` (and row jitter `0.08 * float64(g.Y)/max(1, target.Height-1)` so multi-line text ripples diagonally).
   - In `Step(dt, dst)`: `p := clamp(elapsed/duration, 0, 1)`. Clear `dst`.
     - Wave window spans `window = 0.45`; wave front travels from `0` to `1 + window`.
     - For each glyph:
       - If `p == 1`: draw final `g` with `finalColor`.
       - Else compute `local := (p*(1+window) - colNorm[i]) / window`.
       - If `local <= 0`: glyph not reached yet (stays space).
       - Else if `local < 1`: compute crest `amp := 0.5 * (1 - math.Cos(2*math.Pi*float64(count)*local))`; map `amp in [0, 1]` to index `idx := min(6, int(amp*7))`; draw `waveSymbols[idx]` at `(g.X, g.Y)` with `Style{FG: waveGradient.At(local)}`.
       - Else (`local >= 1`): draw final `g` with `finalColor`.
     - Done when `elapsed >= duration`.
2. **`ColorShift`**:
   - Defaults: `duration = 1500ms`, `loop = false`, `dir = LeftToRight`, `gradient = defaultGradient()`.
   - In `Init`, precompute `coord[i] in [0, 1]` per `dir` (same projection formula as `Wipe`).
   - In `Step(dt, dst)`:
     - Advance `elapsed += dt`.
     - If `loop`: `phase = math.Mod(float64(elapsed)/float64(duration), 1.0)`, `done = false` (never finishes!).
     - If `!loop`: `phase = clamp(float64(elapsed)/float64(duration), 0, 1)`, `done = elapsed >= duration`.
     - Clear `dst`. For each glyph, sample cyclic position `u := math.Mod(coord[i]+phase, 1.0)` (if `!loop && done`, sample exact `coord[i]` so final static gradient is deterministic), draw `g` with `Style{FG: gradient.At(u)}`.

## Acceptance tests
```go
// effects/waves_test.go
package effects_test

import (
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestWavesCompletionAndZeroAlloc(t *testing.T) {
	p := tarang.New("amit",
		effects.Waves(effects.WithWavesDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	p.Advance(200 * time.Millisecond)
	mid := p.View()
	if mid == "amit" || mid == "    " {
		t.Fatalf("expected active wave symbols at midpoint, got %q", mid)
	}
	p.Advance(200 * time.Millisecond)
	if !p.Done() || p.View() != "amit" {
		t.Fatalf("done=%v view=%q, want true %q", p.Done(), p.View(), "amit")
	}
	buf := make([]byte, 0, 1024)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Waves allocs = %v, want 0", allocs)
	}
}
```
Include `TestColorShiftFiniteAndLoop` in `effects/colorshift_test.go` verifying: (1) finite mode completes at `duration` and keeps glyphs intact, (2) loop mode stays `!p.Done()` after `3*duration` and shifts colors across steps, and (3) `0 allocs/op` in steady state.

## Benchmarks and budgets
`BenchmarkWaves80x24`, `BenchmarkColorShift80x24`: `0 allocs/op`, `<= 250,000 ns/op`.

## Dependencies
None.

## Commits
1. `feat(effects): add Waves effect`: `effects/waves.go`, `effects/waves_test.go`
2. `feat(effects): add ColorShift effect`: `effects/colorshift.go`, `effects/colorshift_test.go`

## Verify
`go test ./effects -run 'TestWaves|TestColorShift' -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No edits to `effects/common.go` or other effects.
