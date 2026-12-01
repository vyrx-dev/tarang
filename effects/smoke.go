package effects

import (
	"slices"
	"time"

	"github.com/vyrx-dev/tarang"
)

// SmokeOption configures a [Smoke] effect.
type SmokeOption func(*smokeConfig)

type smokeConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	custom   bool
}

// WithSmokeDuration scales the smoke flood to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithSmokeDuration(d time.Duration) SmokeOption {
	return func(c *smokeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithSmokeGradient sets the final color ramp the colorized glyphs settle into.
//
// An empty gradient settles glyphs unstyled.
func WithSmokeGradient(g tarang.Gradient) SmokeOption {
	return func(c *smokeConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithSmokeColor sets the color of the text before the smoke colorizes it.
//
// An unset color leaves text and smoke glyphs unstyled until they settle into
// the final gradient.
func WithSmokeColor(c tarang.Color) SmokeOption {
	return func(cfg *smokeConfig) {
		cfg.color = c
	}
}

// TTE SmokeConfig defaults.
const (
	smokeGradientSteps       = 12
	smokeSceneDuration       = 3
	smokePaintDuration       = 5
	smokeWeightDraw          = 100
	smokeNoWeight      int32 = -1
)

var smokeDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8a008a"),
	tarang.MustHex("#00d1ff"),
	tarang.MustHex("#ffffff"),
}

var smokeDefaultStart = tarang.MustHex("#7a7a7a")

var smokeRampStops = [2]tarang.Color{
	tarang.MustHex("#242424"),
	tarang.MustHex("#ffffff"),
}

// smokeSymbols is terminaltexteffects' default smoke density ramp.
var smokeSymbols = [5]rune{'░', '▒', '▓', '▒', '░'}

// Shared helpers retained for sibling effects that still use them.
var (
	_ = resizeDurations
	_ = fadeColor
	_ = mixHash
)

// Smoke floods the text boundary with a billowing smoke front that colorizes
// every glyph it crosses, then settles into a vertical final gradient.
//
// The weighted spanning tree, breadth-first flood order, scene timing, and
// gradient colors replay terminaltexteffects' seeded Mersenne Twister stream,
// so a seeded Tarang run matches TTE tick for tick.
func Smoke(opts ...SmokeOption) tarang.Effect {
	cfg := smokeConfig{
		gradient: tarang.NewGradient(smokeDefaultStops[0], smokeDefaultStops[1], smokeDefaultStops[2]),
		color:    smokeDefaultStart,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &smoke{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom,
		unstyled:       cfg.custom && len(cfg.gradient.Stops) == 0,
		startColor:     cfg.color,
	}
}

type smokeLink struct {
	a, b int32
}

type smoke struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	unstyled       bool
	startColor     tarang.Color

	target        tarang.Target
	width, height int
	nodeCount     int

	owner  []int32
	leadAt []int32
	order  []int32
	col    []int32
	row    []int32
	wide   []int32
	glyph  []int32
	depth  []int32
	final  []tarang.Color
	paint  []tarang.Color

	paintLen    int
	smokeSym    []rune
	smokeCol    []tarang.Color
	smokeFrames int
	smokeTicks  int
	paintTicks  int
	life        int

	textLeft, textRight int
	textBottom, textTop int

	weights  []int32
	pending  [smokeWeightDraw][]smokeLink
	adjStart []int32
	adjNext  []int32
	adjNode  []int32
	queue    []int32
	scratch  []tarang.Color
	stops    []tarang.Color
	paintStp []tarang.Color

	totalTick    int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' weighted spanning tree and breadth-first
// flood, then precomputes each character's visual timeline.
func (s *smoke) Init(target tarang.Target, seed uint64) {
	s.target = target
	s.width, s.height = target.Width, target.Height
	s.totalTick = 0
	if len(target.Glyphs) == 0 || s.width <= 0 || s.height <= 0 {
		s.Reset()
		return
	}

	s.buildNodes()
	s.buildSpectra()
	s.buildTree(seed)
	s.Reset()
}

// buildNodes assigns every canvas cell to an input glyph or fill character.
func (s *smoke) buildNodes() {
	w, h := s.width, s.height
	cells := w * h
	n := len(s.target.Glyphs)

	s.leadAt = resizeInt32s(s.leadAt, cells)
	for i := range s.leadAt {
		s.leadAt[i] = -1
	}
	for i, g := range s.target.Glyphs {
		idx := g.Y*w + g.X
		if idx < 0 || idx >= cells {
			continue
		}
		s.leadAt[idx] = int32(i)
		for k := 1; k < int(g.Width) && idx+k < (g.Y+1)*w; k++ {
			s.leadAt[idx+k] = -2
		}
	}

	s.owner = resizeInt32s(s.owner, cells)
	fillCount := 0
	for idx := range s.leadAt {
		switch {
		case s.leadAt[idx] == -2:
			if idx > 0 {
				s.owner[idx] = s.owner[idx-1]
			}
		case s.leadAt[idx] >= 0:
			s.owner[idx] = s.leadAt[idx]
		default:
			s.owner[idx] = int32(n + fillCount)
			fillCount++
		}
	}
	s.nodeCount = n + fillCount

	s.col = resizeInt32s(s.col, s.nodeCount)
	s.row = resizeInt32s(s.row, s.nodeCount)
	s.wide = resizeInt32s(s.wide, s.nodeCount)
	s.glyph = resizeInt32s(s.glyph, s.nodeCount)
	s.depth = resizeInt32s(s.depth, s.nodeCount)

	s.textLeft, s.textRight = s.width+1, 0
	s.textBottom, s.textTop = s.height+1, 0
	for i, g := range s.target.Glyphs {
		s.col[i] = int32(g.X + 1)
		s.row[i] = int32(s.height - g.Y)
		s.wide[i] = int32(g.Width)
		s.glyph[i] = int32(i)
		s.textLeft = min(s.textLeft, g.X+1)
		s.textRight = max(s.textRight, g.X+int(g.Width))
		s.textBottom = min(s.textBottom, s.height-g.Y)
		s.textTop = max(s.textTop, s.height-g.Y)
	}
	fill := n
	for y := range h {
		for x := range w {
			idx := y*w + x
			if s.leadAt[idx] >= 0 || s.leadAt[idx] == -2 {
				continue
			}
			s.col[fill] = int32(x + 1)
			s.row[fill] = int32(h - y)
			s.wide[fill] = 1
			s.glyph[fill] = -1
			fill++
		}
	}

	// Characters iterate top-to-bottom, left-to-right; a wide glyph owns its
	// continuation cell and is visited once at its leading column.
	s.order = s.order[:0]
	for y := range h {
		for x := range w {
			idx := y*w + x
			if s.leadAt[idx] == -2 {
				continue
			}
			s.order = append(s.order, s.owner[idx])
		}
	}
}

// buildSpectra precomputes the final gradient, paint palettes, and smoke ramp.
func (s *smoke) buildSpectra() {
	stops := s.gradient.Stops
	if !s.customGradient {
		stops = smokeDefaultStops[:]
	}

	s.final = resizeColors(s.final, s.nodeCount)
	for i := range s.final {
		s.final[i] = tarang.Color{}
	}
	if len(stops) > 0 {
		spectrum := tteBuildSpectrum(s.scratch[:0], stops, []int{smokeGradientSteps})
		s.scratch = spectrum
		span := s.textTop - s.textBottom
		for node := range s.nodeCount {
			col, row := int(s.col[node]), int(s.row[node])
			if col < s.textLeft || col > s.textRight || row < s.textBottom || row > s.textTop {
				continue
			}
			frac := 0.0
			if span > 0 {
				frac = (float64(row) - float64(s.textBottom)) / float64(span)
			}
			s.final[node] = tteSpectrumAt(spectrum, frac)
		}
	}

	// Paint scene: the final gradient stops followed by the character's own
	// final color, with five transitions per stop pair.
	if s.unstyled || len(stops) == 0 {
		s.paintLen = 1
		s.paint = resizeColors(s.paint, s.nodeCount)
		for i := range s.paint {
			s.paint[i] = tarang.Color{}
		}
	} else {
		s.paintLen = smokePaintDuration*len(stops) + 1
		s.paint = resizeColors(s.paint, s.nodeCount*s.paintLen)
		s.paintStp = resizeColors(s.paintStp, len(stops)+1)
		copy(s.paintStp, stops)
		for node := range s.nodeCount {
			s.paintStp[len(stops)] = s.final[node]
			palette := s.paint[node*s.paintLen : (node+1)*s.paintLen]
			tteBuildSpectrum(palette[:0], s.paintStp, []int{smokePaintDuration})
		}
	}

	// Smoke scene ramp: the fixed dark-to-white smoke stops followed by the
	// final stops in reverse.
	s.stops = s.stops[:0]
	s.stops = append(s.stops, smokeRampStops[0], smokeRampStops[1])
	for i := range slices.Backward(stops) {
		s.stops = append(s.stops, stops[i])
	}
	ramp := tteBuildSpectrum(s.scratch[:0], s.stops, []int{3, 4})
	s.scratch = ramp
	s.smokeFrames = max(len(smokeSymbols), len(ramp))
	s.smokeSym = resizeRunes(s.smokeSym, s.smokeFrames)
	s.smokeCol = resizeColors(s.smokeCol, s.smokeFrames)
	for i := range s.smokeFrames {
		if len(smokeSymbols) >= len(ramp) {
			s.smokeSym[i] = smokeSymbols[i]
			s.smokeCol[i] = ramp[cyclicIndex(len(smokeSymbols), len(ramp), i)]
		} else {
			s.smokeSym[i] = smokeSymbols[cyclicIndex(len(ramp), len(smokeSymbols), i)]
			s.smokeCol[i] = ramp[i]
		}
	}
	s.smokeTicks = smokeSceneDuration * s.smokeFrames
	s.paintTicks = smokePaintDuration * s.paintLen
	s.life = s.smokeTicks + s.paintTicks
}

// buildTree replays the seeded weighted Prim tree and breadth-first flood.
func (s *smoke) buildTree(seed uint64) {
	rng := newTTEPythonRand(seed)
	start := s.nodeAt(
		s.textLeft+rng.below(s.textRight-s.textLeft+1),
		s.textBottom+rng.below(s.textTop-s.textBottom+1),
	)

	s.weights = resizeInt32s(s.weights, s.nodeCount)
	for i := range s.weights {
		s.weights[i] = smokeNoWeight
	}
	for _, node := range s.order {
		weight := int32(rng.below(smokeWeightDraw))
		if s.inTextRect(int(node)) {
			s.weights[node] = weight
		}
	}
	s.weights[start] = smokeNoWeight

	fillStart := s.nodeAt(
		s.textLeft+rng.below(s.textRight-s.textLeft+1),
		s.textBottom+rng.below(s.textTop-s.textBottom+1),
	)

	for i := range s.pending {
		s.pending[i] = s.pending[i][:0]
	}
	s.adjStart = resizeInt32s(s.adjStart, s.nodeCount+1)
	for i := range s.adjStart {
		s.adjStart[i] = 0
	}
	if cap(s.adjNext) < s.nodeCount*4 {
		s.adjNext = make([]int32, 0, s.nodeCount*4)
		s.adjNode = make([]int32, 0, s.nodeCount*4)
	} else {
		s.adjNext = s.adjNext[:0]
		s.adjNode = s.adjNode[:0]
	}

	s.addWeightedLinks(start)
	for {
		lowest := -1
		for weight := range smokeWeightDraw {
			if len(s.pending[weight]) > 0 {
				lowest = weight
				break
			}
		}
		if lowest < 0 {
			break
		}
		links := s.pending[lowest]
		j := rng.below(len(links))
		link := links[j]
		s.pending[lowest] = append(links[:j], links[j+1:]...)
		if s.weights[link.b] == smokeNoWeight {
			continue
		}
		s.adjAdd(link.a, link.b)
		s.adjAdd(link.b, link.a)
		s.weights[link.b] = smokeNoWeight
		s.addWeightedLinks(link.b)
	}

	for i := range s.depth {
		s.depth[i] = -1
	}
	s.queue = s.queue[:0]
	s.queue = append(s.queue, fillStart)
	s.depth[fillStart] = 0
	maxDepth := 0
	for head := 0; head < len(s.queue); head++ {
		node := s.queue[head]
		d := s.depth[node] + 1
		for e := s.adjStart[node]; e != 0; e = s.adjNext[e-1] {
			next := s.adjNode[e-1]
			if s.depth[next] >= 0 {
				continue
			}
			s.depth[next] = d
			maxDepth = max(maxDepth, int(d))
			s.queue = append(s.queue, next)
		}
	}

	s.totalTick = max(1, max(0, maxDepth-1)+s.life)
}

// addWeightedLinks appends the node's unlinked text-boundary neighbors in
// terminaltexteffects' north, south, west, east order.
func (s *smoke) addWeightedLinks(node int32) {
	s.addNeighbor(node, 0, 1)
	s.addNeighbor(node, 0, -1)
	s.addNeighbor(node, -1, 0)
	s.addNeighbor(node, int(s.wide[node]), 0)
}

// addNeighbor queues a cardinal neighbor's weighted link when eligible.
func (s *smoke) addNeighbor(node int32, dc, dr int) {
	col := int(s.col[node]) + dc
	row := int(s.row[node]) + dr
	if col < 1 || col > s.width || row < 1 || row > s.height {
		return
	}
	neighbor := s.nodeAt(col, row)
	if neighbor < 0 || !s.inTextRect(int(neighbor)) {
		return
	}
	weight := s.weights[neighbor]
	if weight == smokeNoWeight {
		return
	}
	s.pending[weight] = append(s.pending[weight], smokeLink{a: node, b: neighbor})
}

// adjAdd records one directed adjacency edge.
func (s *smoke) adjAdd(from, to int32) {
	s.adjNext = append(s.adjNext, s.adjStart[from])
	s.adjNode = append(s.adjNode, to)
	s.adjStart[from] = int32(len(s.adjNode))
}

// nodeAt returns the character occupying a canvas coordinate, or -1.
func (s *smoke) nodeAt(col, row int) int32 {
	if col < 1 || col > s.width || row < 1 || row > s.height {
		return -1
	}
	return s.owner[(s.height-row)*s.width+(col-1)]
}

// inTextRect reports whether the node's input coordinate lies in the text
// boundary terminaltexteffects limits the flood to.
func (s *smoke) inTextRect(node int) bool {
	col, row := int(s.col[node]), int(s.row[node])
	return col >= s.textLeft && col <= s.textRight && row >= s.textBottom && row <= s.textTop
}

// Reset rewinds the flood, keeping the precomputed tree and timelines.
func (s *smoke) Reset() {
	s.tick = 0
	s.elapsed = 0
	s.drawnInitial = false
	s.done = len(s.target.Glyphs) == 0
}

// Step advances the flood by dt and draws the current frame.
func (s *smoke) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(s.target.Glyphs) == 0 {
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
	if s.duration > 0 && s.totalTick <= 1 {
		if !s.drawnInitial {
			s.drawnInitial = true
			s.tick = 1
			s.render(dst)
			s.done = s.elapsed >= s.duration
			return true, s.done
		}
		if s.elapsed < s.duration {
			return false, false
		}
		s.done = true
		s.render(dst)
		return true, true
	}

	target := min(s.targetTick(), s.totalTick)
	target = max(target, 1)
	if s.drawnInitial && target <= s.tick {
		return false, false
	}
	s.drawnInitial = true
	s.tick = target
	s.done = s.tick >= s.totalTick
	s.render(dst)
	return true, s.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (s *smoke) targetTick() int {
	if s.duration > 0 {
		return tteScaleTargetTick(s.elapsed, s.duration, s.totalTick) + 1
	}
	return tteScaleTargetTick(s.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints every visible character for the current frame.
func (s *smoke) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for node := range s.nodeCount {
		x := int(s.col[node]) - 1
		y := s.height - int(s.row[node])
		kind, frame := s.visual(node)
		switch kind {
		case smVisualIdle:
			if s.glyph[node] >= 0 {
				dst.SetGlyph(x, y, s.target.Glyphs[s.glyph[node]], tarang.Style{FG: s.startColor})
			} else if s.startColor.Set {
				dst.SetRune(x, y, ' ', tarang.Style{FG: s.startColor})
			}
		case smVisualSmoke:
			dst.SetRune(x, y, s.smokeSym[frame], tarang.Style{FG: s.smokeCol[frame]})
		default:
			style := tarang.Style{FG: s.paint[node*s.paintLen+frame]}
			if s.glyph[node] >= 0 {
				dst.SetGlyph(x, y, s.target.Glyphs[s.glyph[node]], style)
			} else {
				dst.SetRune(x, y, ' ', style)
			}
		}
	}
}

// Visual states for a smoke character.
const (
	smVisualIdle = iota
	smVisualSmoke
	smVisualPaint
)

// visual resolves the character's current scene frame from the flood timeline.
func (s *smoke) visual(node int) (kind, frame int) {
	d := s.depth[node]
	if d < 0 {
		return smVisualIdle, 0
	}
	act := 0
	if d > 0 {
		act = int(d) - 1
	}
	t := s.tick - act
	if t < 1 {
		return smVisualIdle, 0
	}
	if t < s.smokeTicks {
		return smVisualSmoke, min((t-1)/smokeSceneDuration, s.smokeFrames-1)
	}
	f := 0
	if t > s.smokeTicks {
		f = (t - s.smokeTicks - 1) / smokePaintDuration
	}
	return smVisualPaint, min(f, s.paintLen-1)
}

// cyclicIndex returns the element of a cyclically distributed smaller
// sequence that pairs with position i of the larger sequence.
func cyclicIndex(larger, smaller, i int) int {
	if smaller <= 1 {
		return 0
	}
	repeat := larger / smaller
	overflow := larger % smaller
	overflowUsed := false
	index := 0
	current := 0
	for pos := 0; pos <= i; pos++ {
		if current >= repeat {
			if overflow > 0 {
				if overflowUsed {
					index++
					current = 0
					overflowUsed = false
				} else {
					overflowUsed = true
					overflow--
				}
			} else {
				index++
				current = 0
			}
		}
		current++
	}
	return min(index, smaller-1)
}

// resizeInt32s resizes an int32 slice to n, reusing its backing array.
func resizeInt32s(s []int32, n int) []int32 {
	if cap(s) < n {
		return make([]int32, n)
	}
	return s[:n]
}
