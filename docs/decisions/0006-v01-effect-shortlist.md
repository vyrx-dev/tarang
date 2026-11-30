# ADR-0006: v0.1 Effect Shortlist

## Context
Tarang needs a cohesive initial catalog of effects that showcases TUI text animation (reveals, motion, scramble, ambient color, wave) while staying small, O(N) per frame, zero-allocation in steady state, and clean-room implemented.

## Decision
Ship **7 effects** in package `github.com/vyrx-dev/tarang/effects` for v0.1, backed by `github.com/vyrx-dev/tarang/ease` and `tarang.Gradient`:
1. `Typewriter` — sequential character reveal with optional cursor glyph and reveal duration.
2. `Wipe` — directional reveal (LeftToRight, RightToLeft, TopToBottom, BottomToTop, Diagonal) with gradient leading edge.
3. `Slide` — rows/columns slide in from frame edges into final coordinates using an easing function.
4. `Decrypt` — seeded random cipher scramble that progressively locks glyphs into the target text.
5. `Rain` — characters fall vertically from top edge with staggered delays and settle into target coordinates.
6. `Waves` — sinusoidal wave crest (`▁▂▃▄▅▆▇` + wave gradient) sweeps across text leaving settled characters (Tarang's signature effect).
7. `ColorShift` — smooth gradient wave shifting across target glyphs (supports finite duration or continuous looping).

Every effect accepts functional options (duration, gradient, easing, direction/symbols) with sensible zero-config defaults so `effects.Slide()` works immediately.

## Consequences
- Covers every primary TUI text-animation need with uniform O(N) per-frame complexity and 0 steady-state allocations.
- Particle-system effects (`Beams`, `Burn`, `Fireworks`, `Matrix`) wait for v0.2 after core API stabilizes.

## Alternatives Rejected
- **Porting 20+ TTE effects in v0.1**: Bloats maintenance and delays shipping a tight, well-tested core.
- **Only 2–3 trivial effects**: Fails to validate 2D motion, RNG seeding, and continuous looping in the `Effect` contract.

## Research
- [R07: Effect Survey](../research/R07-effects.md)
