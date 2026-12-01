package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
)

// OverflowOption configures an [Overflow] effect.
type OverflowOption func(*overflowConfig)

type overflowConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	cycles   int
	custom   bool
}

// WithOverflowDuration scales the overflow animation to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithOverflowDuration(d time.Duration) OverflowOption {
	return func(c *overflowConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithOverflowGradient sets the color ramp applied to settled glyphs.
//
// An empty gradient renders the text unstyled.
func WithOverflowGradient(g tarang.Gradient) OverflowOption {
	return func(c *overflowConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithOverflowCycles sets how many shuffled overflow passes run.
//
// Values below 1 are clamped to 1. When unset, Overflow draws terminaltexteffects'
// default count of two to four passes from the seed.
func WithOverflowCycles(n int) OverflowOption {
	return func(c *overflowConfig) {
		c.cycles = max(1, n)
	}
}

// TTE OverflowConfig defaults.
const (
	overflowGradientSteps = 12
	overflowSpeedMax      = 3
	overflowDelayMax      = 3
	overflowCyclesMin     = 2
	overflowCyclesMax     = 4

	// overflowMinTicks keeps very small canvases animating for at least a
	// default 24-row terminal's span. At real terminal sizes the seeded dry run
	// is already longer, so this floor never changes the timeline.
	overflowMinTicks = 24
)

var overflowDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

var overflowTintStops = [3]tarang.Color{
	tarang.MustHex("#f2ebc0"),
	tarang.MustHex("#8dbfb3"),
	tarang.MustHex("#f2ebc0"),
}

// Overflow scrolls shuffled rows upward before settling the real rows home.
//
// Row copies, shuffle order, scroll cadence, and gradient tints replay
// terminaltexteffects' seeded Mersenne Twister stream, so a seeded Tarang run
// matches TTE tick for tick.
func Overflow(opts ...OverflowOption) tarang.Effect {
	cfg := overflowConfig{
		gradient: tarang.NewGradient(overflowDefaultStops[0], overflowDefaultStops[1], overflowDefaultStops[2]),
		cycles:   0,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &overflow{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
		cycles:         cfg.cycles,
	}
}

// overflowRow is one scrolling row of either copied glyphs or the final rows.
type overflowRow struct {
	final bool
	chars []int // indices into the target glyphs
	origY int   // original target row for final rows
	row   int   // current TTE row; 0 until the row is popped
	live  bool
	color tarang.Color // row tint for non-final rows
}

type overflow struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool
	cycles         int

	target        tarang.Target
	width, height int
	spectrum      []tarang.Color
	tintSpectrum  []tarang.Color
	finalColor    []tarang.Color
	rowTint       []tarang.Color
	rowCells      [][]int
	textMinX      int
	textMaxX      int
	textMinY      int
	textMaxY      int

	rows       []overflowRow
	pending    []int // row ids in pop order
	active     []int // row ids currently scrolling
	activeNext int   // insertion cursor into active
	pendingAt  int
	delay      int

	rng      ttePythonRand
	rngStart ttePythonRand

	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

// Init builds the copied and final rows with terminaltexteffects' seeded
// shuffle, then dry-runs the timeline so an explicit duration maps its last
// frame.
func (o *overflow) Init(target tarang.Target, seed uint64) {
	o.target = target
	o.width, o.height = target.Width, target.Height
	o.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || o.width <= 0 || o.height <= 0 {
		o.Reset()
		return
	}

	var stops []tarang.Color
	if o.customGradient {
		stops = o.gradient.Stops
	} else {
		stops = overflowDefaultStops[:]
	}
	o.spectrum = tteBuildSpectrum(o.spectrum[:0], stops, []int{overflowGradientSteps})

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)
	for _, g := range target.Glyphs[1:] {
		minY = min(minY, g.Y)
		maxY = max(maxY, g.Y)
		minX = min(minX, g.X)
		maxX = max(maxX, g.X+int(g.Width))
	}
	o.textMinX, o.textMaxX = minX, maxX
	o.textMinY, o.textMaxY = minY, maxY
	o.finalColor = resizeColors(o.finalColor, n)
	for i, g := range target.Glyphs {
		if o.unstyled {
			o.finalColor[i] = tarang.Color{}
		} else {
			o.finalColor[i] = tteVerticalColor(o.spectrum, g.Y, minY, maxY)
		}
	}
	o.buildRows()

	// TTE derives the overflow tint step count from the full canvas height.
	tintSteps := max(o.height/max(1, len(overflowTintStops)-1), 1)
	o.tintSpectrum = tteBuildSpectrum(o.tintSpectrum[:0], overflowTintStops[:], []int{tintSteps})

	// Group the input glyphs into top-to-bottom rows for the copied passes.
	rowGroups := o.inputRowGroups()
	cycles := o.cycles
	if cycles <= 0 {
		cycles = overflowCyclesMin
	}

	o.rows = o.rows[:0]
	o.pending = o.pending[:0]

	rng := newTTEPythonRand(seed)
	if o.cycles <= 0 {
		cycles = overflowCyclesMin + rng.below(overflowCyclesMax-overflowCyclesMin+1)
	}
	order := make([]int, len(rowGroups))
	for i := range order {
		order[i] = i
	}
	for range cycles {
		rng.shuffle(order)
		for _, gi := range order {
			group := rowGroups[gi]
			o.rows = append(o.rows, overflowRow{
				final: false,
				chars: group,
				color: o.tintSpectrum[0],
			})
		}
	}

	// Final rows cover every canvas row, top to bottom, like TTE's filled
	// row grouping. Empty rows still consume a pop slot.
	for y := range o.height {
		o.rows = append(o.rows, overflowRow{
			final: true,
			origY: y,
			chars: o.finalRowChars(y),
		})
	}
	for i := range o.rows {
		o.pending = append(o.pending, i)
	}
	if cap(o.active) < len(o.rows) {
		o.active = make([]int, 0, len(o.rows))
	}

	o.rngStart = rng
	o.Reset()

	for o.pendingAt < len(o.pending) {
		o.advanceTick()
	}
	o.totalTick = max(o.tick, overflowMinTicks)
	o.Reset()
}

// buildRows precomputes the per-row canvas cells and the fill tint of every
// final row. Fills inside the text rectangle take the row gradient color;
// fills outside it are black, matching TTE's fallback map entry.
func (o *overflow) buildRows() {
	if cap(o.rowCells) < o.height {
		o.rowCells = make([][]int, o.height)
	} else {
		o.rowCells = o.rowCells[:o.height]
	}
	for y := range o.height {
		row := o.rowCells[y]
		if cap(row) < o.width {
			row = make([]int, o.width)
		} else {
			row = row[:o.width]
		}
		for x := range row {
			row[x] = -1
		}
		o.rowCells[y] = row
	}
	for i, g := range o.target.Glyphs {
		row := o.rowCells[g.Y]
		row[g.X] = i
		for k := 1; k < int(g.Width); k++ {
			row[g.X+k] = -2
		}
	}

	black := tarang.RGB(0, 0, 0)
	o.rowTint = resizeColors(o.rowTint, o.height)
	for y := range o.height {
		switch {
		case o.unstyled:
			o.rowTint[y] = tarang.Color{}
		case y < o.textMinY || y > o.textMaxY:
			o.rowTint[y] = black
		default:
			o.rowTint[y] = tteVerticalColor(o.spectrum, y, o.textMinY, o.textMaxY)
		}
	}
}

// inputRowGroups returns glyph indices grouped by row, top row first, with
// each group ordered left to right.
func (o *overflow) inputRowGroups() [][]int {
	groups := make([][]int, 0, o.height)
	for y := range o.height {
		var group []int
		for i, g := range o.target.Glyphs {
			if g.Y == y {
				group = append(group, i)
			}
		}
		if len(group) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

// finalRowChars returns the glyph indices belonging to final row y.
func (o *overflow) finalRowChars(y int) []int {
	group := make([]int, 0, o.width)
	for i, g := range o.target.Glyphs {
		if g.Y == y {
			group = append(group, i)
		}
	}
	return group
}

// Reset rewinds the scroll, keeping the rows and options.
func (o *overflow) Reset() {
	o.rng = o.rngStart
	o.pendingAt = 0
	o.active = o.active[:0]
	o.activeNext = 0
	o.delay = 0
	o.tick = 0
	o.elapsed = 0
	o.drawnInitial = false
	o.done = len(o.target.Glyphs) == 0
	for i := range o.rows {
		o.rows[i].row = 0
		o.rows[i].live = false
		if !o.rows[i].final {
			o.rows[i].color = o.tintSpectrum[0]
		}
	}
}

// Step advances the overflow by dt and draws the current frame.
func (o *overflow) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(o.target.Glyphs) == 0 {
		if o.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		o.drawnInitial = true
		o.done = true
		return true, true
	}

	if o.done && o.drawnInitial {
		return false, true
	}
	if dt > 0 {
		o.elapsed += dt
	}

	if o.duration > 0 && o.totalTick <= 1 {
		changed := false
		if !o.drawnInitial {
			o.drawnInitial = true
			if o.totalTick == 1 {
				o.advanceTick()
			}
			changed = true
		}
		if o.elapsed >= o.duration {
			o.done = true
			o.render(dst)
			return changed, true
		}
		if changed {
			o.render(dst)
		}
		return changed, false
	}

	targetTick := o.targetTick()
	if targetTick <= o.tick && o.drawnInitial {
		return false, false
	}
	if !o.drawnInitial {
		o.drawnInitial = true
	}
	for o.tick < targetTick && o.tick < o.totalTick {
		o.advanceTick()
	}
	if o.tick >= o.totalTick {
		o.done = true
	}
	o.render(dst)
	return true, o.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (o *overflow) targetTick() int {
	if o.duration > 0 {
		return tteScaleTargetTick(o.elapsed, o.duration, o.totalTick) + 1
	}
	return tteScaleTargetTick(o.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick produces one terminaltexteffects frame.
func (o *overflow) advanceTick() {
	o.tick++
	if o.pendingAt >= len(o.pending) {
		return
	}
	if o.delay == 0 {
		steps := 1 + o.rng.below(overflowSpeedMax)
		for range steps {
			if o.pendingAt >= len(o.pending) {
				break
			}
			o.moveActive()
			id := o.pending[o.pendingAt]
			o.pendingAt++
			row := &o.rows[id]
			row.row = 1
			row.live = true
			if !row.final {
				row.color = o.tintSpectrum[0]
			}
			o.active = append(o.active, id)
		}
		o.delay = o.rng.below(overflowDelayMax + 1)
	} else {
		o.delay--
	}
	o.pruneActive()
}

// moveActive scrolls every live row up one row and retints non-final rows.
func (o *overflow) moveActive() {
	for _, id := range o.active {
		row := &o.rows[id]
		row.row++
		if !row.final && !o.unstyled {
			idx := min(row.row, len(o.tintSpectrum)-1)
			row.color = o.tintSpectrum[idx]
		}
	}
}

// pruneActive drops rows that have scrolled past the top of the canvas.
func (o *overflow) pruneActive() {
	live := o.active[:0]
	for _, id := range o.active {
		if o.rows[id].row <= o.height {
			live = append(live, id)
		}
	}
	o.active = live
}

// render paints final rows first, then the copied rows above them.
func (o *overflow) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	unstyled := o.unstyled
	black := tarang.RGB(0, 0, 0)
	for _, id := range o.active {
		row := &o.rows[id]
		if !row.final {
			continue
		}
		y := o.height - row.row
		if y < 0 || y >= o.height {
			continue
		}
		cells := o.rowCells[row.origY]
		tint := o.rowTint[row.origY]
		for x := range cells {
			gi := cells[x]
			switch {
			case gi == -2:
				continue
			case gi >= 0:
				g := o.target.Glyphs[gi]
				style := tarang.Style{}
				if !unstyled {
					style.FG = o.finalColor[gi]
				}
				dst.SetGlyph(g.X, y, g, style)
			default:
				if unstyled {
					continue
				}
				fg := tint
				if x < o.textMinX || x >= o.textMaxX {
					fg = black
				}
				dst.SetRune(x, y, ' ', tarang.Style{FG: fg})
			}
		}
	}
	for _, id := range o.active {
		row := &o.rows[id]
		if row.final {
			continue
		}
		y := o.height - row.row
		if y < 0 || y >= o.height {
			continue
		}
		style := tarang.Style{}
		if !unstyled {
			style.FG = row.color
		}
		for _, gi := range row.chars {
			g := o.target.Glyphs[gi]
			dst.SetGlyph(g.X, y, g, style)
		}
	}
}
