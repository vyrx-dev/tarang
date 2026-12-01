package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SliceOption configures a [Slice] effect.
type SliceOption func(*sliceConfig)

type sliceConfig struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool
}

// WithSliceDuration scales the two halves' travel to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithSliceDuration(d time.Duration) SliceOption {
	return func(c *sliceConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSliceDirection sets the axis the text is split along and the edges the
// halves slide in from.
//
// The default is [TopToBottom], matching terminaltexteffects' vertical slice.
func WithSliceDirection(dir Direction) SliceOption {
	return func(c *sliceConfig) {
		c.dir = dir
	}
}

// WithSliceEase sets the easing curve applied to each half's travel.
//
// A nil function is ignored, keeping the terminaltexteffects in-out-expo
// default.
func WithSliceEase(fn ease.Func) SliceOption {
	return func(c *sliceConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithSliceGradient sets the color ramp applied across the settled glyphs.
//
// An empty gradient renders glyphs unstyled.
func WithSliceGradient(g tarang.Gradient) SliceOption {
	return func(c *sliceConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE SliceConfig defaults.
const (
	sliceSpeed      = 0.25
	sliceHorizSpeed = 0.5
	sliceGradSteps  = 12
)

var sliceDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

// sliceInOutExpo mirrors terminaltexteffects' in_out_expo easing.
func sliceInOutExpo(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	if t < 0.5 {
		return math.Pow(2, 20*t-10) / 2
	}
	return (2 - math.Pow(2, -20*t+10)) / 2
}

type sliceGlyph struct {
	homeX, homeY   int
	startX, startY int
	color          tarang.Color
	maxSteps       int

	// Mutable simulation state (rewound in Reset).
	pathActive bool
	pathStep   int
	cellX      int
	cellY      int
}

// Slice splits the text into two halves and slides them together from opposite
// off-frame edges.
//
// Horizontal directions split rows into top and bottom halves, vertical
// directions split columns into left and right halves, and [Diagonal] splits
// along x-y.
func Slice(opts ...SliceOption) tarang.Effect {
	cfg := sliceConfig{
		dir:    TopToBottom,
		easeFn: sliceInOutExpo,
		gradient: tarang.NewGradient(
			sliceDefaultStops[0],
			sliceDefaultStops[1],
			sliceDefaultStops[2],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &slice{
		duration:       cfg.duration,
		dir:            cfg.dir,
		easeFn:         cfg.easeFn,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type slice struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gradient       tarang.Gradient
	customGradient bool

	target    tarang.Target
	unstyled  bool
	speed     float64
	totalTick int

	glyphs     []sliceGlyph
	fills      []sliceGlyph
	occupied   []bool
	order      []int
	groupStart []int
	spectrum   []tarang.Color

	// Simulation state (rewound in Reset).
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes the diagonal final gradient and the split, start cells, and
// path lengths of both halves.
func (s *slice) Init(target tarang.Target, _ uint64) {
	s.target = target
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		s.glyphs = s.glyphs[:0]
		s.fills = s.fills[:0]
		s.order = s.order[:0]
		s.groupStart = s.groupStart[:0]
		s.totalTick = 0
		s.Reset()
		return
	}

	s.unstyled = s.customGradient && len(s.gradient.Stops) == 0
	s.speed = sliceSpeed
	if s.dir == LeftToRight || s.dir == RightToLeft {
		s.speed = sliceHorizSpeed
	}

	var stops []tarang.Color
	if s.customGradient {
		stops = s.gradient.Stops
	} else {
		stops = sliceDefaultStops[:]
	}
	steps := [1]int{sliceGradSteps}
	s.spectrum = tteBuildSpectrum(s.spectrum, stops, steps[:])

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if ex := g.X + int(g.Width) - 1; ex > maxX {
			maxX = ex
		}
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	diagSpan := (maxY-minY)*2 + (maxX - minX)
	s.glyphs = resizeSliceGlyphs(s.glyphs, n)
	for i, g := range target.Glyphs {
		sg := &s.glyphs[i]
		*sg = sliceGlyph{homeX: g.X, homeY: g.Y}
		if !s.unstyled && len(s.spectrum) > 0 {
			frac := 0.0
			if diagSpan > 0 {
				// TTE DIAGONAL: bottom-left (maxY, minX) = 0.0 -> top-right.
				frac = float64((maxY-g.Y)*2+(g.X-minX)) / float64(diagSpan)
			}
			sg.color = tteSpectrumAt(s.spectrum, frac)
		}
	}

	s.buildSplit(minX, maxX, minY, maxY)
	s.buildFills(minX, maxX, minY, maxY)

	for i := range s.glyphs {
		s.setMaxSteps(&s.glyphs[i])
	}
	for i := range s.fills {
		s.setMaxSteps(&s.fills[i])
	}

	s.totalTick = 0
	if s.duration > 0 {
		s.Reset()
		const maxDryTicks = 20000
		for !s.done && s.tick < maxDryTicks {
			s.advanceTick()
		}
		s.totalTick = s.tick
	}
	s.Reset()
}

// buildSplit assigns each glyph the off-frame start cell TTE gives its half.
func (s *slice) buildSplit(minX, maxX, minY, maxY int) {
	n := len(s.target.Glyphs)
	w, h := s.target.Width, s.target.Height
	s.order = resizeInts(s.order, n)
	for i := range n {
		s.order[i] = i
	}

	switch s.dir {
	case LeftToRight, RightToLeft:
		// COLUMN_RIGHT_TO_LEFT groups, bottom rows from one side and top rows
		// from the other.
		dir := s.dir
		slices.SortStableFunc(s.order, func(a, b int) int {
			ga, gb := s.target.Glyphs[a], s.target.Glyphs[b]
			if ga.X != gb.X {
				return gb.X - ga.X
			}
			return gb.Y - ga.Y
		})
		s.buildGroupStarts(func(pos int) int { return s.target.Glyphs[s.order[pos]].X })
		midRow := maxY - (maxY-minY)/2
		for ci := range len(s.groupStart) - 1 {
			leftX, rightX := -1, w
			if dir == RightToLeft {
				leftX, rightX = w, -1
			}
			s.assignColumn(ci, func(g tarang.Glyph) bool { return g.Y >= midRow }, leftX)
			s.assignColumn(len(s.groupStart)-2-ci, func(g tarang.Glyph) bool { return g.Y < midRow }, rightX)
		}
	case Diagonal:
		// DIAGONAL_BOTTOM_LEFT_TO_TOP_RIGHT groups, interleaved from the
		// bottom-left and top-right corners.
		slices.SortStableFunc(s.order, func(a, b int) int {
			ga, gb := s.target.Glyphs[a], s.target.Glyphs[b]
			ka, kb := ga.X-ga.Y, gb.X-gb.Y
			if ka != kb {
				return ka - kb
			}
			return gb.Y - ga.Y
		})
		s.buildGroupStarts(func(pos int) int { return s.target.Glyphs[s.order[pos]].X - s.target.Glyphs[s.order[pos]].Y })
		nGroups := len(s.groupStart) - 1
		left := nGroups / 2
		li, rj := 0, left
		for li < left || rj < nGroups {
			if li < left {
				first := s.target.Glyphs[s.order[s.groupStart[li]]]
				s.assignGroup(li, first.X, h)
				li++
			}
			if rj < nGroups {
				last := s.target.Glyphs[s.order[s.groupStart[rj+1]-1]]
				s.assignGroup(rj, last.X, -1)
				rj++
			}
		}
	default:
		// ROW_BOTTOM_TO_TOP groups, pair each row with its opposite.
		dir := s.dir
		slices.SortStableFunc(s.order, func(a, b int) int {
			ga, gb := s.target.Glyphs[a], s.target.Glyphs[b]
			if ga.Y != gb.Y {
				return gb.Y - ga.Y
			}
			return ga.X - gb.X
		})
		s.buildGroupStarts(func(pos int) int { return s.target.Glyphs[s.order[pos]].Y })
		centerX := (minX + maxX) / 2
		rows := len(s.groupStart) - 1
		for ri := range rows {
			topY, bottomY := -1, h
			if dir == BottomToTop {
				topY, bottomY = h, -1
			}
			s.assignRow(ri, func(g tarang.Glyph) bool { return g.X <= centerX }, topY)
			s.assignRow(rows-1-ri, func(g tarang.Glyph) bool { return g.X > centerX }, bottomY)
		}
	}
}

func (s *slice) buildGroupStarts(key func(pos int) int) {
	n := len(s.order)
	s.groupStart = s.groupStart[:0]
	s.groupStart = append(s.groupStart, 0)
	for i := 1; i < n; i++ {
		if key(i-1) != key(i) {
			s.groupStart = append(s.groupStart, i)
		}
	}
	s.groupStart = append(s.groupStart, n)
}

// assignGroup gives every member of one group the same origin cell.
func (s *slice) assignGroup(group, x, y int) {
	for pos := s.groupStart[group]; pos < s.groupStart[group+1]; pos++ {
		sg := &s.glyphs[s.order[pos]]
		sg.startX, sg.startY = x, y
	}
}

// assignColumn gives matching members of one group the shared start column.
func (s *slice) assignColumn(group int, match func(tarang.Glyph) bool, x int) {
	for pos := s.groupStart[group]; pos < s.groupStart[group+1]; pos++ {
		idx := s.order[pos]
		g := s.target.Glyphs[idx]
		if !match(g) {
			continue
		}
		sg := &s.glyphs[idx]
		sg.startX, sg.startY = x, g.Y
	}
}

// assignRow gives matching members of one group the shared start row.
func (s *slice) assignRow(group int, match func(tarang.Glyph) bool, y int) {
	for pos := s.groupStart[group]; pos < s.groupStart[group+1]; pos++ {
		idx := s.order[pos]
		g := s.target.Glyphs[idx]
		if !match(g) {
			continue
		}
		sg := &s.glyphs[idx]
		sg.startX, sg.startY = g.X, y
	}
}

func (s *slice) setMaxSteps(sg *sliceGlyph) {
	dx := float64(sg.homeX - sg.startX)
	dy := float64(sg.homeY - sg.startY)
	sg.maxSteps = int(math.RoundToEven(math.Hypot(dx, dy*2.0) / s.speed))
}

// buildFills materializes the space characters TTE includes for horizontal
// slices, which travel with the halves and blank any glyph they pass over.
func (s *slice) buildFills(minX, maxX, minY, maxY int) {
	s.fills = s.fills[:0]
	if s.dir != LeftToRight && s.dir != RightToLeft {
		return
	}
	w := s.target.Width
	if cap(s.occupied) < w*s.target.Height {
		s.occupied = make([]bool, w*s.target.Height)
	} else {
		s.occupied = s.occupied[:w*s.target.Height]
		clear(s.occupied)
	}
	for _, g := range s.target.Glyphs {
		if g.X < 0 || g.X >= w || g.Y < 0 || g.Y >= s.target.Height {
			continue
		}
		s.occupied[g.Y*w+g.X] = true
		if g.Width == 2 && g.X+1 < w {
			s.occupied[g.Y*w+g.X+1] = true
		}
	}

	midRow := maxY - (maxY-minY)/2
	leftX, rightX := -1, w
	if s.dir == RightToLeft {
		leftX, rightX = w, -1
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if s.occupied[y*w+x] {
				continue
			}
			fill := sliceGlyph{homeX: x, homeY: y, startX: leftX, startY: y}
			if y < midRow {
				fill.startX = rightX
			}
			s.fills = append(s.fills, fill)
		}
	}
}

// Reset rewinds both halves without reallocating.
func (s *slice) Reset() {
	s.tick = 0
	s.elapsed = 0
	s.drawnInitial = false
	s.done = len(s.glyphs) == 0

	for i := range s.glyphs {
		s.resetGlyph(&s.glyphs[i])
	}
	for i := range s.fills {
		s.resetGlyph(&s.fills[i])
	}
}

func (s *slice) resetGlyph(sg *sliceGlyph) {
	sg.pathActive = true
	sg.pathStep = 0
	sg.cellX = sg.startX
	sg.cellY = sg.startY
}

// Step advances the slide by dt and draws the current frame.
func (s *slice) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.glyphs) == 0 {
		if s.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		s.drawnInitial = true
		s.done = true
		return true, true
	}

	if s.done && s.drawnInitial {
		return false, true
	}

	if dt > 0 {
		s.elapsed += dt
	}

	targetTick := tteScaleTargetTick(s.elapsed, s.duration, s.totalTick)

	if !s.drawnInitial {
		s.advanceTick()
		s.drawnInitial = true
		for s.tick <= targetTick && !s.done {
			s.advanceTick()
		}
		s.render(dst)
		return true, s.done
	}

	if targetTick < s.tick {
		return false, false
	}

	for s.tick <= targetTick && !s.done {
		s.advanceTick()
	}
	s.render(dst)
	return true, s.done
}

func (s *slice) advanceTick() {
	s.tick++

	anyActive := false
	for i := range s.glyphs {
		if s.stepGlyph(&s.glyphs[i]) {
			anyActive = true
		}
	}
	for i := range s.fills {
		if s.stepGlyph(&s.fills[i]) {
			anyActive = true
		}
	}

	if !anyActive {
		s.done = true
	}
}

// stepGlyph advances one character's path and reports whether it is still
// travelling.
func (s *slice) stepGlyph(sg *sliceGlyph) bool {
	if !sg.pathActive {
		return false
	}
	if sg.maxSteps <= 0 || sg.pathStep >= sg.maxSteps {
		sg.cellX = sg.homeX
		sg.cellY = sg.homeY
		sg.pathActive = false
		return false
	}
	sg.pathStep++
	factor := s.easeFn(float64(sg.pathStep) / float64(sg.maxSteps))
	// Round in terminaltexteffects cell space (1-based columns, 1-based
	// bottom-up rows) so ties-to-even lands on the same cell.
	h := float64(s.target.Height)
	startCol := float64(sg.startX) + 1
	homeCol := float64(sg.homeX) + 1
	startRow := h - float64(sg.startY)
	homeRow := h - float64(sg.homeY)
	col := math.RoundToEven(startCol + (homeCol-startCol)*factor)
	row := math.RoundToEven(startRow + (homeRow-startRow)*factor)
	sg.cellX = int(col) - 1
	sg.cellY = s.target.Height - int(row)
	if sg.pathStep >= sg.maxSteps {
		sg.pathActive = false
	}
	return sg.pathActive
}

func (s *slice) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range s.glyphs {
		sg := &s.glyphs[i]
		var st tarang.Style
		if !s.unstyled {
			st.FG = sg.color
		}
		g := s.target.Glyphs[i]
		dst.SetGlyph(sg.cellX, sg.cellY, g, st)
	}
	// TTE includes text-bounds fill characters in horizontal slices; they have
	// higher IDs and paint spaces over glyphs that share their cell.
	for i := range s.fills {
		fill := &s.fills[i]
		dst.SetRune(fill.cellX, fill.cellY, ' ', tarang.Style{})
	}
}

func resizeSliceGlyphs(s []sliceGlyph, n int) []sliceGlyph {
	if cap(s) < n {
		return make([]sliceGlyph, n)
	}
	return s[:n]
}
