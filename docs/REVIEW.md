# Architect Review Checklist

Used by Gemini 4 Neon when evaluating a milestone review packet from DeepSeek V4.1 Flash. A milestone PR merges only when every check passes.

## Universal Checks (Every Milestone)
1. **Contract fidelity**: Exported types, method names, signatures, and package boundaries match `docs/ARCHITECTURE.md` and `docs/API.md` verbatim. No uncontracted exports.
2. **Dependency hygiene**: Root `go.mod` contains only `github.com/rivo/uniseg v0.4.7` (no Charm, no `testify`, no `x/sys`). `adapters/bubbletea/go.mod` contains only `tarang` and `charm.land/bubbletea/v2 v2.2.0`.
3. **Pure core invariants**: Zero `go func`, zero `time.Now()`, zero `os.Getenv` inside `tarang.New`/`Advance`, zero terminal I/O in root packages.
4. **Performance**: `testing.AllocsPerRun` tests pass (`0 allocs/op` on core steady-state `Step` + `AppendANSI`, `0 allocs/op` on idle/cached `View`). No unjustified `> 10%` `benchstat` regression.
5. **Style & anti-slop**: Passes `docs/STYLE.md` (no wrapper interfaces, no obvious-narration comments, no `time.Sleep` in tests, clean conventional commits, no hype prose).
6. **Gate & CI**: `./scripts/gate.sh` green locally; GitHub Actions green on Linux, macOS, and Windows with `-race`.

## Milestone Acceptance Criteria

### M1: Tooling and Core Slice (`T00`–`T05`, `T05T`, `T05P`)
- CI workflow, `.golangci.yml` (v2), and `./scripts/gate.sh` operational.
- `Color`, `Gradient`, `Style`, `Target` (`uniseg`), `Frame` (wide-cell + canonical SGR), `ease`, `Player`, `Sequence`/`Parallel`, `FromEnv`, and `effects.Typewriter` work end-to-end with golden tests and `0 allocs/op` verified.
- Standalone runnable example (`examples/standalone/main.go`) compiles and runs cleanly.

### M2: Bubble Tea v2 Adapter (`T06`, `T06T`)
- Independent module `adapters/bubbletea` builds and passes `-race` tests against `charm.land/bubbletea/v2 v2.2.0`.
- `Done()`/`Pause()` emit zero further `tea.Tick` commands; stale ticks are rejected via `ID`+`Tag`; unrelated host messages cause `0 allocs/op`.
- `adapters/bubbletea/examples/basic/main.go` demonstrates embedding `"amit"` inside a Bubble Tea v2 `View()` in <= 10 lines of model wiring.

### M3: Built-In Effect Catalog (`T07`–`T09`, `T09T`, `T10`)
- Remaining 6 effects (`Wipe`, `Slide`, `Decrypt`, `Rain`, `Waves`, `ColorShift`) implemented clean-room with deterministic golden fixtures and edge-case coverage.
- `T10` (`PERF`) calibrates all `[placeholder]` rows in `docs/PERF-BUDGETS.md` with measured `benchstat` numbers and `pprof` audit showing `0 allocs/op` per effect.

### M4: Hardening and v0.1 Release (`T11`–`T12`)
- Native fuzz targets (`FuzzParseTarget`, `FuzzRenderANSI`, `FuzzPlayerLifecycle`) pass fuzzing runs with zero panics or invariant violations.
- Degraded modes (`NO_COLOR`, `REDUCED_MOTION`, `TERM=dumb`) verified end-to-end across core and Bubble Tea adapter.
- `README.md`, `CHANGELOG.md`, and runnable `Example*` godoc tests pass `go test ./...` and read as concise, human-maintained documentation.
