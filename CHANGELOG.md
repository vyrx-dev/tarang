# Changelog

All notable changes to Tarang are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `effects.Names()` and `effects.ByName()` for discovering and constructing the built-in catalog at runtime.
- 31 additional TTE-inspired effects: `Beams`, `BinaryPath`, `Blackhole`, `BouncyBalls`, `Bubbles`, `Burn`, `Crumble`, `ErrorCorrect`, `Expand`, `Fireworks`, `Highlight`, `LaserEtch`, `Matrix`, `MiddleOut`, `OrbitingVolley`, `Overflow`, `Pour`, `Print`, `RandomSequence`, `Rings`, `Scattered`, `Slice`, `Smoke`, `Spotlights`, `Spray`, `Swarm`, `Sweep`, `SynthGrid`, `Thunderstorm`, `Unstable`, and `VHSTape`, bringing the built-in catalog to 38 effects.
- Cross-effect conformance matrix, zero-allocation checks, benchmarks, and degraded-mode tests now cover all 38 effects.
- Interactive `showcase` and `splash` Bubble Tea examples, plus a multi-line standalone example with `-effect` and `-text` flags.

### Changed

- README rewritten around practical usage, with the effect catalog moved to `docs/EFFECTS.md` and host integration guides moved to `docs/INTEGRATION.md`.
- Examples now animate `"tarang"` and multi-line banners instead of the old placeholder text.
- Documented the module split explicitly: core `tarang` supports Go 1.24+, while `adapters/bubbletea` requires Go 1.26+ for `charm.land/bubbletea/v2`.

## [0.1.0] - 2026-11-30

### Added

- Core package: `Color`, `Gradient`, `Style`, `Target` parsing with grapheme clusters, `Frame` cell grid, and ANSI SGR rendering for true color, ANSI 256, ANSI 16, and no-color profiles.
- `Player` with fixed-step `Advance`, cached `View`, `AppendANSI`, `WriteANSI`, pause/resume, reset, resize, and text replacement.
- `Sequence` and `Parallel` effect combinators.
- Seven effects: `Typewriter`, `Wipe`, `Slide`, `Decrypt`, `Rain`, `Waves`, and `ColorShift`.
- Easing package with ten functions, including Penner-style back and bounce curves.
- Environment-driven degradation through `FromEnv`: `NO_COLOR`, `REDUCED_MOTION`, and `TERM=dumb`.
- Independent `adapters/bubbletea` module for Bubble Tea v2 with tick scoping, auto-resize, auto-environment, and an injectable clock.
- Allocation budgets and benchmarks for frames, players, every effect at 80x24 and 200x60, and the Bubble Tea model.
- Native fuzz targets for target parsing, ANSI rendering, and player lifecycle; degraded-mode end-to-end tests.
- Runnable godoc examples for the core package, effects, and the Bubble Tea adapter.
