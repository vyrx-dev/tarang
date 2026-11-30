# R07: Effect Survey

## Findings

Inspected all 37 effects in `ChrisBuilds/terminaltexteffects` (`release-0.15.0` / commit `c1e97d4b`, MIT) for **conceptual inspiration only** (Tarang reimplements algorithms cleanly in idiomatic Go without copying TTE code) `[T1]`.

- **Shared primitives needed across effects** `[T1]`:
  1. **Easing functions** (`pkg/ease` or `ease` package): `Linear`, `InQuad`, `OutQuad`, `InOutQuad`, `InCubic`, `OutCubic`, `InOutCubic`, `InOutSine`, `OutBack`, `OutBounce` (`func(t float64) float64`, clamping `t` to `[0, 1]`). Pure math, 0 allocs.
  2. **Color gradients**: linear RGB interpolation across 2+ `Color` stops (`Gradient.At(t float64) Color`), horizontal/vertical/diagonal spatial sampling. Pure math, 0 allocs.
  3. **Deterministic RNG**: `*rand.Rand` backed by `rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)` passed/seeded in `Init`. Pure stdlib, 0 allocs after init.
- **Survey of top candidate concepts** (N = visible non-space glyphs, W×H = frame cells):

| Concept | Visual behavior | Algorithm & complexity | Per-frame cost `[judgment]` | TUI fit |
|---|---|---|---|---|
| **Typewriter** (cf. TTE `print`) | Characters appear left-to-right, top-to-bottom with optional cursor glyph and color fade-in | Elapsed time maps to revealed glyph index; O(N) | Very low (~10 µs) | Status banners, greetings, dialogs |
| **Wipe** (cf. TTE `wipe`) | Directional sweep (L→R, R→L, T→B, B→T, diagonal) revealing text through a gradient edge | Per-glyph normalized projection vs eased progress `p`; O(N) | Very low (~15 µs) | Headers, panel reveals |
| **Fade / ColorShift** (cf. TTE `colorshift`) | Smoothly fades text in from dim/bg color or shifts a moving gradient wave across glyphs | Per-glyph `Gradient.At(frac(coord + phase))`; O(N) | Very low (~15 µs) | Ambient headers, selection highlights |
| **Slide** (cf. TTE `slide`) | Rows or columns slide from outside frame edges into final coordinates with easing | Interpolate `(x, y)` from edge offset to target via `ease(t)`; O(N) | Low (~20 µs) | Title cards, toasts |
| **Decrypt** (cf. TTE `decrypt`) | Movie-style cipher scramble cycling random symbols before locking into real glyphs | Per-glyph scramble timer + lock threshold using seeded PCG; O(N) | Low (~25 µs) | Splash screens, boot text |
| **Rain** (cf. TTE `rain`) | Glyphs fall from top row as colored raindrop symbols and settle at target `(x, y)` | Per-glyph launch delay + vertical eased fall; O(N) | Low (~25 µs) | Hero titles, empty states |
| **Beams** (cf. TTE `beams`) | Horizontal & vertical light beams sweep across canvas illuminating glyphs into final gradient | Active beam positions + trail decay buffer; O(W+H+N) | Medium (~40 µs) | Dramatic splash headers |
| **Waves** (cf. TTE `waves`) | Sinusoidal glyph/color waves traverse text leaving settled characters behind | Phase offset by column/row + block-glyph ramp (`▁▂▃▄▅▆▇`); O(N) | Low (~25 µs) | Brand signature ("Tarang" = wave!) |
| *Burn / Fireworks / Blackhole* | Full particle physics simulations with spawn/death pools | Particle pools, gravity/vortex integration; O(P + W×H) | High (complex state) | Overkill for v0.1; defer to v0.2 `[judgment]` |

- **Why 7 effects for v0.1** `[judgment]`:
  - Covers every major animation archetype: **reveal** (`Typewriter`, `Wipe`), **motion** (`Slide`, `Rain`), **glyph substitution** (`Decrypt`), **color/ambient** (`ColorShift`, supports looping), and **signature wave** (`Waves`, matches the name *Tarang*).
  - Every shortlisted effect runs in **O(N) time** and **0 steady-state allocations** using preallocated per-glyph arrays initialized once in `Init`.
  - Keeps v0.1 surface small, cohesive, and verifiable with deterministic golden tests.

## Recommendation

Ship **7 clean-room effects** in v0.1 under package `effects`: `Typewriter`, `Wipe`, `Slide`, `Decrypt`, `Rain`, `Waves`, and `ColorShift`, backed by shared `ease` and `Gradient` primitives in core. Defer particle-heavy effects (`Beams`, `Burn`, `Fireworks`, `Matrix`) to v0.2.

## Sources

- https://github.com/ChrisBuilds/terminaltexteffects (accessed 2026-11-30, tag `release-0.15.0`, commit `c1e97d4b`, `LICENSE`, `terminaltexteffects/effects/`, `terminaltexteffects/utils/easing.py`) `[T1]`
- https://pkg.go.dev/math/rand/v2 (accessed 2026-11-30, Go 1.26/1.27 stdlib) `[T1]`
