package bubbletea

import (
	"strings"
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

func TestModelPauseResume(t *testing.T) {
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }

	m := New("amit", effects.Typewriter(), WithClock(clock))
	if m.Init() == nil {
		t.Fatal("expected initial tick")
	}

	m.Pause()
	if !m.Paused() {
		t.Fatal("expected paused model")
	}
	if cmd := m.Init(); cmd != nil {
		t.Fatal("paused model must not schedule ticks")
	}
	if _, cmd := m.Update(TickMsg{ID: m.ID(), Tag: m.tag, Time: now}); cmd != nil {
		t.Fatal("paused model must discard ticks")
	}

	cmd := m.Resume()
	if m.Paused() {
		t.Fatal("expected running model")
	}
	if cmd == nil {
		t.Fatal("resume must schedule a tick")
	}
	msg, ok := cmd().(TickMsg)
	if !ok || msg.ID != m.ID() || msg.Tag != m.tag {
		t.Fatalf("resume cmd produced %#v, want current ID and tag", msg)
	}

	m.Pause()
	m.Reset()
	if cmd := m.Reset(); cmd != nil {
		t.Fatal("reset of a paused model must not schedule ticks")
	}
}

func BenchmarkModelUnrelatedMsg(b *testing.B) {
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }

	m := New("amit", effects.Typewriter(), WithClock(clock))
	msg := tea.KeyPressMsg{}

	b.ReportAllocs()
	for b.Loop() {
		var cmd tea.Cmd
		m, cmd = m.Update(msg)
		if cmd != nil {
			b.Fatal("unrelated message must not schedule a command")
		}
	}
}

func BenchmarkModelTick80x24(b *testing.B) {
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	text := strings.Repeat("tarang bubble tea adapter ", 32)

	m := New(text,
		effects.Typewriter(effects.WithTypewriterDuration(16*time.Second)),
		WithFPS(120),
		WithClock(clock),
		WithPlayerOptions(tarang.WithSize(80, 24)),
	)

	b.ReportAllocs()
	for b.Loop() {
		// Loop the finite reveal so every tick changes the frame.
		if m.Done() {
			m.Reset()
		}
		now = now.Add(16 * time.Millisecond)
		var cmd tea.Cmd
		m, cmd = m.Update(TickMsg{ID: m.ID(), Tag: m.tag, Time: now})
		if cmd == nil {
			b.Fatal("tick must schedule the next frame")
		}
		_ = m.View()
	}
}
