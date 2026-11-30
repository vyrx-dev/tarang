# Tarang Performance Budgets

All budgets apply to steady-state execution after `Init`/`New` warmup. Enforced via deterministic `testing.AllocsPerRun` tests (CI hard gate) and `testing.B.Loop()` + `benchstat -count=6` (latency tracking).

## Reference Hardware Baseline

T10 calibration (`-count=6` medians; AMD Ryzen 5 5600H, 12 logical CPUs / `GOMAXPROCS=12`, Go 1.27.3, `linux/amd64`, 2026-11-30):
- All seven effects: `0 B/op`, `0 allocs/op` at both 80×24 and 200×60.
- `go tool pprof -top -alloc_objects` on `BenchmarkEffectStep*` reports no samples in `Player.Advance`, `Player.AppendANSI`, or any effect `Step`.
- Slowest effect: `colorshift` at `144.0 µs/op` (80×24) and `803.2 µs/op` (200×60).

R05 probe baseline (`scratch/perfprobe`, same host and toolchain, 2026-11-30; see `docs/research/R05-performance.md`):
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
| `Player.Advance` + `AppendANSI` (each v0.1 effect) | 80×24 | `0` | `<= 250,000` (250 µs) | Measured max `144.0 µs` (`colorshift`, 1.7× headroom); per-effect medians below | `BenchmarkEffectStep80x24/<name>`, `TestEffectsZeroAlloc` |
| `Player.Advance` + `AppendANSI` (each v0.1 effect) | 200×60 | `0` | `<= 1,500,000` (1.5 ms) | Measured max `803.2 µs` (`colorshift`, 1.9× headroom); per-effect medians below | `BenchmarkEffectStep200x60/<name>`, `TestEffectsZeroAlloc` |
| `Player.View()` (dirty frame) | 80×24 | `1` (string copy) | `<= 260,000` (260 µs) | Measured `29.8 µs`, `2,048 B/op`, `1 alloc/op` (string copy) | `BenchmarkPlayerViewDirty80x24`, `TestPlayerViewAllocs` |
| `Player.View()` (clean / idle / done) | 80×24 | `0` | `<= 50` (50 ns) | O(1) cached string return | `BenchmarkPlayerViewCached`, `TestPlayerIdleZeroCost` |
| `Player.Advance` when `Done()` or `Paused()` | any | `0` | `<= 20` (20 ns) | Early boolean return, no `Step` call | `BenchmarkPlayerAdvanceIdle`, `TestPlayerIdleZeroCost` |
| `adapters/bubbletea`: `Update` on unrelated host msg | 80×24 | `0` | `<= 100` (100 ns) | Non-matching message ignored, cached view | `BenchmarkModelUnrelatedMsg`, `TestModelIdleZeroTicks` |
| `adapters/bubbletea`: `Update` on `TickMsg` + `View` | 80×24 | `<= 5` (4 upstream `tea.Tick` + 1 view string) | `<= 300,000` (300 µs) | Measured `2.43 µs`, `487 B/op`, `5 allocs/op` | `BenchmarkModelTick80x24` |

## Measured Effect Baselines (T10)

Medians of six runs per sub-benchmark on the reference hardware above. `allocs/op` is `0` in every run. `B/op` is `0` except one `waves` 200×60 sample at `2 B/op` with `0 allocs/op` (runtime background allocation noise); `pprof` confirms no allocation samples in effect `Step`, `Player.Advance`, or `Player.AppendANSI`.

| Benchmark | Target `ns/op` | Median `ns/op` | `B/op` | `allocs/op` | Headroom |
|---|---|---|---|---|---|
| `BenchmarkEffectStep80x24/typewriter` | `<= 250,000` | `54,824` | `0` | `0` | 4.6× |
| `BenchmarkEffectStep80x24/wipe` | `<= 250,000` | `84,478` | `0` | `0` | 3.0× |
| `BenchmarkEffectStep80x24/slide` | `<= 250,000` | `92,952` | `0` | `0` | 2.7× |
| `BenchmarkEffectStep80x24/decrypt` | `<= 250,000` | `107,871` | `0` | `0` | 2.3× |
| `BenchmarkEffectStep80x24/rain` | `<= 250,000` | `118,701` | `0` | `0` | 2.1× |
| `BenchmarkEffectStep80x24/waves` | `<= 250,000` | `104,449` | `0` | `0` | 2.4× |
| `BenchmarkEffectStep80x24/colorshift` | `<= 250,000` | `143,955` | `0` | `0` | 1.7× |
| `BenchmarkEffectStep200x60/typewriter` | `<= 1,500,000` | `321,894` | `0` | `0` | 4.7× |
| `BenchmarkEffectStep200x60/wipe` | `<= 1,500,000` | `581,910` | `0` | `0` | 2.6× |
| `BenchmarkEffectStep200x60/slide` | `<= 1,500,000` | `563,682` | `0` | `0` | 2.7× |
| `BenchmarkEffectStep200x60/decrypt` | `<= 1,500,000` | `639,041` | `0` | `0` | 2.3× |
| `BenchmarkEffectStep200x60/rain` | `<= 1,500,000` | `689,212` | `0` | `0` | 2.2× |
| `BenchmarkEffectStep200x60/waves` | `<= 1,500,000` | `580,724` | `0` | `0` | 2.6× |
| `BenchmarkEffectStep200x60/colorshift` | `<= 1,500,000` | `803,215` | `0` | `0` | 1.9× |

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
5. Recalibrate this table on reference hardware whenever a benchmark or the reference host/toolchain changes; the `T10` calibration is the current baseline.
