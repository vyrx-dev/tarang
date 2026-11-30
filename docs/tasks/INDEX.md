# Tarang Task DAG

One cohesive session per task. Execute strictly in dependency order. Open one PR per milestone (`M1`–`M4`).

| ID | Title | Depends | Branch | PR Milestone | Effort | Parallel Safe | Subagent |
|---|---|---|---|---|---|---|---|
| `T00` | Tooling, CI, linter config, and gate script | `[]` | `feat/m1-tooling` | M1: Tooling & Core Slice | `high` | `false` | `build` |
| `T01` | Color, gradient, style, and easing primitives | `[T00]` | `feat/m1-color-ease` | M1: Tooling & Core Slice | `high` | `true` | `build` |
| `T02` | Target Unicode parser and Frame SGR buffer | `[T01]` | `feat/m1-target-frame` | M1: Tooling & Core Slice | `max` | `false` | `build` |
| `T03` | Effect interface, Sequence, and Parallel combinators | `[T02]` | `feat/m1-combinators` | M1: Tooling & Core Slice | `high` | `false` | `build` |
| `T04` | Player lifecycle, view caching, and env options | `[T03]` | `feat/m1-player` | M1: Tooling & Core Slice | `high` | `false` | `build` |
| `T05` | Typewriter effect and standalone example | `[T04]` | `feat/m1-typewriter` | M1: Tooling & Core Slice | `high` | `false` | `build` |
| `T05T` | M1 black-box acceptance and edge-case tests | `[T05]` | `feat/m1-tests` | M1: Tooling & Core Slice | `high` | `true` | `tester` |
| `T05P` | M1 baseline benchmark and allocation audit | `[T05]` | `feat/m1-perf` | M1: Tooling & Core Slice | `max` | `true` | `perf` |
| `T06` | Bubble Tea v2 adapter sub-module and example | `[T05T, T05P]` | `feat/m2-bubbletea` | M2: Bubble Tea v2 Adapter | `high` | `false` | `build` |
| `T06T` | M2 Bubble Tea integration tests and perf check | `[T06]` | `feat/m2-tests` | M2: Bubble Tea v2 Adapter | `high` | `false` | `tester` |
| `T07` | Wipe and Slide effects | `[T05T, T05P]` | `feat/m3-wipe-slide` | M3: Built-In Effect Catalog | `high` | `true` | `build` |
| `T08` | Decrypt and Rain effects | `[T05T, T05P]` | `feat/m3-decrypt-rain` | M3: Built-In Effect Catalog | `high` | `true` | `build` |
| `T09` | Waves and ColorShift effects | `[T05T, T05P]` | `feat/m3-waves-colorshift` | M3: Built-In Effect Catalog | `high` | `true` | `build` |
| `T09T` | M3 cross-effect matrix and combinator tests | `[T07, T08, T09]` | `feat/m3-tests` | M3: Built-In Effect Catalog | `high` | `false` | `tester` |
| `T10` | M3 all-effect benchmark calibration and pprof audit | `[T09T]` | `feat/m3-perf` | M3: Built-In Effect Catalog | `max` | `false` | `perf` |
| `T11` | Fuzzing, degraded-mode E2E, and allocation hardening | `[T06T, T10]` | `feat/m4-hardening` | M4: Hardening & v0.1 Release | `max` | `false` | `build` |
| `T12` | README, godoc examples, and CHANGELOG for v0.1 | `[T11]` | `feat/m4-release` | M4: Hardening & v0.1 Release | `high` | `false` | `build` |

## Milestones

- **M1 (`feat/m1-core` PR)**: `T00` → `T01` → `T02` → `T03` → `T04` → `T05` → (`T05T` || `T05P`). Validates the entire vertical core slice plus standalone example.
- **M2 (`feat/m2-bubbletea` PR)**: `T06` → `T06T`. Validates embedding `"amit"` inside Bubble Tea v2 (`charm.land/bubbletea/v2`).
- **M3 (`feat/m3-effects` PR)**: (`T07` || `T08` || `T09`) → `T09T` → `T10`. Delivers all 7 v0.1 effects and calibrates `docs/PERF-BUDGETS.md`.
- **M4 (`feat/m4-release` PR)**: `T11` → `T12`. Fuzzing, cross-platform/degraded hardening, and public release docs.
