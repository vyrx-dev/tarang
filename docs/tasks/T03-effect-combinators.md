---
id: T03
title: Effect interface, Sequence, and Parallel combinators
branch: feat/m1-combinators
depends: [T02]
effort: high
parallel_safe: false
---
## Goal
Define the `Effect` interface and implement zero-allocation `Sequence` and `Parallel` effect combinators.

## Contract
`docs/ARCHITECTURE.md` §2.4; ADR-0003.

## Files
- create `effect.go`: `Effect`, `Sequence`, `Parallel`
- create `effect_test.go`: acceptance tests below plus edge cases and zero-alloc check

## Behavior
1. Both `Sequence` and `Parallel` filter out `nil` arguments at construction time.
2. Empty `Sequence()` / `Parallel()`: `Init` and `Reset` are safe no-ops; `Step` clears nothing and returns `(changed: false, done: true)`.
3. `Sequence`:
   - `Init(target, seed)` calls `child[i].Init(target, seed+uint64(i))` for all children and sets `active = 0`.
   - `Step(dt, dst)`: if `active >= len(children)`, returns `(false, true)`. Otherwise calls `ch, dn := children[active].Step(dt, dst)`. If `dn`:
     - If `active+1 < len(children)`, increments `active`, immediately calls `children[active].Step(0, dst)` to render the next effect's starting state, and returns `(true, false)`.
     - Else increments `active` (now `== len`) and returns `(ch, true)`.
   - `Reset()` resets every child and sets `active = 0`.
4. `Parallel`:
   - `Init(target, seed)` calls `child[i].Init(target, seed+uint64(i))`, allocates/resizes `scratch[i]` to `(target.Width, target.Height)`, and clears `childDone[i] = false`.
   - `Step(dt, dst)`: if all `childDone`, returns `(false, true)`. Steps each non-done child into `scratch[i]` (updating `childDone[i]`). If any child reported `changed`, clears `dst` to zero `Style{}` and composites every `scratch[i]` in order (copying any cell where `c.Width > 0 && (c.Extra != "" || c.Rune != ' ' || !c.Style.IsZero())` via `dst.Set(x, y, c)`). Returns `(anyChanged, allDone)`.
   - `Reset()` resets every child, clears every `scratch[i]`, and clears `childDone`.

## Acceptance tests
```go
// effect_test.go
package tarang

import (
	"testing"
	"time"
)

type stubEffect struct {
	ch     rune
	x      int
	steps  int
	target int
}

func (s *stubEffect) Init(Target, uint64) { s.steps = 0 }
func (s *stubEffect) Reset()              { s.steps = 0 }
func (s *stubEffect) Step(dt time.Duration, dst *Frame) (bool, bool) {
	if dt > 0 {
		s.steps++
	}
	dst.Clear(Style{})
	dst.SetRune(s.x, 0, s.ch, Style{})
	return true, s.steps >= s.target
}

func TestSequenceAndParallel(t *testing.T) {
	tg := ParseTarget("ab", 2, 1)
	f := NewFrame(2, 1)

	seq := Sequence(nil, &stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 1})
	seq.Init(tg, 1)
	if ch, dn := seq.Step(0, f); !ch || dn || f.PlainString() != "A " {
		t.Fatalf("seq step0 = (%v,%v) %q", ch, dn, f.PlainString())
	}
	if ch, dn := seq.Step(time.Millisecond, f); !ch || dn || f.PlainString() != " B" {
		t.Fatalf("seq step1 transition = (%v,%v) %q", ch, dn, f.PlainString())
	}
	if ch, dn := seq.Step(time.Millisecond, f); !ch || !dn || f.PlainString() != " B" {
		t.Fatalf("seq step2 done = (%v,%v) %q", ch, dn, f.PlainString())
	}

	par := Parallel(&stubEffect{ch: 'A', x: 0, target: 1}, &stubEffect{ch: 'B', x: 1, target: 2})
	par.Init(tg, 1)
	if ch, dn := par.Step(time.Millisecond, f); !ch || dn || f.PlainString() != "AB" {
		t.Fatalf("par step1 = (%v,%v) %q", ch, dn, f.PlainString())
	}
	if ch, dn := par.Step(time.Millisecond, f); !ch || !dn || f.PlainString() != "AB" {
		t.Fatalf("par step2 = (%v,%v) %q", ch, dn, f.PlainString())
	}
	// Zero allocs in Parallel.Step steady state
	par.Reset()
	allocs := testing.AllocsPerRun(20, func() {
		par.Reset()
		par.Step(time.Millisecond, f)
	})
	if allocs != 0 {
		t.Fatalf("Parallel.Step allocs = %v, want 0", allocs)
	}
}
```

## Benchmarks and budgets
`Parallel.Step` and `Sequence.Step`: `0 allocs/op` in steady state.

## Dependencies
None.

## Commits
1. `feat(effect): add Effect interface, Sequence, and Parallel combinators`: `effect.go`, `effect_test.go`

## Verify
`go test . -run 'TestSequence|TestParallel' -race -count=1` passes; `./scripts/gate.sh` passes.

## Out of scope
No `Player`, no built-in effects.
