# Architecture

Tarang keeps layout, animation state, and rendering separate. The host supplies time and decides where each frame is drawn.

## Packages and dependencies

| Package | Owns |
| --- | --- |
| `tarang` | Target layout, frame storage, ANSI serialization, and player lifecycle. Its only external dependency is `rivo/uniseg`. |
| `ease` | Pure progress-to-progress functions. |
| `effects` | Built-in animation state machines and the factory registry. |
| `adapters/bubbletea` | Tick commands and message handling in a separate module. |

The core starts no goroutines and reads no wall clock. Process environment access is confined to `FromEnv`. See the [design decisions](decisions/) for historical rationale and the [API reference](API.md) for the current public surface.

## Per-frame data flow

1. `ParseTarget` lays out visible grapheme clusters into a `Target`. ASCII spaces occupy columns and are omitted from `Target.Glyphs`.
2. The player allocates or resizes the frame, initializes the effect with the target and seed, and calls `Step(0, frame)`. Static players draw the target directly.
3. On an active update, the player accumulates the clamped elapsed time and calls `Step(dt, frame)`. A true `changed` invalidates the ANSI view cache. A true `done` stops future advances until playback restarts.
4. The host reads the grid or serializes the frame. Repeated `View` calls reuse the cached string until the next invalidation.

## Cell grid and ANSI encoding

A `Frame` stores a flat, row-major cell buffer. A wide glyph occupies one lead cell of width two and one continuation cell of width zero. `Set` owns the invariant: an overhanging wide write is ignored, and writing over either half clears the remaining half. Serialize only the lead. For a cell-based host, follow the same rule when [blitting into a region](INTEGRATION.md#tcell).

`AppendANSI` traverses the whole grid. It emits style changes between adjacent cells using ANSI Select Graphic Rendition (SGR) codes. Palette quantization happens before comparing styles, so two colors that map to the same index need no transition. Hosts that want a diff between frames can compare or render cells themselves. Tarang tracks whether the frame changed and minimizes escape sequences inside each serialized frame.

## Ownership and lifecycle

Keep a player, its effect, and its frame on one goroutine or serialize their access externally. Treat `Frame()` as a read-only borrow of mutable storage valid until the next player mutation. Effects may retain their target as read-only layout. `AppendANSI` writes to caller-owned storage, while `WriteANSI` uses the frame's reusable scratch buffer.

Layout changes can allocate. Steady-state effect steps and ANSI appends with spare destination capacity are allocation-free. The first serialization may grow scratch storage and a dirty `View` can allocate its result string. See [performance budgets](PERF-BUDGETS.md) for the tested paths.

The [player lifecycle](CONFIGURATION.md#resize-and-replay) is independent of the scheduler. The Bubble Tea adapter keeps the underlying player by pointer and returns its own model by value so the host can retain updated tick timestamps and tags.

## Add a built-in effect

1. Implement the [effect contract](API.md#effects-and-composition) using a constructor with usable defaults. Keep random state local and seed it during initialization.
2. Draw the intended final text when reporting completion. Use `SetGlyph` for target glyphs and preserve the wide-cell invariant when moving them.
3. Test fixed seeds and step durations, empty input, small grids, Unicode, completion, and replay. Use the existing effect matrix for regression and allocation coverage.
4. Register the canonical lowercase name in `effects/registry.go` and document the constructor in the [catalog](EFFECTS.md). Keep the visual implementation independent of other projects.
