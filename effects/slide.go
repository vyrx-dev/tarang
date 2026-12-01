package effects

import (
	"math"
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// SlideOption configures a [Slide] effect.
type SlideOption func(*slideConfig)

type slideConfig struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gapFrames      int
	gradient       tarang.Gradient
	customGradient bool
}

// WithSlideDuration scales the full staggered slide to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithSlideDuration(d time.Duration) SlideOption {
	return func(c *slideConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSlideDirection sets the edge the glyphs enter from.
//
// The default is [LeftToRight], matching terminaltexteffects' row grouping.
func WithSlideDirection(dir Direction) SlideOption {
	return func(c *slideConfig) {
		c.dir = dir
	}
}

// WithSlideEase sets the easing curve applied to each glyph's travel.
//
// A nil function is ignored, keeping the terminaltexteffects in-out-quad
// default.
func WithSlideEase(fn ease.Func) SlideOption {
	return func(c *slideConfig) {
		if fn != nil {
			c.easeFn = fn
		}
	}
}

// WithSlideStagger sets the delay between successive groups.
//
// The delay is converted to whole terminaltexteffects frames at 60 FPS.
// Negative durations are ignored, keeping the 2-frame default. Zero starts
// every group as soon as possible.
func WithSlideStagger(d time.Duration) SlideOption {
	return func(c *slideConfig) {
		if d >= 0 {
			c.gapFrames = int(math.Round(d.Seconds() * float64(tteTickRate)))
		}
	}
}

// WithSlideGradient sets the color ramp applied across the settled glyphs.
//
// An empty gradient renders glyphs unstyled.
func WithSlideGradient(g tarang.Gradient) SlideOption {
	return func(c *slideConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// TTE SlideConfig defaults.
const (
	slideSpeed      = 0.8
	slideGapFrames  = 2
	slideGradSteps  = 12
	slideTransSteps = 10
	slideFrames     = 6
	slideSceneLen   = slideTransSteps + 1 // 11 frames per glyph
)

var slideDefaultStops = [3]tarang.Color{
	tarang.MustHex("#833ab4"),
	tarang.MustHex("#fd1d1d"),
	tarang.MustHex("#fcb045"),
}

type slideGlyph struct {
	homeX, homeY   int
	startX, startY float64
	maxSteps       int
	colors         [slideSceneLen]tarang.Color

	// Mutable simulation state (rewound in Reset).
	visible    bool
	active     bool
	pathActive bool
	pathStep   int
	cellX      int
	cellY      int
	sceneFrame int
	sceneTicks int
	drawFrame  int
	sceneLive  bool
}

type slideActiveGroup struct {
	group int
	pos   int
}

// Slide moves glyphs from off-frame start cells into their target positions.
//
// Rows, columns, or diagonals start in sequence according to the frame gap,
// revealing one glyph per active group per frame, then travel home with
// terminaltexteffects' path distances and easing.
func Slide(opts ...SlideOption) tarang.Effect {
	cfg := slideConfig{
		dir:       LeftToRight,
		easeFn:    ease.InOutQuad,
		gapFrames: slideGapFrames,
		gradient: tarang.NewGradient(
			slideDefaultStops[0],
			slideDefaultStops[1],
			slideDefaultStops[2],
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &slide{
		duration:       cfg.duration,
		dir:            cfg.dir,
		easeFn:         cfg.easeFn,
		gapFrames:      cfg.gapFrames,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
	}
}

type slide struct {
	duration       time.Duration
	dir            Direction
	easeFn         ease.Func
	gapFrames      int
	gradient       tarang.Gradient
	customGradient bool

	target    tarang.Target
	unstyled  bool
	totalTick int

	glyphs       []slideGlyph
	order        []int
	groupStart   []int
	groupOf      []int
	diagStartX   []float64
	spectrum     []tarang.Color
	activeGroups []slideActiveGroup
	active       []int
	inActive     []bool

	// Simulation state (rewound in Reset).
	nextGroup    int
	gapCounter   int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init precomputes the TTE group order and start cells, the vertical final
// gradient, and each glyph's 11-frame travel gradient.
func (s *slide) Init(target tarang.Target, _ uint64) {
	s.target = target
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		s.glyphs = s.glyphs[:0]
		s.order = s.order[:0]
		s.groupStart = s.groupStart[:0]
		s.groupOf = s.groupOf[:0]
		s.diagStartX = s.diagStartX[:0]
		s.activeGroups = s.activeGroups[:0]
		s.active = s.active[:0]
		s.inActive = s.inActive[:0]
		s.totalTick = 0
		s.Reset()
		return
	}

	s.unstyled = s.customGradient && len(s.gradient.Stops) == 0

	var stops []tarang.Color
	if s.customGradient {
		stops = s.gradient.Stops
	} else {
		stops = slideDefaultStops[:]
	}
	steps := [1]int{slideGradSteps}
	s.spectrum = tteBuildSpectrum(s.spectrum, stops, steps[:])

	minY, maxY := target.Glyphs[0].Y, target.Glyphs[0].Y
	for _, g := range target.Glyphs[1:] {
		if g.Y < minY {
			minY = g.Y
		}
		if g.Y > maxY {
			maxY = g.Y
		}
	}

	s.buildGroups()

	s.glyphs = resizeSlideGlyphs(s.glyphs, n)
	s.inActive = resizeBools(s.inActive, n)

	var transition [2]tarang.Color
	var sceneTmp [slideSceneLen]tarang.Color
	transSteps := [1]int{slideTransSteps}
	for i, g := range target.Glyphs {
		sg := &s.glyphs[i]
		*sg = slideGlyph{homeX: g.X, homeY: g.Y}
		sg.startX, sg.startY = s.startCell(i)

		if !s.unstyled && len(s.spectrum) > 0 {
			frac := 0.0
			if maxY > minY {
				// TTE VERTICAL: bottom row (maxY) = 0.0 -> top row (minY) = 1.0.
				frac = float64(maxY-g.Y) / float64(maxY-minY)
			}
			finalColor := tteSpectrumAt(s.spectrum, frac)
			startColor := s.spectrum[0]
			if len(stops) > 0 {
				startColor = stops[0]
			}
			transition[0] = startColor
			transition[1] = finalColor
			ramp := tteBuildSpectrum(sceneTmp[:0], transition[:], transSteps[:])
			copy(sg.colors[:], ramp)
		}

		dx := float64(g.X) - sg.startX
		dy := float64(g.Y) - sg.startY
		distance := math.Hypot(dx, dy*2.0)
		sg.maxSteps = int(math.RoundToEven(distance / slideSpeed))
	}

	if cap(s.activeGroups) < len(s.groupStart)-1 {
		s.activeGroups = make([]slideActiveGroup, 0, len(s.groupStart)-1)
	} else {
		s.activeGroups = s.activeGroups[:0]
	}
	if cap(s.active) < n {
		s.active = make([]int, 0, n)
	} else {
		s.active = s.active[:0]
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

// buildGroups flattens the TTE grouping into reveal order. Each group records
// the starting cell every member travels in from.
func (s *slide) buildGroups() {
	n := len(s.target.Glyphs)
	s.order = resizeInts(s.order, n)
	for i := range n {
		s.order[i] = i
	}

	dir := s.dir
	slices.SortStableFunc(s.order, func(a, b int) int {
		ga, gb := s.target.Glyphs[a], s.target.Glyphs[b]
		switch dir {
		case LeftToRight: // rows top-to-bottom, chars right-to-left
			if ga.Y != gb.Y {
				return ga.Y - gb.Y
			}
			return gb.X - ga.X
		case RightToLeft: // rows top-to-bottom, chars left-to-right
			if ga.Y != gb.Y {
				return ga.Y - gb.Y
			}
			return ga.X - gb.X
		case TopToBottom: // columns left-to-right, chars top-to-bottom
			if ga.X != gb.X {
				return ga.X - gb.X
			}
			return ga.Y - gb.Y
		case BottomToTop: // columns left-to-right, chars bottom-to-top
			if ga.X != gb.X {
				return ga.X - gb.X
			}
			return gb.Y - ga.Y
		default: // Diagonal top-left to bottom-right, bottom-left first.
			ka, kb := ga.X+ga.Y, gb.X+gb.Y
			if ka != kb {
				return ka - kb
			}
			return ga.X - gb.X
		}
	})

	s.groupStart = s.groupStart[:0]
	if n == 0 {
		s.groupStart = append(s.groupStart, 0)
		return
	}
	s.groupStart = append(s.groupStart, 0)
	for i := 1; i < n; i++ {
		if s.groupKey(i-1) != s.groupKey(i) {
			s.groupStart = append(s.groupStart, i)
		}
	}
	s.groupStart = append(s.groupStart, n)

	nGroups := len(s.groupStart) - 1
	s.groupOf = resizeInts(s.groupOf, n)
	s.diagStartX = resizeFloats(s.diagStartX, nGroups)
	h := s.target.Height
	for gi := range nGroups {
		start, end := s.groupStart[gi], s.groupStart[gi+1]
		for pos := start; pos < end; pos++ {
			s.groupOf[s.order[pos]] = gi
		}
		if s.dir == Diagonal {
			tail := s.target.Glyphs[s.order[end-1]]
			s.diagStartX[gi] = float64(tail.X - (h - tail.Y))
		}
	}
}

func (s *slide) groupKey(orderPos int) int {
	g := s.target.Glyphs[s.order[orderPos]]
	switch s.dir {
	case TopToBottom, BottomToTop:
		return g.X
	case Diagonal:
		return g.X + g.Y
	default:
		return g.Y
	}
}

// startCell returns the off-frame cell a glyph travels in from.
func (s *slide) startCell(glyphIdx int) (float64, float64) {
	g := s.target.Glyphs[glyphIdx]
	w, h := s.target.Width, s.target.Height
	switch s.dir {
	case RightToLeft:
		return float64(w), float64(g.Y)
	case TopToBottom:
		return float64(g.X), -1
	case BottomToTop:
		return float64(g.X), float64(h)
	case Diagonal:
		// TTE starts every diagonal member at the bottom-left corner of its
		// top-most member.
		return s.diagStartX[s.groupOf[glyphIdx]], float64(h)
	default: // LeftToRight
		return -1, float64(g.Y)
	}
}

// Reset rewinds the slide, keeping the target and options.
func (s *slide) Reset() {
	s.nextGroup = 0
	s.gapCounter = 0
	s.tick = 0
	s.elapsed = 0
	s.drawnInitial = false
	s.done = len(s.glyphs) == 0
	s.activeGroups = s.activeGroups[:0]
	s.active = s.active[:0]
	clear(s.inActive)

	for i := range s.glyphs {
		sg := &s.glyphs[i]
		sg.visible = false
		sg.active = false
		sg.pathActive = false
		sg.pathStep = 0
		sg.cellX = int(sg.startX)
		sg.cellY = int(sg.startY)
		sg.sceneFrame = 0
		sg.sceneTicks = 0
		sg.drawFrame = 0
		sg.sceneLive = false
	}
}

// Step advances the slide by dt and draws the current frame.
func (s *slide) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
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

// advanceTick activates the next group when the frame gap allows, reveals one
// glyph from every active group, then moves and animates the active glyphs.
func (s *slide) advanceTick() {
	s.tick++

	if s.gapCounter == s.gapFrames && s.nextGroup < len(s.groupStart)-1 {
		s.activeGroups = append(s.activeGroups, slideActiveGroup{group: s.nextGroup})
		s.nextGroup++
		s.gapCounter = 0
	} else if s.nextGroup < len(s.groupStart)-1 {
		s.gapCounter++
	}

	keptGroups := 0
	for _, ag := range s.activeGroups {
		start := s.groupStart[ag.group]
		end := s.groupStart[ag.group+1]
		if ag.pos < end-start {
			idx := s.order[start+ag.pos]
			ag.pos++
			sg := &s.glyphs[idx]
			sg.visible = true
			sg.active = true
			sg.pathActive = true
			sg.pathStep = 0
			sg.sceneFrame = 0
			sg.sceneTicks = 0
			sg.drawFrame = 0
			sg.sceneLive = true
			if !s.inActive[idx] {
				s.inActive[idx] = true
				s.active = append(s.active, idx)
			}
		}
		if ag.pos < end-start {
			s.activeGroups[keptGroups] = ag
			keptGroups++
		}
	}
	s.activeGroups = s.activeGroups[:keptGroups]

	kept := 0
	for _, idx := range s.active {
		sg := &s.glyphs[idx]
		if !sg.active {
			s.inActive[idx] = false
			continue
		}

		s.stepMotion(sg)
		s.stepScene(sg)

		if !sg.pathActive && !sg.sceneLive {
			sg.active = false
			s.inActive[idx] = false
			continue
		}
		s.active[kept] = idx
		kept++
	}
	s.active = s.active[:kept]

	if s.nextGroup >= len(s.groupStart)-1 && len(s.activeGroups) == 0 && len(s.active) == 0 {
		s.done = true
	}
}

func (s *slide) stepMotion(sg *slideGlyph) {
	if !sg.pathActive {
		return
	}
	if sg.maxSteps <= 0 || sg.pathStep >= sg.maxSteps {
		sg.cellX = sg.homeX
		sg.cellY = sg.homeY
		sg.pathActive = false
		return
	}
	sg.pathStep++
	factor := s.easeFn(float64(sg.pathStep) / float64(sg.maxSteps))
	// Round in terminaltexteffects cell space (1-based columns, 1-based
	// bottom-up rows) so ties-to-even lands on the same cell, then map back.
	h := float64(s.target.Height)
	startCol := sg.startX + 1
	homeCol := float64(sg.homeX) + 1
	startRow := h - sg.startY
	homeRow := h - float64(sg.homeY)
	col := math.RoundToEven(startCol + (homeCol-startCol)*factor)
	row := math.RoundToEven(startRow + (homeRow-startRow)*factor)
	sg.cellX = int(col) - 1
	sg.cellY = s.target.Height - int(row)
	if sg.pathStep >= sg.maxSteps {
		sg.pathActive = false
	}
}

func (s *slide) stepScene(sg *slideGlyph) {
	if !sg.sceneLive {
		return
	}
	// TTE returns the current frame's visual, then advances playback.
	sg.drawFrame = min(sg.sceneFrame, slideSceneLen-1)
	sg.sceneTicks++
	if sg.sceneTicks >= slideFrames {
		sg.sceneTicks = 0
		sg.sceneFrame++
		if sg.sceneFrame >= slideSceneLen {
			sg.sceneLive = false
		}
	}
}

func (s *slide) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for i := range s.glyphs {
		sg := &s.glyphs[i]
		if !sg.visible {
			continue
		}
		var st tarang.Style
		if !s.unstyled {
			st.FG = sg.colors[min(sg.drawFrame, slideSceneLen-1)]
		}
		g := s.target.Glyphs[i]
		dst.SetGlyph(sg.cellX, sg.cellY, g, st)
	}
}

func resizeSlideGlyphs(s []slideGlyph, n int) []slideGlyph {
	if cap(s) < n {
		return make([]slideGlyph, n)
	}
	return s[:n]
}
