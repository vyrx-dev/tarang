package tarang

import (
	"io"
	"time"
)

const defaultMaxStep = 100 * time.Millisecond

// Option configures a [Player] at construction time.
//
// Options apply left to right, so later options override earlier ones.
type Option func(*playerConfig)

type playerConfig struct {
	width, height int
	profile       ColorProfile
	seed          uint64
	reducedMotion bool
	maxStep       time.Duration
	baseStyle     Style
}

// WithSize lays the text out on a width by height grid.
//
// A non-positive dimension keeps the text's natural size on that axis.
func WithSize(width, height int) Option {
	return func(c *playerConfig) {
		c.width = width
		c.height = height
	}
}

// WithColorProfile sets the color profile used to render frames.
func WithColorProfile(p ColorProfile) Option {
	return func(c *playerConfig) {
		c.profile = p
	}
}

// WithSeed sets the deterministic seed passed to [Effect.Init].
func WithSeed(seed uint64) Option {
	return func(c *playerConfig) {
		c.seed = seed
	}
}

// WithReducedMotion renders the final text immediately instead of animating.
func WithReducedMotion(on bool) Option {
	return func(c *playerConfig) {
		c.reducedMotion = on
	}
}

// WithMaxStep clamps the largest dt that [Player.Advance] applies in one call.
//
// A non-positive dt is ignored, keeping the current clamp (100ms by default).
func WithMaxStep(dt time.Duration) Option {
	return func(c *playerConfig) {
		if dt > 0 {
			c.maxStep = dt
		}
	}
}

// WithBaseStyle sets the style used for static and reduced-motion text.
func WithBaseStyle(s Style) Option {
	return func(c *playerConfig) {
		c.baseStyle = s
	}
}

// Player drives an [Effect] over time and renders its frames as ANSI text.
//
// A Player is a single-goroutine state machine with no internal timers. A
// finished or paused Player costs nothing per host frame: Advance returns
// immediately and View returns the cached string.
type Player struct {
	text          string
	fx            Effect
	target        Target
	frame         *Frame
	cachedView    string
	elapsed       time.Duration
	maxStep       time.Duration
	seed          uint64
	profile       ColorProfile
	baseStyle     Style
	explicitW     int
	explicitH     int
	paused        bool
	done          bool
	reducedMotion bool
	viewDirty     bool
}

// New returns a Player that animates text with fx.
//
// A nil fx or reduced motion draws the final text immediately and starts done.
// Nil options are ignored.
func New(text string, fx Effect, opts ...Option) *Player {
	cfg := playerConfig{
		seed:    1,
		profile: ProfileTrueColor,
		maxStep: defaultMaxStep,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	p := &Player{
		text:          text,
		fx:            fx,
		seed:          cfg.seed,
		profile:       cfg.profile,
		maxStep:       cfg.maxStep,
		baseStyle:     cfg.baseStyle,
		explicitW:     cfg.width,
		explicitH:     cfg.height,
		reducedMotion: cfg.reducedMotion,
	}
	p.target = ParseTarget(text, cfg.width, cfg.height)
	p.frame = NewFrame(p.target.Width, p.target.Height)
	p.start()
	return p
}

// start renders either the static target or the effect's first frame.
func (p *Player) start() {
	if p.reducedMotion || p.fx == nil {
		p.drawStatic()
		return
	}
	p.fx.Init(p.target, p.seed)
	_, p.done = p.fx.Step(0, p.frame)
	p.viewDirty = true
}

// drawStatic paints every target glyph in the base style and marks the player
// finished.
func (p *Player) drawStatic() {
	p.frame.Clear(Style{})
	for _, g := range p.target.Glyphs {
		p.frame.SetGlyph(g.X, g.Y, g, p.baseStyle)
	}
	p.done = true
	p.viewDirty = true
}

// Advance moves the animation forward by dt and reports whether the frame
// changed.
//
// dt is clamped to the configured maximum step. Paused or finished players
// ignore the call and return false.
func (p *Player) Advance(dt time.Duration) bool {
	if p.paused || p.done || dt <= 0 {
		return false
	}
	if dt > p.maxStep {
		dt = p.maxStep
	}

	p.elapsed += dt
	changed, done := p.fx.Step(dt, p.frame)
	if changed {
		p.viewDirty = true
	}
	if done {
		p.done = true
	}
	return changed
}

// View returns the current frame as ANSI text.
//
// The string is rebuilt only when the frame changed, so repeated calls between
// advances allocate nothing.
func (p *Player) View() string {
	if p.viewDirty {
		p.cachedView = p.frame.String(p.profile)
		p.viewDirty = false
	}
	return p.cachedView
}

// AppendANSI appends the current frame as ANSI text to dst without allocating
// when dst has enough capacity.
func (p *Player) AppendANSI(dst []byte) []byte {
	return p.frame.AppendANSI(dst, p.profile)
}

// WriteANSI writes the current frame as ANSI text to w.
func (p *Player) WriteANSI(w io.Writer) (int, error) {
	return p.frame.WriteANSI(w, p.profile)
}

// Frame returns the player's cell grid.
//
// The pointer is valid until the next mutating call.
func (p *Player) Frame() *Frame {
	return p.frame
}

// Done reports whether the animation has finished or was never started.
func (p *Player) Done() bool {
	return p.done
}

// Paused reports whether Advance is currently suspended.
func (p *Player) Paused() bool {
	return p.paused
}

// Pause suspends Advance until [Player.Resume].
func (p *Player) Pause() {
	p.paused = true
}

// Resume continues a paused player.
func (p *Player) Resume() {
	p.paused = false
}

// Reset rewinds the effect and clears elapsed time, keeping text, size, and the
// paused state.
func (p *Player) Reset() {
	p.elapsed = 0
	if p.reducedMotion || p.fx == nil {
		p.drawStatic()
		return
	}

	p.done = false
	p.fx.Reset()
	_, p.done = p.fx.Step(0, p.frame)
	p.viewDirty = true
}

// Resize re-lays out the text on a width by height grid.
//
// A non-positive dimension restores natural sizing on that axis. A finished or
// static player redraws the final text; a running player restarts its effect at
// the new size. The paused state is preserved.
func (p *Player) Resize(width, height int) {
	p.explicitW = width
	p.explicitH = height
	p.target = ParseTarget(p.text, width, height)
	p.frame.Resize(p.target.Width, p.target.Height)
	p.viewDirty = true

	if p.done || p.reducedMotion || p.fx == nil {
		p.drawStatic()
		return
	}

	p.fx.Init(p.target, p.seed)
	p.elapsed = 0
	_, p.done = p.fx.Step(0, p.frame)
}

// SetText replaces the animated text and restarts the animation.
//
// Size constraints and the paused state are preserved.
func (p *Player) SetText(text string) {
	p.text = text
	p.target = ParseTarget(text, p.explicitW, p.explicitH)
	p.frame.Resize(p.target.Width, p.target.Height)
	p.elapsed = 0
	p.done = false
	p.start()
}

// Elapsed returns the animation time accumulated by Advance.
func (p *Player) Elapsed() time.Duration {
	return p.elapsed
}

// Size returns the current frame width and height in cells.
func (p *Player) Size() (width, height int) {
	return p.frame.Width(), p.frame.Height()
}
