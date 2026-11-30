---
id: T01
title: Color, gradient, style, and easing primitives
branch: feat/m1-color-ease
depends: [T00]
effort: high
parallel_safe: true
---
## Goal
Implement `Color`, `ColorProfile`, `Gradient`, `Attr`, `Style`, and the `ease` package with zero allocations and canonical ANSI256/ANSI16 conversion.

## Contract
`docs/ARCHITECTURE.md` §2.1, §2.6; ADR-0002.

## Files
- create `color.go`: `Color`, `RGB`, `Hex`, `MustHex`, `Lerp`, `ToANSI256`, `ToANSI16`, `ColorProfile`, `Gradient`, `NewGradient`, `At`
- create `color_test.go`: acceptance tests below plus edge cases
- create `style.go`: `Attr`, `Style`, `WithFG`, `WithBG`, `WithAttr`, `IsZero`
- create `ease/ease.go`: `Func` and all 10 easing functions
- create `ease/ease_test.go`: acceptance tests below plus boundary/monotonicity checks

## Behavior
1. `Hex` accepts only 6 hex digits with optional leading `#` (`"#1a2B3c"` or `"1a2B3c"`). Reject empty, 3-digit, 8-digit, whitespace, or non-hex input by returning `(Color{}, false)`.
2. `MustHex` panics with an informative message when `Hex` returns `false`.
3. `NewGradient(stops...)` copies `stops` so mutating the caller's slice after construction does not mutate the `Gradient`.
4. `Gradient.At(t)` clamps `t < 0` to `0` and `t > 1` to `1`. Returns `Color{}` for 0 stops, `Stops[0]` for 1 stop.
5. `ease` formulas (standard Robert Penner curves, clamping `t` to `[0, 1]`):
   - `Linear(t) = t`
   - `InQuad(t) = t * t`
   - `OutQuad(t) = 1 - (1-t)*(1-t)`
   - `InOutQuad(t)`: `2*t*t` for `t < 0.5`, else `1 - math.Pow(-2*t+2, 2)/2`
   - `InCubic(t) = t * t * t`
   - `OutCubic(t) = 1 - math.Pow(1-t, 3)`
   - `InOutCubic(t)`: `4*t*t*t` for `t < 0.5`, else `1 - math.Pow(-2*t+2, 3)/2`
   - `InOutSine(t) = -(math.Cos(math.Pi*t) - 1) / 2`
   - `OutBack(t)`: `c1 = 1.70158; c3 = c1 + 1; return 1 + c3*math.Pow(t-1, 3) + c1*math.Pow(t-1, 2)`
   - `OutBounce(t)`: `n1 = 7.5625; d1 = 2.75` piecewise bounce curve returning exact `0` at `t=0` and `1` at `t=1`.

## Acceptance tests
```go
// color_test.go
package tarang

import "testing"

func TestHex(t *testing.T) {
	c, ok := Hex("#0aFf10")
	if !ok || c != RGB(10, 255, 16) {
		t.Fatalf("Hex(#0aFf10) = (%+v, %v)", c, ok)
	}
	c, ok = Hex("000000")
	if !ok || c != RGB(0, 0, 0) {
		t.Fatalf("Hex(000000) = (%+v, %v)", c, ok)
	}
	for _, bad := range []string{"", "#fff", "#12345g", "1234567", " #112233"} {
		if _, ok := Hex(bad); ok {
			t.Errorf("Hex(%q) expected false", bad)
		}
	}
}

func TestColorDowngrade(t *testing.T) {
	cases := []struct {
		c       Color
		ansi256 uint8
		ansi16  uint8
	}{
		{RGB(0, 0, 0), 16, 0},
		{RGB(255, 0, 0), 196, 9},
		{RGB(0, 255, 0), 46, 10},
		{RGB(0, 0, 255), 21, 12},
		{RGB(255, 255, 255), 231, 15},
		{RGB(128, 128, 128), 244, 8},
		{RGB(18, 18, 18), 233, 0},
		{RGB(95, 135, 175), 67, 8},
	}
	for _, tc := range cases {
		if got := tc.c.ToANSI256(); got != tc.ansi256 {
			t.Errorf("%+v.ToANSI256() = %d, want %d", tc.c, got, tc.ansi256)
		}
		if got := tc.c.ToANSI16(); got != tc.ansi16 {
			t.Errorf("%+v.ToANSI16() = %d, want %d", tc.c, got, tc.ansi16)
		}
	}
}

func TestColorLerpAndGradient(t *testing.T) {
	if got := RGB(0, 0, 0).Lerp(RGB(100, 200, 50), 0.5); got != RGB(50, 100, 25) {
		t.Fatalf("Lerp(0.5) = %+v", got)
	}
	if got := (Color{}).Lerp(Color{}, 0.5); got != (Color{}) {
		t.Fatalf("unset Lerp = %+v", got)
	}
	g := NewGradient(RGB(0, 0, 0), RGB(100, 0, 0), RGB(100, 100, 0))
	if got := g.At(0.5); got != RGB(100, 0, 0) {
		t.Fatalf("Gradient.At(0.5) = %+v", got)
	}
	if got := g.At(0.75); got != RGB(100, 50, 0) {
		t.Fatalf("Gradient.At(0.75) = %+v", got)
	}
}
```

```go
// ease/ease_test.go
package ease

import (
	"math"
	"testing"
)

func TestEaseEndpointsAndClamp(t *testing.T) {
	funcs := map[string]Func{
		"Linear": Linear, "InQuad": InQuad, "OutQuad": OutQuad, "InOutQuad": InOutQuad,
		"InCubic": InCubic, "OutCubic": OutCubic, "InOutCubic": InOutCubic,
		"InOutSine": InOutSine, "OutBack": OutBack, "OutBounce": OutBounce,
	}
	for name, fn := range funcs {
		t.Run(name, func(t *testing.T) {
			if math.Abs(fn(0)) > 1e-6 || math.Abs(fn(-0.5)) > 1e-6 {
				t.Errorf("fn(0)=%v fn(-0.5)=%v, want 0", fn(0), fn(-0.5))
			}
			if math.Abs(fn(1)-1) > 1e-6 || math.Abs(fn(1.5)-1) > 1e-6 {
				t.Errorf("fn(1)=%v fn(1.5)=%v, want 1", fn(1), fn(1.5))
			}
		})
	}
	if OutBack(0.5) <= 0.5 {
		t.Errorf("OutBack(0.5)=%v expected overshoot trajectory > 0.5", OutBack(0.5))
	}
}
```

## Benchmarks and budgets
`Color.ToANSI256`, `Color.ToANSI16`, `Gradient.At`, and `ease.*`: `0 allocs/op` (verify via `testing.AllocsPerRun`).

## Dependencies
None.

## Commits
1. `feat(color): add Color, Gradient, Style, and ANSI downgrade`: `color.go`, `style.go`, `color_test.go`
2. `feat(ease): add standard easing curves`: `ease/ease.go`, `ease/ease_test.go`

## Verify
`go test . ./ease -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No `Target`, `Frame`, `Player`, or external dependencies.
