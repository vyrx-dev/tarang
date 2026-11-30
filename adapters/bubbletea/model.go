// Package bubbletea adapts a [tarang.Player] to a Bubble Tea v2 component.
package bubbletea

import (
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang"
)

const (
	minFPS = 1
	maxFPS = 120
)

// nextID assigns each Model a unique identity for its lifetime.
var nextID atomic.Int64

// TickMsg asks the model to advance its animation.
//
// ID scopes the message to the model that scheduled it and Tag rejects ticks
// that outlived a pause, reset, or text change.
type TickMsg struct {
	ID   int
	Tag  int
	Time time.Time
}

// DoneMsg reports that the animation scheduled by model ID has finished.
type DoneMsg struct {
	ID int
}

// Option configures a [Model] at construction time.
type Option func(*modelConfig)

type modelConfig struct {
	fps        int
	autoResize bool
	autoEnv    bool
	now        func() time.Time
	playerOpts []tarang.Option
}

// WithFPS sets the tick rate, clamped to [1, 120] frames per second.
func WithFPS(fps int) Option {
	return func(c *modelConfig) {
		c.fps = fps
	}
}

// WithAutoResize resizes the animation to the host window.
func WithAutoResize(on bool) Option {
	return func(c *modelConfig) {
		c.autoResize = on
	}
}

// WithAutoEnv applies [tarang.FromEnv] before caller player options, so
// explicit options still win.
func WithAutoEnv() Option {
	return func(c *modelConfig) {
		c.autoEnv = true
	}
}

// WithClock injects the wall clock used to timestamp ticks.
//
// A nil clock is ignored, keeping time.Now.
func WithClock(now func() time.Time) Option {
	return func(c *modelConfig) {
		if now != nil {
			c.now = now
		}
	}
}

// WithPlayerOptions forwards options to [tarang.New].
func WithPlayerOptions(opts ...tarang.Option) Option {
	return func(c *modelConfig) {
		c.playerOpts = append(c.playerOpts, opts...)
	}
}

// Model animates text inside a Bubble Tea v2 program.
//
// Model is a value type; pass the value returned by Update back to the host.
// A finished or paused model schedules no ticks, so an idle model costs nothing
// per host frame.
type Model struct {
	id         int
	tag        int
	interval   time.Duration
	autoResize bool
	now        func() time.Time
	lastTick   time.Time
	player     *tarang.Player
}

// New returns a Model that animates text with fx.
func New(text string, fx tarang.Effect, opts ...Option) Model {
	cfg := modelConfig{fps: 30, now: time.Now}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	fps := min(max(cfg.fps, minFPS), maxFPS)
	playerOpts := make([]tarang.Option, 0, len(cfg.playerOpts)+1)
	if cfg.autoEnv {
		playerOpts = append(playerOpts, tarang.FromEnv())
	}
	playerOpts = append(playerOpts, cfg.playerOpts...)

	return Model{
		id:         int(nextID.Add(1)),
		tag:        1,
		interval:   time.Second / time.Duration(fps),
		autoResize: cfg.autoResize,
		now:        cfg.now,
		lastTick:   cfg.now(),
		player:     tarang.New(text, fx, playerOpts...),
	}
}

// Init schedules the first tick unless the animation is already finished or
// paused.
//
// Init has a value receiver and never mutates the model.
func (m Model) Init() tea.Cmd {
	if m.player.Done() || m.player.Paused() {
		return nil
	}
	return m.tick()
}

// Update handles ticks, window resizes, and unrelated host messages.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case TickMsg:
		return m.updateTick(msg)
	case tea.WindowSizeMsg:
		if m.autoResize {
			m.player.Resize(msg.Width, msg.Height)
		}
		return m, nil
	default:
		return m, nil
	}
}

func (m Model) updateTick(msg TickMsg) (Model, tea.Cmd) {
	if msg.ID != m.id || msg.Tag != m.tag || m.player.Paused() || m.player.Done() {
		return m, nil
	}

	dt := msg.Time.Sub(m.lastTick)
	if dt <= 0 {
		dt = m.interval
	}
	m.lastTick = msg.Time
	m.player.Advance(dt)
	m.tag++

	if m.player.Done() {
		id := m.id
		return m, func() tea.Msg { return DoneMsg{ID: id} }
	}
	return m, m.tick()
}

// tick returns a command that delivers a tick for the current tag.
func (m Model) tick() tea.Cmd {
	id, tag, interval := m.id, m.tag, m.interval
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return TickMsg{ID: id, Tag: tag, Time: t}
	})
}

// View returns the current frame as ANSI text.
func (m Model) View() string {
	return m.player.View()
}

// ID returns the model's unique instance identifier.
func (m Model) ID() int {
	return m.id
}

// Done reports whether the animation has finished.
func (m Model) Done() bool {
	return m.player.Done()
}

// Paused reports whether the animation is suspended.
func (m Model) Paused() bool {
	return m.player.Paused()
}

// Pause suspends the animation and discards any in-flight tick.
func (m *Model) Pause() {
	m.player.Pause()
	m.tag++
}

// Resume continues a paused animation and schedules its next tick.
func (m *Model) Resume() tea.Cmd {
	m.player.Resume()
	if m.player.Done() {
		return nil
	}
	m.lastTick = m.now()
	m.tag++
	return m.tick()
}

// Reset restarts the animation from the beginning.
func (m *Model) Reset() tea.Cmd {
	m.player.Reset()
	return m.restart()
}

// SetText replaces the animated text and restarts the animation.
func (m *Model) SetText(text string) tea.Cmd {
	m.player.SetText(text)
	return m.restart()
}

// restart schedules a tick when the animation can still run.
func (m *Model) restart() tea.Cmd {
	m.tag++
	m.lastTick = m.now()
	if m.player.Done() || m.player.Paused() {
		return nil
	}
	return m.tick()
}

// SetSize resizes the animation to a width by height cell grid.
func (m *Model) SetSize(width, height int) {
	m.player.Resize(width, height)
}

// Player returns the underlying tarang player.
func (m Model) Player() *tarang.Player {
	return m.player
}
