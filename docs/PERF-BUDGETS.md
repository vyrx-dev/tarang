# Tarang Performance Budgets

All budgets apply to steady-state execution after `Init`/`New` warmup. Enforced via deterministic `testing.AllocsPerRun` tests (CI hard gate) and `testing.B.Loop()` + `benchstat -count=6` (latency tracking).

## Reference Hardware Baseline

Local reference measurement (`scratch/perfprobe`, AMD Ryzen 5 5600H, Go 1.27.3, `linux/amd64`, 2026-11-30; see `docs/research/R05-performance.md`):
- `80×24` per-cell RGB update + `AppendANSI`: `~90.2 µs/op`, `0 allocs/op`
- `80×24` uniform-style `AppendANSI`: `~19.4 µs/op`, `0 allocs/op`
- `200×60` per-cell RGB update + `AppendANSI`: `~562 µs/op`, `0 allocs/op`
- `uniseg` mixed ASCII/CJK/ZWJ/combining parse: `~0.86 µs/op`, `0 allocs/op`

## Budgets

| Operation | Grid / Input | Max `allocs/op` (hard CI gate) | Target `ns/op` (reference HW) | Status / Basis | Enforcing Benchmark / Test |
|---|---|---|---|---|---|
| `Frame.AppendANSI` (uniform style) | 80×24 | `0` | `<= 40,000` (40 µs) | Measured baseline `19.4 µs` (2× margin) | `BenchmarkFrameAppendANSI80x24Uniform`, `TestFrameZeroAlloc` |
| `Frame.AppendANSI` (per-cell RGB) | 80×24 | `0` | `<= 180,000` (180 µs) | Measured baseline `90.2 µs` (2× margin) | `BenchmarkFrameAppendANSI80x24Gradient`, `TestFrameZeroAlloc` |
| `Frame.AppendANSI` (per-cell RGB) | 200×60 | `0` | `<= 1,100,000` (1.1 ms) | Measured baseline `562 µs` (2× margin) | `BenchmarkFrameAppendANSI200x60Gradient`, `TestFrameZeroAlloc` |
| `Player.Advance` + `AppendANSI` (each v0.1 effect) | 80×24 | `0` | `<= 250,000` (250 µs) | `[placeholder]` — calibrate in `T10` | `BenchmarkEffectStep80x24/<name>`, `TestEffectsZeroAlloc` |
| `Player.Advance` + `AppendANSI` (each v0.1 effect) | 200×60 | `0` | `<= 1,500,000` (1.5 ms) | `[placeholder]` — calibrate in `T10` | `BenchmarkEffectStep200x60/<name>`, `TestEffectsZeroAlloc` |
| `Player.View()` (dirty frame) | 80×24 | `1` (string copy) | `<= 260,000` (260 µs) | `[placeholder]` — calibrate in `T10` | `BenchmarkPlayerViewDirty80x24`, `TestPlayerViewAllocs` |
| `Player.View()` (clean / idle / done) | 80×24 | `0` | `<= 50` (50 ns) | O(1) cached string return | `BenchmarkPlayerViewCached`, `TestPlayerIdleZeroCost` |
| `Player.Advance` when `Done()` or `Paused()` | any | `0` | `<= 20` (20 ns) | Early boolean return, no `Step` call | `BenchmarkPlayerAdvanceIdle`, `TestPlayerIdleZeroCost` |
| `adapters/bubbletea`: `Update` on unrelated host msg | 80×24 | `0` | `<= 100` (100 ns) | Non-matching message ignored, cached view | `BenchmarkModelUnrelatedMsg`, `TestModelIdleZeroTicks` |
| `adapters/bubbletea`: `Update` on `TickMsg` + `View` | 80×24 | `<= 3` (tea.Cmd closure + view string) | `<= 300,000` (300 µs) | `[placeholder]` — calibrate in `T06` / `T10` | `BenchmarkModelTick80x24` |

## Measurement Protocol

1. Capture baseline on `main`:
   ```sh
   go test -run='^$' -bench=. -benchmem -count=6 ./... > /tmp/tarang-bench-base.txt
   ```
2. Capture candidate on feature branch:
   ```sh
   go test -run='^$' -bench=. -benchmem -count=6 ./... > /tmp/tarang-bench-head.txt
   ```
3. Compare statistically:
   ```sh
   benchstat /tmp/tarang-bench-base.txt /tmp/tarang-bench-head.txt
   ```
4. Any `allocs/op` increase above the hard CI ceiling fails the gate. Any statistically significant (`p < 0.05`) latency regression `> 10%` requires justification or optimization before merge.
5. Placeholder rows must be replaced with measured baselines on reference hardware during task `T10` (`PERF` calibration task).
