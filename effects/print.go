package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// PrintOption configures a [Print] effect.
type PrintOption func(*printConfig)

type printConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	head           rune
}

// WithPrintDuration scales the full line-by-line print to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithPrintDuration(d time.Duration) PrintOption {
	return func(c *printConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithPrintGradient sets the color ramp applied to printed glyphs.
//
// An empty gradient renders printed glyphs unstyled.
func WithPrintGradient(g tarang.Gradient) PrintOption {
	return func(c *printConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithPrintHead sets the rune drawn at the moving print head.
//
// A zero rune hides the print head.
func WithPrintHead(r rune) PrintOption {
	return func(c *printConfig) {
		c.head = r
	}
}

// TTE PrintConfig defaults.
const (
	printSpeed        = 2
	printHeadRate     = 1.5
	printGradientStep = 12
	printTypingSteps  = 5
	printTypingFrames = printTypingSteps + 1 // 6 gradient frames per typed cell
	printTypingTicks  = 3
	printSceneTicks   = printTypingFrames * printTypingTicks // 18 ticks per typed cell
)

var (
	printDefaultStops = [3]tarang.Color{
		tarang.MustHex("#02b8bd"),
		tarang.MustHex("#c1f0e3"),
		tarang.MustHex("#00ffa0"),
	}
	printHeadColor  = tarang.MustHex("#ffffff")
	printTypingRune = [printTypingFrames - 1]rune{'█', '█', '▓', '▒', '░'}
)

// printInOutQuad mirrors terminaltexteffects' in_out_quad easing.
func printInOutQuad(t float64) float64 {
	if t < 0.5 {
		return 2 * t * t
	}
	u := -2*t + 2
	return 1 - u*u/2
}

type printCell struct {
	x      int
	glyph  tarang.Glyph
	colors [printTypingFrames]tarang.Color
	begin  int // simulation tick the cell was typed, 0 until then
}

type printRow struct {
	first, count  int
	firstX, lastX int
}

// Print types text line by line like a dot-matrix printer.
//
// Rows scroll up one line at a time. Each cell is typed behind a bright print
// head that then performs a carriage return to the next line's first column.
func Print(opts ...PrintOption) tarang.Effect {
	cfg := printConfig{
		gradient: tarang.NewGradient(
			printDefaultStops[0],
			printDefaultStops[1],
			printDefaultStops[2],
		),
		head: '█',
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &printer{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		head:           cfg.head,
	}
}

type printer struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	head           rune

	target   tarang.Target
	unstyled bool
	minX     int
	maxX     int
	minY     int
	maxY     int
	spectrum []tarang.Color

	row       []printRow
	cells     []printCell
	typed     []int
	totalTick int

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	curRow       int
	typing       bool
	lastX        int
	headActive   bool
	headVisible  bool
	headX        int
	headStart    int
	headSteps    int
	headStartCol float64
	headEndCol   float64
	drawnInitial bool
	done         bool
}

// Init precomputes the per-row cells, the diagonal final gradient, and every
// cell's typed-symbol gradient.
func (p *printer) Init(target tarang.Target, _ uint64) {
	p.target = target
	p.spectrum = p.spectrum[:0]
	p.cells = p.cells[:0]
	p.row = p.row[:0]
	p.typed = p.typed[:0]
	p.totalTick = 0

	n := len(target.Glyphs)
	height := target.Height
	if n == 0 || target.Width <= 0 || height <= 0 {
		p.Reset()
		return
	}

	p.unstyled = p.customGradient && len(p.gradient.Stops) == 0

	var stops []tarang.Color
	if p.customGradient {
		stops = p.gradient.Stops
	} else {
		stops = printDefaultStops[:]
	}
	steps := [1]int{printGradientStep}
	p.spectrum = tteBuildSpectrum(p.spectrum, stops, steps[:])

	p.minX, p.maxX = target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	p.minY, p.maxY = target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < p.minX {
			p.minX = g.X
		}
		// TTE's text bounds include every display column a wide cell occupies.
		if right := g.X + int(g.Width) - 1; right > p.maxX {
			p.maxX = right
		}
		if g.Y < p.minY {
			p.minY = g.Y
		}
		if g.Y > p.maxY {
			p.maxY = g.Y
		}
	}

	// Group glyphs by row (target glyphs are already in reading order).
	rowGlyphs := make([][]int, height)
	for i, g := range target.Glyphs {
		if g.Y < 0 || g.Y >= height {
			continue
		}
		rowGlyphs[g.Y] = append(rowGlyphs[g.Y], i)
	}

	p.row = make([]printRow, height)
	p.typed = make([]int, height)

	prevReal := false
	for y := range height {
		indices := rowGlyphs[y]
		hasReal := len(indices) > 0
		firstX, endX := 0, 0
		if hasReal {
			maxRX := target.Glyphs[indices[len(indices)-1]].X
			firstX, endX = 0, maxRX
			if y > 0 && prevReal {
				// TTE drops the leading fill cells once both the previous and
				// current rows contain real input characters.
				firstX = target.Glyphs[indices[0]].X
			}
		}

		start := len(p.cells)
		next := 0
		skipX := -1
		for x := firstX; x <= endX; x++ {
			if x == skipX {
				continue
			}
			if next < len(indices) && target.Glyphs[indices[next]].X == x {
				g := target.Glyphs[indices[next]]
				c := printCell{x: x, glyph: g}
				p.buildTypingRamp(&c, x, y)
				p.cells = append(p.cells, c)
				if g.Width == 2 {
					skipX = x + 1
				}
				next++
				continue
			}
			var c printCell
			c.x = x
			c.glyph = tarang.Glyph{X: x, Y: y, Rune: ' ', Width: 1}
			p.buildTypingRamp(&c, x, y)
			p.cells = append(p.cells, c)
		}

		row := printRow{first: start, count: len(p.cells) - start}
		if row.count > 0 {
			row.firstX = p.cells[start].x
			row.lastX = p.cells[len(p.cells)-1].x
		}
		p.row[y] = row
		prevReal = hasReal
	}

	p.totalTick = 0
	if p.duration > 0 {
		p.Reset()
		const maxDryTicks = 20000
		for !p.done && p.tick < maxDryTicks {
			p.advanceTick()
		}
		p.totalTick = p.tick
	}
	p.Reset()
}

// buildTypingRamp fills a cell's typed-symbol gradient: white typing head to the
// cell's final diagonal color over five transitions.
func (p *printer) buildTypingRamp(c *printCell, x, y int) {
	if p.unstyled {
		c.colors = [printTypingFrames]tarang.Color{}
		return
	}
	var pair [2]tarang.Color
	pair[0] = printHeadColor
	pair[1] = p.finalColorAt(x, y)
	var ramp [printTypingFrames]tarang.Color
	steps := [1]int{printTypingSteps}
	copy(c.colors[:], tteBuildSpectrum(ramp[:0], pair[:], steps[:]))
}

// finalColorAt returns the diagonal final gradient color for a canvas cell.
//
// Cells outside the text bounding box, such as outer fill characters, fall back
// to white exactly as terminaltexteffects' color map lookup does.
func (p *printer) finalColorAt(x, y int) tarang.Color {
	if x < p.minX || x > p.maxX || y < p.minY || y > p.maxY {
		return printHeadColor
	}
	span := (p.maxY-p.minY)*2 + (p.maxX - p.minX)
	if span <= 0 {
		return tteSpectrumAt(p.spectrum, 0)
	}
	// TTE DIAGONAL: bottom-left (minX, maxY) is 0 and top-right is 1.
	frac := float64((p.maxY-y)*2+(x-p.minX)) / float64(span)
	return tteSpectrumAt(p.spectrum, frac)
}

// Reset rewinds the print, keeping the target and options.
func (p *printer) Reset() {
	p.tick = 0
	p.elapsed = 0
	p.curRow = 0
	p.typing = len(p.cells) > 0
	p.lastX = 0
	p.headActive = false
	p.headVisible = false
	p.headX = 0
	p.headStart = 0
	p.headSteps = 0
	p.headStartCol = 0
	p.headEndCol = 0
	p.drawnInitial = false
	p.done = len(p.cells) == 0

	clear(p.typed)
	for i := range p.cells {
		p.cells[i].begin = 0
	}
}

// Step advances the print by dt and draws the current frame.
func (p *printer) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(p.cells) == 0 {
		if p.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		p.drawnInitial = true
		p.done = true
		return true, true
	}

	if p.done && p.drawnInitial {
		return false, true
	}

	if dt > 0 {
		p.elapsed += dt
	}

	targetTick := p.targetTick()

	if !p.drawnInitial {
		if p.duration > 0 && p.totalTick <= 1 && p.elapsed < p.duration {
			p.drawnInitial = true
			p.render(dst)
			return true, false
		}
		p.advanceTick()
		p.drawnInitial = true
		for p.tick < targetTick && !p.done {
			p.advanceTick()
		}
		p.render(dst)
		return true, p.finished()
	}

	if p.duration > 0 && p.totalTick <= 1 && p.elapsed < p.duration {
		return false, false
	}

	if targetTick <= p.tick {
		return false, false
	}

	for p.tick < targetTick && !p.done {
		p.advanceTick()
	}
	p.render(dst)
	return true, p.finished()
}

// finished reports whether the effect is complete. At native speed the host
// presents the finished frame for one more step, matching the interval a 60 FPS
// host shows terminaltexteffects' final frame before iteration stops. An
// explicit duration reports completion on the tick that reaches it.
func (p *printer) finished() bool {
	return p.done && p.duration > 0
}

// targetTick returns the 1-based simulation tick the current elapsed time maps
// to. Native playback rounds to the nearest 60 FPS tick and counts the frame at
// t=0; an explicit duration maps elapsed time across the measured final tick.
func (p *printer) targetTick() int {
	if p.duration > 0 {
		return tteScaleTargetTick(p.elapsed, p.duration, p.totalTick) + 1
	}
	return tteScaleTargetTick(p.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// advanceTick performs one terminaltexteffects tick: type the next cells, start
// a carriage return when a row is exhausted, move the print head, and report
// completion once every typed scene has played out.
func (p *printer) advanceTick() {
	p.tick++

	if p.headActive {
		// The head owns the tick while its carriage return is in flight.
	} else if p.typing {
		row := &p.row[p.curRow]
		done := p.typed[p.curRow]
		switch {
		case done < row.count:
			add := min(printSpeed, row.count-done)
			for k := range add {
				p.cells[row.first+done+k].begin = p.tick
			}
			p.typed[p.curRow] = done + add
			p.lastX = p.cells[row.first+row.count-1].x
		case p.curRow+1 < len(p.row):
			p.curRow++
			startX := p.cells[p.row[p.curRow].first].x
			distance := absInt(p.lastX - startX)
			p.headActive = true
			p.headStart = p.tick
			p.headSteps = int(math.RoundToEven(float64(distance) / printHeadRate))
			p.headStartCol = float64(p.lastX + 1)
			p.headEndCol = float64(startX + 1)
			p.headX = p.lastX
			p.headVisible = true
		default:
			p.typing = false
		}
	}

	if p.headActive {
		k := p.tick - p.headStart + 1
		if k >= p.headSteps {
			// A zero-length carriage return completes on its activation tick.
			p.headActive = false
			p.headVisible = false
		} else {
			progress := float64(k) / float64(p.headSteps)
			t := printInOutQuad(progress)
			u := 1 - t
			col := math.RoundToEven(float64(u*p.headStartCol) + float64(t*p.headEndCol))
			p.headX = int(col) - 1
			p.headVisible = true
		}
	}

	p.done = p.finishedTick()
}

// finishedTick reports whether the print has typed every cell and every typed
// scene has completed its 18-tick playback.
func (p *printer) finishedTick() bool {
	if p.typing || p.headActive {
		return false
	}
	for r := range p.row {
		row := &p.row[r]
		typed := p.typed[r]
		for k := range typed {
			if p.tick <= p.cells[row.first+k].begin+printSceneTicks-2 {
				return false
			}
		}
	}
	return true
}

func (p *printer) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	height := p.target.Height
	for r := range p.curRow + 1 {
		y := height - 1 - (p.curRow - r)
		if y < 0 || y >= height {
			continue
		}
		row := &p.row[r]
		typed := p.typed[r]
		for k := range typed {
			c := &p.cells[row.first+k]
			frame := (p.tick - c.begin) / printTypingTicks
			if frame >= printTypingFrames {
				frame = printTypingFrames - 1
			}
			var st tarang.Style
			if !p.unstyled {
				st.FG = c.colors[frame]
			}
			if frame == printTypingFrames-1 {
				dst.SetGlyph(c.x, y, c.glyph, st)
			} else {
				dst.SetRune(c.x, y, printTypingRune[frame], st)
			}
		}
	}
	if p.headVisible && p.head != 0 {
		dst.SetRune(p.headX, height-1, p.head, tarang.Style{})
	}
}
