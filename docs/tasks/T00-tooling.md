---
id: T00
title: Tooling, CI, linter config, and gate script
branch: feat/m1-tooling
depends: []
effort: high
parallel_safe: false
---
## Goal
Add repository hygiene (`.gitignore`), `golangci-lint` v2 config, cross-platform GitHub Actions CI, the local quality gate script, and `doc.go`.

## Contract
ADR-0007; `docs/ARCHITECTURE.md` §1; `docs/STYLE.md`.

## Files
- modify `.gitignore`: ignore Go binaries, coverage, bench outputs, editor swap files
- create `.golangci.yml`: exact v2 config below
- create `scripts/gate.sh`: executable gate script below (`chmod +x`)
- create `.github/workflows/ci.yml`: exact CI workflow below
- create `doc.go`: package `tarang` doc comment

## Behavior
Write the exact file contents below without adding extra linters, workflows, or scripts.

### `.gitignore`
```gitignore
*.out
*.prof
*.test
coverage.txt
bench-*.txt
.DS_Store
```

### `.golangci.yml`
```yaml
version: "2"

run:
  timeout: 3m

linters:
  default: standard
  enable:
    - errorlint
    - gocritic
    - misspell
    - modernize
    - prealloc
    - revive
    - unconvert
    - unparam
    - usetesting
  settings:
    revive:
      rules:
        - name: exported
        - name: blank-imports
        - name: context-as-argument
        - name: dot-imports
        - name: error-return
        - name: error-strings
        - name: error-naming
        - name: increment-decrement
        - name: var-naming
        - name: package-comments
        - name: range
        - name: receiver-naming
        - name: indent-error-flow
        - name: superfluous-else
    gocritic:
      disabled-checks:
        - hugeParam
  exclusions:
    rules:
      - path: _test\.go
        linters:
          - revive
          - prealloc

formatters:
  enable:
    - gofmt
    - goimports
```

### `scripts/gate.sh`
```bash
#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "==> gofmt"
unformatted="$(gofmt -l .)"
if [[ -n "$unformatted" ]]; then
  echo "unformatted files:" >&2
  echo "$unformatted" >&2
  exit 1
fi

run_module_gate() {
  local dir="$1"
  echo "==> module: $dir"
  (
    cd "$dir"
    go vet ./...
    if command -v golangci-lint >/dev/null 2>&1; then
      golangci-lint run ./...
    else
      echo "warning: golangci-lint not found, skipping" >&2
    fi
    go test -race -count=1 ./...
    go test -run='^$' -bench=. -benchmem -benchtime=50ms ./...
  )
}

run_module_gate "$ROOT"
if [[ -f "$ROOT/adapters/bubbletea/go.mod" ]]; then
  run_module_gate "$ROOT/adapters/bubbletea"
fi

if [[ -n "${BENCH_BASE:-}" && -n "${BENCH_HEAD:-}" ]] && command -v benchstat >/dev/null 2>&1; then
  echo "==> benchstat"
  benchstat "$BENCH_BASE" "$BENCH_HEAD"
fi

echo "==> gate PASS"
```

### `.github/workflows/ci.yml`
```yaml
name: CI

on:
  push:
    branches: [main]
  pull_request:

jobs:
  test:
    strategy:
      fail-fast: false
      matrix:
        os: [ubuntu-latest, macos-latest, windows-latest]
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
          cache: true
      - name: Check formatting
        shell: bash
        run: |
          unformatted="$(gofmt -l .)"
          test -z "$unformatted" || (echo "$unformatted" && exit 1)
      - name: Vet and test root
        run: |
          go vet ./...
          go test -race -count=1 ./...
          go test -run='^$' -bench=. -benchmem -benchtime=50ms ./...
      - name: Vet and test Bubble Tea adapter
        if: hashFiles('adapters/bubbletea/go.mod') != ''
        working-directory: adapters/bubbletea
        run: |
          go vet ./...
          go test -race -count=1 ./...
          go test -run='^$' -bench=. -benchmem -benchtime=50ms ./...

  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
          cache: true
      - uses: golangci/golangci-lint-action@v7
        with:
          version: v2.15.0
```

### `doc.go`
```go
// Package tarang animates text inside terminal user interfaces.
//
// Core types are pure, deterministic, and host-agnostic: advance time via
// [Player.Advance] and render into any TUI loop with [Player.View],
// [Player.AppendANSI], or [Player.Frame].
package tarang
```

## Acceptance tests
No unit tests yet; `golangci-lint config verify` and `./scripts/gate.sh` must exit 0.

## Benchmarks and budgets
None in T00.

## Dependencies
None.

## Commits
1. `chore(tooling): add .gitignore, .golangci.yml, gate.sh, and CI workflow`: `.gitignore`, `.golangci.yml`, `scripts/gate.sh`, `.github/workflows/ci.yml`
2. `docs(tarang): add package doc.go`: `doc.go`

## Verify
`golangci-lint config verify` exits 0; `./scripts/gate.sh` exits 0.

## Out of scope
No library implementation files; no edits to `go.mod` or `docs/` contracts.
