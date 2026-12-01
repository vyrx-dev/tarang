package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// ColorShiftOption configures a [ColorShift] effect.
type ColorShiftOption func(*colorShiftConfig)

type colorShiftConfig struct {
	duration       time.Duration
	loop           bool
	dir            Direction
	dirSet         bool
	gradient       tarang.Gradient
	customGradient bool
}

// WithColorShiftDuration scales the whole finite animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithColorShiftDuration(d time.Duration) ColorShiftOption {
	return func(c *colorShiftConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithColorShiftLoop keeps the gradient cycling forever when on.
//
// A looping effect never reports done.
func WithColorShiftLoop(loop bool) ColorShiftOption {
	return func(c *colorShiftConfig) {
		c.loop = loop
	}
}

// WithColorShiftDirection sets the axis the gradient travels along.
//
// The default is terminaltexteffects' radial travel away from the text center.
func WithColorShiftDirection(dir Direction) ColorShiftOption {
	return func(c *colorShiftConfig) {
		c.dir = dir
		c.dirSet = true
	}
}

// WithColorShiftGradient sets the color ramp applied to the text.
//
// An empty gradient renders the text unstyled.
func WithColorShiftGradient(g tarang.Gradient) ColorShiftOption {
	return func(c *colorShiftConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE ColorShiftConfig defaults.
const (
	csGradientSteps  = 12
	csGradientFrames = 2
	csCycles         = 3
	csFinalSteps     = 8
)

var colorShiftDefaultStops = [7]tarang.Color{
	tarang.MustHex("#e81416"),
	tarang.MustHex("#ffa500"),
	tarang.MustHex("#faeb36"),
	tarang.MustHex("#79c314"),
	tarang.MustHex("#487de7"),
	tarang.MustHex("#4b369d"),
	tarang.MustHex("#70369d"),
}

// ColorShift slides a looping gradient across static glyphs, then settles into
// a vertical final gradient.
//
// Finite mode runs terminaltexteffects' default three cycles and final fade. In
// loop mode the gradient cycles forever.
func ColorShift(opts ...ColorShiftOption) tarang.Effect {
	cfg := colorShiftConfig{
		dir: LeftToRight,
		gradient: tarang.NewGradient(
			colorShiftDefaultStops[0],
			colorShiftDefaultStops[1],
			colorShiftDefaultStops[2],
			colorShiftDefaultStops[3],
			colorShiftDefaultStops[4],
			colorShiftDefaultStops[5],
			colorShiftDefaultStops[6],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &colorShift{
		duration:       cfg.duration,
		loop:           cfg.loop,
		dir:            cfg.dir,
		dirSet:         cfg.dirSet,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type colorShift struct {
	duration       time.Duration
	loop           bool
	dir            Direction
	dirSet         bool
	gradient       tarang.Gradient
	customGradient bool

	target     tarang.Target
	unstyled   bool
	spectrum   []tarang.Color
	palettes   []tarang.Color
	finals     []tarang.Color
	paletteLen int
	finalLen   int

	cycleTicks int
	totalTick  int

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init builds the looping travel spectrum, rotates it per glyph, and
// precomputes every glyph's nine-frame final gradient.
func (c *colorShift) Init(target tarang.Target, _ uint64) {
	c.target = target
	c.spectrum = c.spectrum[:0]
	c.palettes = c.palettes[:0]
	c.finals = c.finals[:0]
	c.paletteLen = 0
	c.finalLen = 0
	c.cycleTicks = 0
	c.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		c.Reset()
		return
	}

	c.unstyled = c.customGradient && len(c.gradient.Stops) == 0

	var stops []tarang.Color
	if c.customGradient {
		stops = c.gradient.Stops
	} else {
		stops = colorShiftDefaultStops[:]
	}
	loopSteps := []int{csGradientSteps}
	c.spectrum = csBuildLoopSpectrum(c.spectrum, stops, loopSteps)
	c.paletteLen = len(c.spectrum)
	if c.paletteLen == 0 {
		// An empty custom gradient still runs the default-length timeline.
		c.paletteLen = len(colorShiftDefaultStops)*csGradientSteps + 1
	}
	c.finalLen = csFinalSteps + 1
	c.cycleTicks = c.paletteLen * csGradientFrames
	c.totalTick = csCycles*c.cycleTicks + c.finalLen*csGradientFrames

	// The final gradient always uses the configured stops (or the TTE default
	// ramp) with the vertical direction.
	finalStops := stops
	if len(finalStops) == 0 {
		finalStops = colorShiftDefaultStops[:]
	}
	finalSteps := []int{csGradientSteps}
	finalSpectrum := tteBuildSpectrum(nil, finalStops, finalSteps)

	minX := target.Glyphs[0].X
	maxX := target.Glyphs[0].X + int(target.Glyphs[0].Width) - 1
	minY := target.Glyphs[0].Y
	maxY := target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if right := g.X + int(g.Width) - 1; right > maxX {
			maxX = right
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	if cap(c.palettes) < n*c.paletteLen {
		c.palettes = make([]tarang.Color, n*c.paletteLen)
	} else {
		c.palettes = c.palettes[:n*c.paletteLen]
	}
	if cap(c.finals) < n*c.finalLen {
		c.finals = make([]tarang.Color, n*c.finalLen)
	} else {
		c.finals = c.finals[:n*c.finalLen]
	}

	var ramp [csFinalSteps + 1]tarang.Color
	finalRampSteps := []int{csFinalSteps}
	for i, g := range target.Glyphs {
		if c.unstyled {
			continue
		}
		shift := c.travelShift(g, minX, maxX, minY, maxY)
		base := i * c.paletteLen
		for j := range c.paletteLen {
			c.palettes[base+j] = c.spectrum[mod(j+shift, c.paletteLen)]
		}

		frac := 0.0
		if maxY > minY {
			// TTE VERTICAL: the bottom row (maxY in top-down space) is 0.0.
			frac = float64(maxY-g.Y) / float64(maxY-minY)
		}
		finalColor := tteSpectrumAt(finalSpectrum, frac)
		pair := [2]tarang.Color{c.palettes[base+c.paletteLen-1], finalColor}
		copy(c.finals[i*c.finalLen:], tteBuildSpectrum(ramp[:0], pair[:], finalRampSteps))
	}

	// Dry-run the timeline once so an explicit duration maps its final tick.
	c.Reset()
	if c.totalTick > 0 {
		for !c.done {
			c.advanceTick()
		}
		c.totalTick = c.tick
	}
	c.Reset()
}

// travelShift returns terminaltexteffects' spectrum rotation for one glyph.
func (c *colorShift) travelShift(g tarang.Glyph, minX, maxX, minY, maxY int) int {
	if c.paletteLen == 0 || !c.dirSet {
		return csRadialShift(g, minX, maxX, minY, maxY, c.paletteLen)
	}
	w, h := c.target.Width, c.target.Height
	col := g.X + 1
	// TTE row values grow upward; Go's y grows downward.
	row := max(h-g.Y, 1)
	var index float64
	switch c.dir {
	case RightToLeft:
		index = -float64(col) / float64(max(1, w))
	case TopToBottom:
		index = float64(h-row+1) / float64(max(1, h))
	case BottomToTop:
		index = float64(row) / float64(max(1, h))
	case Diagonal:
		index = float64((h-row)+col) / float64(max(1, w+h))
	default:
		index = float64(col) / float64(max(1, w))
	}
	return int(float64(c.paletteLen) * index)
}

// csRadialShift reproduces TTE's radial travel direction index.
func csRadialShift(g tarang.Glyph, minX, maxX, minY, maxY, paletteLen int) int {
	centerX := float64(minX+maxX) / 2
	centerY := float64(minY+maxY) / 2
	maxDistance := math.Hypot(float64(maxX-minX)/2, float64((maxY-minY)/2)*2)
	if maxDistance == 0 {
		return 0
	}
	dist := math.Hypot(float64(g.X)-centerX, float64(float64(g.Y)-centerY)*2)
	return int(float64(paletteLen) * (dist / maxDistance))
}

// mod returns a non-negative remainder for positive n.
func mod(v, n int) int {
	if n <= 0 {
		return 0
	}
	v %= n
	if v < 0 {
		v += n
	}
	return v
}

// csBuildLoopSpectrum builds a gradient spectrum with TTE's closing transition
// from the last stop back to the first.
func csBuildLoopSpectrum(dst, stops []tarang.Color, steps []int) []tarang.Color {
	dst = dst[:0]
	if len(stops) == 0 {
		return dst
	}
	if len(stops) == 1 {
		return append(dst, stops[0])
	}
	dst = append(dst, stops[0])
	for pair := range len(stops) {
		a := stops[pair]
		b := stops[(pair+1)%len(stops)]
		stepCount := 1
		if len(steps) > 0 {
			if pair < len(steps) {
				stepCount = steps[pair]
			} else {
				stepCount = steps[len(steps)-1]
			}
		}
		if stepCount < 1 {
			stepCount = 1
		}
		for i := 1; i < stepCount; i++ {
			f := float64(i) / float64(stepCount)
			dst = append(dst, tarang.RGB(
				tteLerpChannel(a.R, b.R, f),
				tteLerpChannel(a.G, b.G, f),
				tteLerpChannel(a.B, b.B, f),
			))
		}
		dst = append(dst, b)
	}
	return dst
}

// Reset rewinds the gradient phase, keeping the target and options.
func (c *colorShift) Reset() {
	c.tick = 0
	c.elapsed = 0
	c.drawnInitial = false
	c.done = len(c.target.Glyphs) == 0
}

// Step advances the gradient phase by dt and draws the current frame.
func (c *colorShift) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(c.target.Glyphs) == 0 {
		if c.loop {
			if !c.drawnInitial {
				dst.Clear(tarang.Style{})
				c.drawnInitial = true
			}
			return false, false
		}
		if c.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		c.drawnInitial = true
		c.done = true
		return true, true
	}

	if c.done && c.drawnInitial {
		return false, true
	}

	if dt > 0 {
		c.elapsed += dt
	}

	if c.loop {
		return c.stepLoop(dt, dst)
	}

	targetTick := c.targetTick()

	if !c.drawnInitial {
		if c.duration > 0 && c.totalTick <= 1 && c.elapsed < c.duration {
			c.drawnInitial = true
			c.render(dst)
			return true, false
		}
		c.advanceTick()
		c.drawnInitial = true
		for c.tick < targetTick && !c.done {
			c.advanceTick()
		}
		c.render(dst)
		return true, c.finished()
	}

	if c.duration > 0 && c.totalTick <= 1 && c.elapsed < c.duration {
		return false, false
	}

	if targetTick <= c.tick {
		return false, false
	}

	for c.tick < targetTick && !c.done {
		c.advanceTick()
	}
	c.render(dst)
	return true, c.finished()
}

// stepLoop advances an endless gradient, honoring a per-cycle duration.
func (c *colorShift) stepLoop(_ time.Duration, dst *tarang.Frame) (bool, bool) {
	if c.paletteLen == 0 {
		return false, false
	}
	index := 0
	if c.duration > 0 {
		cycle := c.elapsed % c.duration
		if cycle < 0 {
			cycle += c.duration
		}
		ratio := float64(cycle) / float64(c.duration)
		index = int(ratio * float64(c.paletteLen))
		if index >= c.paletteLen {
			index = c.paletteLen - 1
		}
	} else {
		tick := tteScaleTargetTick(c.elapsed+time.Second/(2*tteTickRate), 0, 0)
		if tick < c.cycleTicks-1 {
			index = min(tick/csGradientFrames, c.paletteLen-1)
		} else {
			index = csBoundaryIndex((tick-(c.cycleTicks-1))%c.cycleTicks, c.paletteLen)
		}
	}
	c.renderIndex(dst, index, false)
	return true, false
}

// finished reports whether an explicitly timed animation has completed.
func (c *colorShift) finished() bool {
	return c.done && c.duration > 0
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (c *colorShift) targetTick() int {
	if c.duration > 0 {
		return tteScaleTargetTick(c.elapsed, c.duration, c.totalTick) + 1
	}
	return tteScaleTargetTick(c.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

func (c *colorShift) advanceTick() {
	c.tick++
	if c.tick >= c.totalTick {
		c.done = true
	}
}

func (c *colorShift) render(dst *tarang.Frame) {
	if c.tick > c.totalTick {
		c.tick = c.totalTick
	}
	local := max(c.tick-1, 0)
	index, final := c.frameAt(local)
	c.renderIndex(dst, index, final)
}

// frameAt maps a 0-based display frame to its palette index. A completed
// gradient scene re-activates on the boundary tick without consuming it, which
// repeats the first color across three frames; terminaltexteffects shows the
// same quirk.
func (c *colorShift) frameAt(t int) (int, bool) {
	firstEnd := c.cycleTicks - 1
	if t < firstEnd {
		return min(t/csGradientFrames, c.paletteLen-1), false
	}
	t -= firstEnd
	if t < c.cycleTicks {
		return csBoundaryIndex(t, c.paletteLen), false
	}
	t -= c.cycleTicks
	if t < c.cycleTicks {
		return csBoundaryIndex(t, c.paletteLen), false
	}
	t -= c.cycleTicks
	return csBoundaryIndex(t, c.finalLen), true
}

// csBoundaryIndex returns the palette index for a cycle or final scene that
// started on the frame at offset 0.
func csBoundaryIndex(offset, length int) int {
	if length <= 0 {
		return 0
	}
	if offset <= 0 {
		return 0
	}
	return min((offset-1)/csGradientFrames, length-1)
}

func (c *colorShift) renderIndex(dst *tarang.Frame, index int, final bool) {
	dst.Clear(tarang.Style{})
	for i, g := range c.target.Glyphs {
		var st tarang.Style
		if !c.unstyled {
			if final {
				st.FG = c.finals[i*c.finalLen+min(index, c.finalLen-1)]
			} else {
				st.FG = c.palettes[i*c.paletteLen+min(index, c.paletteLen-1)]
			}
		}
		dst.SetGlyph(g.X, g.Y, g, st)
	}
}
