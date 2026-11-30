# AGENTS.md

Tarang is a Go library that animates text inside terminal UIs. This file is the
operational reference for agents and contributors working in this repository.

## Repository layout

- Root module `github.com/vyrx-dev/tarang` targets Go 1.24+ and depends only on
  `github.com/rivo/uniseg`.
- `adapters/bubbletea` is an independent module
  (`github.com/vyrx-dev/tarang/adapters/bubbletea`) targeting Go 1.26+.
- Core packages: `tarang` (player, frame, target, style, color, effects API),
  `ease`, `effects`. Examples live in `examples/` and
  `adapters/bubbletea/examples/`.
- Public docs: `docs/ARCHITECTURE.md`, `docs/API.md`, `docs/EFFECTS.md`,
  `docs/INTEGRATION.md`, `docs/PERF-BUDGETS.md`, and `docs/decisions/`.

## Verification

Run the full gate before every commit:

```sh
./scripts/gate.sh
```

It runs `gofmt`, `go vet`, `golangci-lint`, `go test -race`, and a benchmark
smoke pass across both modules. Narrow iteration:

```sh
go test ./... -run TestName -count=1
go test -race ./...
golangci-lint run ./...
```

## Architectural invariants

- `Effect.Step` and `Frame.AppendANSI` must not allocate in steady state.
- Core packages spawn no goroutines and never call `time.Now()`; the host owns
  the clock. `FromEnv` is the only code that reads the environment.
- The root module keeps a single external dependency, `rivo/uniseg`.
- Wide cells occupy two columns: `Width == 2` with a `Width == 0` continuation
  cell. Never clip half a wide glyph or leave an orphaned continuation cell.
- Implement effect algorithms clean-room. Do not copy code from other projects.

## Conventions

- Use conventional commit messages scoped by area, e.g. `feat(effects): ...`.
- Tests use the standard library only, with fixed seeds and deterministic `dt`.
  Do not call `time.Sleep` in tests.
- Keep examples and docs in sync with public API changes.
- Never commit directly to `main` and never force-push.
