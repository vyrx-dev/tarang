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
