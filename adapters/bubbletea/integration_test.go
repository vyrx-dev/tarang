package bubbletea_test

import (
	"context"
	"io"
	"runtime"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

const tickFPS = 120

func fixedClock(now time.Time) func() time.Time {
	return func() time.Time { return now }
}

func mustTick(t *testing.T, cmd tea.Cmd) bubbletea.TickMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a tick command")
	}
	raw := cmd()
	msg, ok := raw.(bubbletea.TickMsg)
	if !ok {
		t.Fatalf("tick command produced %T, want TickMsg", raw)
	}
	return msg
}

// pairModel hosts two independent banners in one parent tea.Model.
type pairModel struct {
	left  bubbletea.Model
	right bubbletea.Model
}

func (m pairModel) Init() tea.Cmd {
	return tea.Batch(m.left.Init(), m.right.Init())
}

func (m pairModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var leftCmd, rightCmd tea.Cmd
	m.left, leftCmd = m.left.Update(msg)
	m.right, rightCmd = m.right.Update(msg)
	return m, tea.Batch(leftCmd, rightCmd)
}

func (m pairModel) View() tea.View {
	return tea.NewView(m.left.View() + "\n" + m.right.View())
}

func TestMultiInstanceIsolation(t *testing.T) {
	base := time.Unix(1000, 0)
	clock := fixedClock(base)
	opts := []bubbletea.Option{bubbletea.WithFPS(tickFPS), bubbletea.WithClock(clock)}

	pair := pairModel{
		left:  bubbletea.New("alpha", effects.Typewriter(effects.WithTypewriterDuration(200*time.Millisecond)), opts...),
		right: bubbletea.New("bravo", effects.Typewriter(effects.WithTypewriterDuration(200*time.Millisecond)), opts...),
	}
	if pair.left.ID() == pair.right.ID() {
		t.Fatalf("models share identity %d", pair.left.ID())
	}

	rightBefore := pair.right.View()
	leftTick := mustTick(t, pair.left.Init())
	leftTick.Time = base.Add(50 * time.Millisecond)

	updated, _ := pair.Update(leftTick)
	pair = updated.(pairModel)

	if got := pair.left.Player().Elapsed(); got != 50*time.Millisecond {
		t.Fatalf("left elapsed = %v, want 50ms", got)
	}
	if got := pair.right.Player().Elapsed(); got != 0 {
		t.Fatalf("left tick advanced right to %v, want 0", got)
	}
	if got := pair.right.View(); got != rightBefore {
		t.Fatalf("left tick changed right view:\ngot %q\nwant %q", got, rightBefore)
	}

	leftElapsed := pair.left.Player().Elapsed()
	rightTick := mustTick(t, pair.right.Init())
	rightTick.Time = base.Add(50 * time.Millisecond)

	updated, _ = pair.Update(rightTick)
	pair = updated.(pairModel)

	if got := pair.left.Player().Elapsed(); got != leftElapsed {
		t.Fatalf("right tick changed left elapsed to %v, want %v", got, leftElapsed)
	}
	if got := pair.right.Player().Elapsed(); got != 50*time.Millisecond {
		t.Fatalf("right elapsed = %v, want 50ms", got)
	}
}

func TestPauseResumeResetSetText(t *testing.T) {
	base := time.Unix(2000, 0)
	clock := fixedClock(base)
	m := bubbletea.New(
		"alpha",
		effects.Typewriter(effects.WithTypewriterDuration(400*time.Millisecond)),
		bubbletea.WithFPS(tickFPS),
		bubbletea.WithClock(clock),
	)

	inflight := mustTick(t, m.Init())
	m.Pause()
	if !m.Paused() {
		t.Fatal("Pause did not suspend the model")
	}
	if cmd := m.Init(); cmd != nil {
		t.Fatal("paused model must not schedule ticks")
	}

	var cmd tea.Cmd
	m, cmd = m.Update(inflight)
	if cmd != nil {
		t.Fatal("paused model must discard an in-flight tick")
	}
	if got := m.Player().Elapsed(); got != 0 {
		t.Fatalf("paused tick advanced elapsed to %v", got)
	}

	resumeCmd := m.Resume()
	if m.Paused() {
		t.Fatal("Resume did not continue the model")
	}
	tick := mustTick(t, resumeCmd)
	tick.Time = base.Add(50 * time.Millisecond)
	m, cmd = m.Update(tick)
	if got := m.Player().Elapsed(); got != 50*time.Millisecond {
		t.Fatalf("elapsed after resume = %v, want 50ms", got)
	}
	if cmd == nil {
		t.Fatal("running model must schedule the next tick")
	}

	inflight = mustTick(t, cmd)
	resetCmd := m.Reset()
	if got := m.Player().Elapsed(); got != 0 {
		t.Fatalf("Reset left elapsed at %v", got)
	}
	m, cmd = m.Update(inflight)
	if cmd != nil {
		t.Fatal("Reset must discard a tick scheduled before the reset")
	}
	if got := m.Player().Elapsed(); got != 0 {
		t.Fatalf("stale tick after Reset advanced elapsed to %v", got)
	}
	tick = mustTick(t, resetCmd)
	tick.Time = base.Add(50 * time.Millisecond)
	m, cmd = m.Update(tick)
	if got := m.Player().Elapsed(); got != 50*time.Millisecond {
		t.Fatalf("elapsed after reset tick = %v, want 50ms", got)
	}
	if cmd == nil {
		t.Fatal("reset model must schedule the next tick")
	}

	inflight = mustTick(t, cmd)
	setCmd := m.SetText("newword")
	if w, h := m.Player().Size(); w != 7 || h != 1 {
		t.Fatalf("size after SetText = %dx%d, want 7x1", w, h)
	}
	if got := m.Player().Elapsed(); got != 0 {
		t.Fatalf("SetText left elapsed at %v", got)
	}
	m, cmd = m.Update(inflight)
	if cmd != nil {
		t.Fatal("SetText must discard a tick scheduled before the text change")
	}
	if got := m.Player().Elapsed(); got != 0 {
		t.Fatalf("stale tick after SetText advanced elapsed to %v", got)
	}
	tick = mustTick(t, setCmd)
	tick.Time = base.Add(50 * time.Millisecond)
	m, cmd = m.Update(tick)
	if got := m.Player().Elapsed(); got != 50*time.Millisecond {
		t.Fatalf("elapsed after SetText tick = %v, want 50ms", got)
	}
	if cmd == nil {
		t.Fatal("SetText model must schedule the next tick")
	}
}

func TestAutoResize(t *testing.T) {
	tests := []struct {
		name    string
		options []bubbletea.Option
		wantW   int
		wantH   int
	}{
		{
			name:    "enabled",
			options: []bubbletea.Option{bubbletea.WithAutoResize(true)},
			wantW:   20,
			wantH:   5,
		},
		{
			name:  "default disabled",
			wantW: 4,
			wantH: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := time.Unix(3000, 0)
			opts := append([]bubbletea.Option{
				bubbletea.WithFPS(tickFPS),
				bubbletea.WithClock(fixedClock(base)),
			}, tt.options...)
			m := bubbletea.New("amit", effects.Typewriter(), opts...)

			if w, h := m.Player().Size(); w != 4 || h != 1 {
				t.Fatalf("initial size = %dx%d, want 4x1", w, h)
			}

			var cmd tea.Cmd
			m, cmd = m.Update(tea.WindowSizeMsg{Width: 20, Height: 5})
			if cmd != nil {
				t.Fatal("WindowSizeMsg must not schedule a command")
			}
			if w, h := m.Player().Size(); w != tt.wantW || h != tt.wantH {
				t.Fatalf("size after WindowSizeMsg = %dx%d, want %dx%d", w, h, tt.wantW, tt.wantH)
			}
		})
	}
}

func TestAutoEnvReducedMotion(t *testing.T) {
	t.Setenv("REDUCED_MOTION", "1")

	m := bubbletea.New("amit", effects.Typewriter(), bubbletea.WithAutoEnv())
	if !m.Done() {
		t.Fatal("WithAutoEnv must finish immediately when REDUCED_MOTION is set")
	}
	if cmd := m.Init(); cmd != nil {
		t.Fatal("reduced-motion model must not schedule ticks")
	}

	before := m.Player().Elapsed()
	var cmd tea.Cmd
	m, cmd = m.Update(bubbletea.TickMsg{ID: m.ID(), Tag: 1, Time: time.Unix(4000, 0)})
	if cmd != nil {
		t.Fatal("reduced-motion model must ignore ticks")
	}
	if got := m.Player().Elapsed(); got != before {
		t.Fatalf("reduced-motion tick advanced elapsed to %v", got)
	}
	if !m.Done() {
		t.Fatal("reduced-motion model must stay done")
	}
}

// programModel is the minimal host that quits once its banner reports DoneMsg.
type programModel struct {
	banner bubbletea.Model
	done   bool
}

func (m programModel) Init() tea.Cmd {
	return m.banner.Init()
}

func (m programModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.banner, cmd = m.banner.Update(msg)
	if done, ok := msg.(bubbletea.DoneMsg); ok && done.ID == m.banner.ID() {
		m.done = true
		return m, tea.Quit
	}
	return m, cmd
}

func (m programModel) View() tea.View {
	return tea.NewView(m.banner.View())
}

func TestHeadlessProgram(t *testing.T) {
	const budget = 2 * time.Second
	before := runtime.NumGoroutine()

	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	banner := bubbletea.New(
		"amit",
		effects.Typewriter(effects.WithTypewriterDuration(60*time.Millisecond)),
		bubbletea.WithFPS(tickFPS),
	)
	p := tea.NewProgram(
		programModel{banner: banner},
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
		tea.WithInput(nil),
		tea.WithContext(ctx),
		tea.WithOutput(io.Discard),
	)

	start := time.Now()
	final, err := p.Run()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("headless program failed after %v: %v", elapsed, err)
	}
	if elapsed >= budget {
		t.Fatalf("headless program took %v, budget %v", elapsed, budget)
	}

	model, ok := final.(programModel)
	if !ok {
		t.Fatalf("final model has type %T, want programModel", final)
	}
	if !model.done || !model.banner.Done() {
		t.Fatalf("program quit before the banner finished: done=%v bannerDone=%v", model.done, model.banner.Done())
	}

	// Bubble Tea's startup helper goroutines exit asynchronously once the
	// program context is canceled; yield until they retire before counting.
	for tries := 0; runtime.NumGoroutine() > before && tries < 1000; tries++ {
		runtime.Gosched()
	}
	if after := runtime.NumGoroutine(); after > before {
		buf := make([]byte, 1<<16)
		n := runtime.Stack(buf, true)
		t.Fatalf("goroutine leak: %d before, %d after\n%s", before, after, buf[:n])
	}
}
