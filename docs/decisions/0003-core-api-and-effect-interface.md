# ADR-0003: Core API, Effect Interface, and Degradation

## Context
Tarang must let a developer animate text in a few lines, author custom effects easily, compose effects, and degrade gracefully under `NO_COLOR`, `REDUCED_MOTION`, or non-TTY environments without implicit global I/O in core.

## Decision
- Define a 3-method `Effect` interface:
  - `Init(target Target, seed uint64)`
  - `Step(dt time.Duration, dst *Frame) (changed bool, done bool)`
  - `Reset()`
- Expose `Player` via `tarang.New(text string, fx Effect, opts ...Option) *Player` with functional options (`WithSize`, `WithColorProfile`, `WithSeed`, `WithReducedMotion`, `WithMaxStep`, `WithBaseStyle`).
- Provide `Sequence(effects ...Effect) Effect` and `Parallel(effects ...Effect) Effect` combinators in root package `tarang`.
- Keep `New` pure (no `os.Getenv`); provide `EnvOptions(lookup func(string) (string, bool)) []Option` and `FromEnv() Option` that honor:
  - `NO_COLOR` (non-empty -> `ProfileNone`, preserving bold/italic/underline per no-color.org; overridden by later explicit `WithColorProfile`).
  - `REDUCED_MOTION` (non-empty and not `"0"`/`"false"` -> `WithReducedMotion(true)`).
  - `TERM=dumb` -> `ProfileNone` + `WithReducedMotion(true)`.
- Under reduced motion, `Player` immediately renders the final static text with `BaseStyle` and reports `Done() == true` (zero animation ticks).

## Consequences
- Custom effects need only 3 methods and zero framework imports.
- `New` is 100% deterministic in tests regardless of the developer's shell environment.

## Alternatives Rejected
- **Config struct passed to `New`**: Verbose for the common `"amit" + effect` case and harder to evolve compatibly.
- **Reading `os.Getenv` inside `New`**: Causes flaky tests and violates pure-core determinism.

## Research
- [R06: API Design and DX](../research/R06-api-dx.md)
