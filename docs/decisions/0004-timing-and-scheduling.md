# ADR-0004: Timing, Scheduling, and Concurrency

## Context
Animations must stay smooth regardless of host frame rate, never hurt host responsiveness, cost zero CPU when paused or finished, and produce reproducible frames in tests.

## Decision
- **Host-driven `dt` stepping**: `Player.Advance(dt time.Duration) bool` advances time by `dt` (clamped to `[0, maxStep]`, default `maxStep = 100ms`; `dt <= 0` is a no-op returning `false`).
- **Zero goroutines, zero `time.Now()` in core**: Core has no timers, channels, or wall-clock calls.
- **Deterministic randomness**: Seed `math/rand/v2.NewPCG(seed, seed^0x9e3779b97f4a7c15)` in `Effect.Init`; default `seed = 1` so identical inputs yield bit-identical frames everywhere.
- **Zero idle cost**:
  - When `Paused()` or `Done()`, `Advance(dt)` returns `false` in O(1) without calling `Effect.Step`.
  - `Player.View()` caches the last ANSI string and rebuilds it only when `Advance`, `Resize`, `Reset`, or `SetText` marks the frame dirty.
  - Host adapters stop requesting ticks immediately once `Done()` or `Paused()`.
- **Single-goroutine ownership**: `Player` is not safe for concurrent use without external synchronization (matching `bytes.Buffer` and `bubbles/v2` models).

## Consequences
- Zero goroutine leaks, zero mutex contention per frame, 100% deterministic golden tests.
- Unrelated host events (keystrokes, resize no-ops) pay O(1) string return in `View()`.

## Alternatives Rejected
- **Background ticker goroutine inside `Player`**: Races with TUI loops, leaks if caller forgets `Close()`, breaks deterministic tests.
- **Frame-count stepping**: Animation speed changes across 30/60/120 FPS hosts and breaks under frame drops.

## Research
- [R04: Timing and Concurrency](../research/R04-timing-concurrency.md)
