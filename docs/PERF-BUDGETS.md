# Performance budgets

The allocation targets apply after initialization and buffer warmup. `Player.AppendANSI(dst[:0])` can reuse caller storage if its capacity holds the frame. Initial layout, buffer growth, and string creation for dirty views have separate costs.

## Budgets

Latency targets are for the reference host. Allocation tests are the hard gate where listed. The adapter tick allocation target includes the upstream Bubble Tea command and the rendered string.

| Path | Grid | Allocations/op | Target latency | Coverage |
| --- | --- | --- | --- | --- |
| Uniform `Frame.AppendANSI` | 80×24 | 0 | 40 µs | `BenchmarkFrameAppendANSI80x24Uniform`, `TestFrameZeroAlloc` |
| Per-cell RGB `Frame.AppendANSI` | 80×24 | 0 | 180 µs | `BenchmarkFrameAppendANSI80x24Gradient`, `TestFrameZeroAlloc` |
| Per-cell RGB `Frame.AppendANSI` | 200×60 | 0 | 1.1 ms | `BenchmarkFrameAppendANSI200x60Gradient` |
| `Advance` and `AppendANSI` | 80×24 | 0 | 250 µs | `BenchmarkEffectStep80x24`, `TestEffectsZeroAlloc` |
| `Advance` and `AppendANSI` | 200×60 | 0 | 1.5 ms | `BenchmarkEffectStep200x60` |
| Dirty `Player.View` | 80×24 | 1 with warm scratch | 260 µs | `BenchmarkPlayerViewDirty80x24`, `TestPlayerViewAllocs` |
| Cached `Player.View` | 80×24 | 0 | 50 ns | `BenchmarkPlayerViewCached`, `TestPlayerIdleZeroCost` |
| Idle `Player.Advance` | Any | 0 | 20 ns | `BenchmarkPlayerAdvanceIdle`, `TestPlayerIdleZeroCost` |
| Adapter update on unrelated message | 80×24 | 0 | 100 ns | `BenchmarkModelUnrelatedMsg` |
| Adapter tick and view | 80×24 | Up to 5 | 300 µs | `BenchmarkModelTick80x24` |

`TestEffectsZeroAlloc` measures reset, advance, and buffered serialization for the built-in matrix and compositions at 80×24. The effect benchmarks cover all 38 effects at both grid sizes. `TestModelIdleZeroTicks` checks that completed and paused animations stop scheduling ticks.

## Reference hardware baseline

The November 2026 calibration used an AMD Ryzen 5 5600H, 12 logical CPUs, `GOMAXPROCS=12`, Go 1.27.3, and `linux/amd64`. It covered seven effects. The slowest measured effect was `colorshift` at 144 µs per operation on 80×24 and 803 µs on 200×60. All seven measured zero allocations per operation. These historical medians describe that calibration.

## Measurement protocol

Run the [repository gate](../scripts/gate.sh) for formatting, vet, lint, race tests, and benchmark smoke tests in both modules. For a latency comparison, run the matching benchmarks on the base and candidate with the same toolchain, hardware, commands, and flags:

```sh
go test -run='^$' -bench=. -benchmem -count=6 ./...
```

Run the same command inside `adapters/bubbletea` for adapter measurements. Save the results and compare them with `benchstat`. A statistically significant latency regression above 10% calls for justification or optimization. Use an allocation profile to locate unexpected allocations and `testing.AllocsPerRun` for a deterministic regression check.
