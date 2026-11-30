---
id: T04
title: Player lifecycle, view caching, and env options
branch: feat/m1-player
depends: [T03]
effort: high
parallel_safe: false
---
## Goal
Implement `Player`, all functional `Option`s, `EnvOptions`/`FromEnv`, dirty-flag `View()` caching, and zero-cost idle/done behavior.

## Contract
`docs/ARCHITECTURE.md` §2.5, §3, §4, §5, §6; `docs/API.md`; ADR-0003; ADR-0004; `docs/PERF-BUDGETS.md`.

## Files
- create `env.go`: `EnvOptions`, `FromEnv`
- create `env_test.go`: acceptance tests below plus precedence/edge cases
- create `player.go`: `Option`, `With*`, `Player`, `New`, all lifecycle & render methods
- create `player_test.go`: acceptance tests below, `TestPlayerIdleZeroCost`, `TestPlayerViewAllocs`, and benchmarks

## Behavior
1. Defaults in `New(text, fx, opts...)`: `seed = 1`, `profile = ProfileTrueColor`, `maxStep = 100 * time.Millisecond`, `explicitW = 0`, `explicitH = 0`, `reducedMotion = false`.
2. If `WithMaxStep(dt)` receives `dt <= 0`, ignore it and keep previous `maxStep`.
3. If `fx == nil` or `reducedMotion == true`: clear `frame` to `Style{}`, draw every `g` in `target.Glyphs` at `(g.X, g.Y)` with `baseStyle`, mark `done = true` and `viewDirty = true`. `Advance` immediately returns `false`.
4. Otherwise in `New`: call `fx.Init(target, seed)`, then `_, done := fx.Step(0, frame)`, set `p.done = done`, `p.viewDirty = true`.
5. `Advance(dt)`:
   - If `p.paused || p.done || dt <= 0`, return `false`.
   - Clamp `dt = min(dt, p.maxStep)`.
   - `p.elapsed += dt`.
   - Call `changed, done := p.fx.Step(dt, p.frame)`.
   - If `changed`, set `p.viewDirty = true`.
   - If `done`, set `p.done = true`.
   - Return `changed`.
6. `View()`:
   - If `p.viewDirty`, rebuild `p.cachedView` via `p.frame.String(p.profile)` and set `p.viewDirty = false`.
   - Return `p.cachedView` (0 allocs when `!p.viewDirty`).
7. `Resize(w, h)`: store `explicitW = w`, `explicitH = h`, re-parse `target = ParseTarget(p.text, w, h)`, `p.frame.Resize(target.Width, target.Height)`, and set `p.viewDirty = true`. If `p.done || p.reducedMotion || p.fx == nil`, redraw static target glyphs with `baseStyle` at the new bounds and keep `p.done = true`. Otherwise re-init `fx.Init(target, p.seed)`, reset `p.elapsed = 0`, and call `_, p.done = p.fx.Step(0, p.frame)` (preserving `p.paused`).
8. `SetText(text)`: store `p.text = text`, re-parse `target`, resize `frame`, set `p.elapsed = 0`, `p.done = false`, re-init `fx` + initial render (or static draw + `done = true` if reduced/nil), set `p.viewDirty = true`.
9. `EnvOptions(lookup)`:
   - `NO_COLOR`: if `ok && v != ""` -> `WithColorProfile(ProfileNone)`.
   - `REDUCED_MOTION`: if `ok && v != ""` and `strings.ToLower(strings.TrimSpace(v))` not in `{"0", "false"}` -> `WithReducedMotion(true)`.
   - `TERM`: if `ok && v == "dumb"` -> `WithColorProfile(ProfileNone)` and `WithReducedMotion(true)`.

## Acceptance tests
```go
// env_test.go
package tarang

import "testing"

func TestEnvOptionsAndOverride(t *testing.T) {
	env := map[string]string{"NO_COLOR": "1", "REDUCED_MOTION": "true"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	opts := append(EnvOptions(lookup), WithColorProfile(ProfileANSI256))
	p := New("amit", nil, opts...)
	if !p.Done() {
		t.Fatal("expected reduced motion -> Done() == true")
	}
	if p.profile != ProfileANSI256 {
		t.Fatalf("explicit option must override NO_COLOR: got %v", p.profile)
	}

	env2 := map[string]string{"TERM": "dumb"}
	p2 := New("amit", nil, EnvOptions(func(k string) (string, bool) { v, ok := env2[k]; return v, ok })...)
	if !p2.Done() || p2.profile != ProfileNone {
		t.Fatalf("TERM=dumb expected Done=true and ProfileNone, got done=%v profile=%v", p2.Done(), p2.profile)
	}
}
```

```go
// player_test.go
package tarang

import (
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
```

## Benchmarks and budgets
Implement in `player_test.go`:
- `BenchmarkPlayerViewCached`: `0 allocs/op`, `<= 50 ns/op`
- `BenchmarkPlayerAdvanceIdle`: `0 allocs/op`, `<= 20 ns/op`
- `BenchmarkPlayerViewDirty80x24`: `<= 1 alloc/op`, `<= 260,000 ns/op`

## Dependencies
None.

## Commits
1. `feat(env): add EnvOptions and FromEnv for NO_COLOR, REDUCED_MOTION, TERM=dumb`: `env.go`, `env_test.go`
2. `feat(player): add Player lifecycle, view caching, and benchmarks`: `player.go`, `player_test.go`

## Verify
`go test . -run 'TestEnv|TestPlayer' -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No built-in effects or Bubble Tea adapter.
