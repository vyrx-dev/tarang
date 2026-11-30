---
id: T06
title: Bubble Tea v2 adapter sub-module and example
branch: feat/m2-bubbletea
depends: [T05T, T05P]
effort: high
parallel_safe: false
---
## Goal
Create the independent `adapters/bubbletea` Go module wrapping `tarang.Player` as a Bubble Tea v2 component (`Init`/`Update`/`View() string`) with zero idle ticks and a runnable example.

## Contract
`docs/ARCHITECTURE.md` §2.7; `docs/API.md` ("Quick Start (Bubble Tea v2)", "Bubble Tea v2 Adapter Options"); ADR-0005.

## Files
- create `adapters/bubbletea/go.mod`: module `github.com/vyrx-dev/tarang/adapters/bubbletea`, `replace github.com/vyrx-dev/tarang => ../..`, require `charm.land/bubbletea/v2 v2.2.0`
- create `adapters/bubbletea/model.go`: `TickMsg`, `DoneMsg`, `Option`, `WithFPS`, `WithAutoResize`, `WithAutoEnv`, `WithClock`, `WithPlayerOptions`, `Model`, `New`, `Init`, `Update`, `View`, `ID`, `Done`, `Paused`, `Pause`, `Resume`, `Reset`, `SetText`, `SetSize`, `Player`
- create `adapters/bubbletea/model_test.go`: acceptance tests below plus benchmarks
- create `adapters/bubbletea/examples/basic/main.go`: minimal Bubble Tea v2 app animating `"amit"` inside `View()`

## Behavior
1. Assign each `New(...)` instance a unique `id` via package-level `atomic.Int64.Add(1)`. Initialize `m.tag = 1` and `m.lastTick = m.now()` in `New` (default clock `time.Now`; `WithClock(nil)` is ignored and keeps `time.Now`).
2. Default FPS is `30`; `WithFPS(fps)` clamps `< 1` to `1` and `> 120` to `120`. Interval is `time.Second / time.Duration(fps)`.
3. `WithAutoEnv()` prepends `tarang.FromEnv()` before any `WithPlayerOptions(...)` so explicit caller options override environment variables.
4. `Init()` (value receiver — MUST NOT mutate `m`): if `m.player.Done() || m.player.Paused()`, return `nil`. Otherwise capture `id, tag, interval := m.id, m.tag, m.interval` and return `tea.Tick(interval, func(t time.Time) tea.Msg { return TickMsg{ID: id, Tag: tag, Time: t} })`.
5. `Update(msg)`:
   - `TickMsg`: if `msg.ID != m.id || msg.Tag != m.tag || m.player.Paused() || m.player.Done()`, return `(m, nil)`. Compute `dt := msg.Time.Sub(m.lastTick)`; if `dt <= 0` use `m.interval`; set `m.lastTick = msg.Time`. Call `m.player.Advance(dt)` and increment `m.tag`. If `m.player.Done()`, return `(m, func() tea.Msg { return DoneMsg{ID: m.id} })` (zero further ticks!). Else capture `id, tag, interval := m.id, m.tag, m.interval` and return `(m, tea.Tick(interval, func(t time.Time) tea.Msg { return TickMsg{ID: id, Tag: tag, Time: t} }))`.
   - `tea.WindowSizeMsg`: if `m.autoResize`, call `m.player.Resize(msg.Width, msg.Height)`. Return `(m, nil)`.
   - Any other `tea.Msg`: return `(m, nil)` immediately with 0 allocations.
6. `Pause()`: calls `m.player.Pause()` and increments `m.tag` so any in-flight tick is discarded.
7. `Resume()`: calls `m.player.Resume()`; if `!m.player.Done()`, resets `m.lastTick = m.now()`, increments `m.tag`, and returns next tick `tea.Cmd`; else returns `nil`.
8. `Reset()` / `SetText(text)`: forwards to `m.player`, increments `m.tag`, resets `m.lastTick = m.now()`; returns next tick `tea.Cmd` iff `!m.player.Done() && !m.player.Paused()`.
9. `SetSize(width, height int)`: forwards to `m.player.Resize(width, height)`.

## Acceptance tests
```go
// adapters/bubbletea/model_test.go
package bubbletea

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestModelIdleZeroTicks(t *testing.T) {
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }

	m := New("amit",
		effects.Typewriter(effects.WithTypewriterDuration(100*time.Millisecond)),
		WithFPS(120),
		WithClock(clock),
	)
	initCmd := m.Init()
	if initCmd == nil {
		t.Fatal("expected initial tick cmd")
	}
	// Executing Init's cmd must produce a TickMsg whose Tag matches caller's m (value receiver safety)
	firstMsg, ok := initCmd().(TickMsg)
	if !ok || firstMsg.ID != m.ID() || firstMsg.Tag != m.tag {
		t.Fatalf("Init cmd produced %#v, want TickMsg{ID:%d, Tag:%d}", firstMsg, m.ID(), m.tag)
	}

	// Unrelated msg returns nil cmd and 0 allocs
	var cmd tea.Cmd
	allocs := testing.AllocsPerRun(50, func() {
		m, cmd = m.Update(tea.KeyPressMsg{})
	})
	if cmd != nil || allocs != 0 {
		t.Fatalf("unrelated msg: cmd=%v allocs=%v", cmd, allocs)
	}

	// Wrong ID or stale Tag ignored
	m, cmd = m.Update(TickMsg{ID: m.ID() + 99, Tag: m.tag, Time: now.Add(50 * time.Millisecond)})
	if cmd != nil {
		t.Fatal("wrong ID tick must be ignored")
	}
	m, cmd = m.Update(TickMsg{ID: m.ID(), Tag: m.tag - 1, Time: now.Add(50 * time.Millisecond)})
	if cmd != nil {
		t.Fatal("stale tag tick must be ignored")
	}

	// Advance to completion -> emits DoneMsg, then stops ticking
	now = now.Add(100 * time.Millisecond)
	m, cmd = m.Update(TickMsg{ID: m.ID(), Tag: m.tag, Time: now})
	if !m.Done() || cmd == nil {
		t.Fatalf("expected Done()=true and DoneMsg cmd, got done=%v cmd=%v", m.Done(), cmd)
	}
	if _, ok := cmd().(DoneMsg); !ok {
		t.Fatalf("expected DoneMsg, got %T", cmd())
	}
	// Further ticks return nil
	m, cmd = m.Update(TickMsg{ID: m.ID(), Tag: m.tag, Time: now.Add(50 * time.Millisecond)})
	if cmd != nil {
		t.Fatal("completed model must never schedule ticks")
	}
}
```

## Benchmarks and budgets
Implement in `adapters/bubbletea/model_test.go`:
- `BenchmarkModelUnrelatedMsg`: `0 allocs/op`, `<= 100 ns/op`
- `BenchmarkModelTick80x24`: `<= 3 allocs/op`, `<= 300,000 ns/op`

## Dependencies
In `adapters/bubbletea`: `go get charm.land/bubbletea/v2@v2.2.0` (root `go.mod` must remain unchanged).

## Commits
1. `feat(bubbletea): add Bubble Tea v2 adapter sub-module`: `adapters/bubbletea/go.mod`, `adapters/bubbletea/go.sum`, `adapters/bubbletea/model.go`, `adapters/bubbletea/model_test.go`
2. `docs(examples): add Bubble Tea v2 basic example`: `adapters/bubbletea/examples/basic/main.go`

## Verify
`(cd adapters/bubbletea && go test -race -count=1 ./... && go build ./examples/basic)` passes; root `go.mod` has no `bubbletea` entry; `./scripts/gate.sh` passes.

## Out of scope
No `tcell`/`tview` adapters; no `teatest/v2` dependency; no edits to root `go.mod`.
