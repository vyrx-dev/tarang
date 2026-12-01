package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// BubblesOption configures a [Bubbles] effect.
type BubblesOption func(*bubblesConfig)

type bubblesConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	count    int
	custom   bool
}

// WithBubblesDuration scales the float-pop-settle animation to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithBubblesDuration(d time.Duration) BubblesOption {
	return func(c *bubblesConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBubblesGradient sets the color ramp glyphs settle into.
//
// An empty gradient renders settled glyphs unstyled.
func WithBubblesGradient(g tarang.Gradient) BubblesOption {
	return func(c *bubblesConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithBubblesCount splits the text into a fixed number of bubbles.
//
// The default (0) uses terminaltexteffects' seeded random bubble sizes of
// five to twenty characters. Values below 1 clamp to 1.
func WithBubblesCount(n int) BubblesOption {
	return func(c *bubblesConfig) {
		c.count = max(1, n)
		c.custom = true
	}
}

// TTE BubblesConfig defaults.
const (
	bubblesGradientSteps = 12
	bubblesPopTicks      = 9
	bubblesFinalSteps    = 8
	bubblesFinalDur      = 6
	bubblesFinalFrames   = bubblesFinalSteps + 1
	bubblesFinalTicks    = bubblesFinalFrames * bubblesFinalDur
	bubblesSceneTicks    = bubblesPopTicks*2 + bubblesFinalTicks
	bubblesSpeed         = 0.5
	bubblesPopSpeed      = 0.3
	bubblesDelay         = 20
	bubblesMinGroup      = 5
	bubblesMaxGroup      = 20
	bubblesRowScale      = 2
	bubblesOriginOffset  = 10
)

var (
	bubblesDefaultStops = [2]tarang.Color{
		tarang.MustHex("#d33aff"),
		tarang.MustHex("#02ff7f"),
	}
	bubblesColors = [4]tarang.Color{
		tarang.MustHex("#d33aff"),
		tarang.MustHex("#7395c4"),
		tarang.MustHex("#43c2a7"),
		tarang.MustHex("#02ff7f"),
	}
	bubblesPopColor = tarang.MustHex("#ffffff")
)

// bubblesRingSin and bubblesRingCos hold CPython's math.sin/cos values for
// ring angles terminaltexteffects generates. Embedding them keeps ties-to-even
// rounding bit-identical to the reference on every architecture.
var bubblesRingSin = [21][20]float64{
	{},
	{0.0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 1.2246467991473532e-16, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.8660254037844387, -0.8660254037844384, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 1.0, 1.2246467991473532e-16, -1.0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.9510565162951535, 0.5877852522924732, -0.587785252292473, -0.9510565162951536, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.8660254037844386, 0.8660254037844387, 1.2246467991473532e-16, -0.8660254037844384, -0.866025403784439, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.7818314824680298, 0.9749279121818236, 0.43388373911755823, -0.433883739117558, -0.9749279121818236, -0.7818314824680299, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.7071067811865475, 1.0, 0.7071067811865476, 1.2246467991473532e-16, -0.7071067811865475, -1.0, -0.7071067811865477, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.6427876096865393, 0.984807753012208, 0.8660254037844387, 0.3420201433256689, -0.34202014332566866, -0.8660254037844384, -0.9848077530122081, -0.6427876096865396, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.5877852522924731, 0.9510565162951535, 0.9510565162951536, 0.5877852522924732, 1.2246467991473532e-16, -0.587785252292473, -0.9510565162951535, -0.9510565162951536, -0.5877852522924734, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.5406408174555976, 0.9096319953545183, 0.9898214418809328, 0.7557495743542583, 0.28173255684142967, -0.2817325568414294, -0.7557495743542582, -0.9898214418809327, -0.9096319953545186, -0.5406408174555974, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.49999999999999994, 0.8660254037844386, 1.0, 0.8660254037844387, 0.5000000000000003, 1.2246467991473532e-16, -0.4999999999999997, -0.8660254037844384, -1.0, -0.866025403784439, -0.5000000000000004, 0, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.4647231720437685, 0.8229838658936564, 0.992708874098054, 0.9350162426854148, 0.6631226582407955, 0.2393156642875581, -0.23931566428755743, -0.663122658240795, -0.9350162426854147, -0.9927088740980541, -0.8229838658936566, -0.4647231720437692, 0, 0, 0, 0, 0, 0, 0},
	{0.0, 0.4338837391175581, 0.7818314824680298, 0.9749279121818236, 0.9749279121818236, 0.7818314824680299, 0.43388373911755823, 1.2246467991473532e-16, -0.433883739117558, -0.7818314824680297, -0.9749279121818236, -0.9749279121818236, -0.7818314824680299, -0.43388373911755834, 0, 0, 0, 0, 0, 0},
	{0.0, 0.40673664307580015, 0.7431448254773941, 0.9510565162951535, 0.9945218953682734, 0.8660254037844387, 0.5877852522924732, 0.20791169081775973, -0.20791169081775907, -0.587785252292473, -0.8660254037844384, -0.9945218953682733, -0.9510565162951536, -0.7431448254773946, -0.40673664307580093, 0, 0, 0, 0, 0},
	{0.0, 0.3826834323650898, 0.7071067811865475, 0.9238795325112867, 1.0, 0.9238795325112867, 0.7071067811865476, 0.3826834323650899, 1.2246467991473532e-16, -0.38268343236508967, -0.7071067811865475, -0.9238795325112865, -1.0, -0.9238795325112866, -0.7071067811865477, -0.3826834323650904, 0, 0, 0, 0},
	{0.0, 0.3612416661871529, 0.6736956436465572, 0.8951632913550623, 0.9957341762950345, 0.961825643172819, 0.7980172272802396, 0.5264321628773557, 0.18374951781657037, -0.18374951781657012, -0.5264321628773558, -0.7980172272802395, -0.961825643172819, -0.9957341762950346, -0.8951632913550622, -0.6736956436465571, -0.36124166618715303, 0, 0, 0},
	{0.0, 0.3420201433256687, 0.6427876096865393, 0.8660254037844386, 0.984807753012208, 0.984807753012208, 0.8660254037844387, 0.6427876096865395, 0.3420201433256689, 1.2246467991473532e-16, -0.34202014332566866, -0.6427876096865393, -0.8660254037844384, -0.984807753012208, -0.9848077530122081, -0.8660254037844386, -0.6427876096865396, -0.34202014332566943, 0, 0},
	{0.0, 0.32469946920468346, 0.6142127126896678, 0.8371664782625285, 0.9694002659393304, 0.9965844930066698, 0.9157733266550575, 0.7357239106731318, 0.4759473930370737, 0.16459459028073403, -0.16459459028073378, -0.4759473930370735, -0.7357239106731313, -0.9157733266550573, -0.9965844930066698, -0.9694002659393305, -0.8371664782625288, -0.614212712689668, -0.32469946920468373, 0},
	{0.0, 0.3090169943749474, 0.5877852522924731, 0.8090169943749475, 0.9510565162951535, 1.0, 0.9510565162951536, 0.8090169943749475, 0.5877852522924732, 0.3090169943749475, 1.2246467991473532e-16, -0.3090169943749473, -0.587785252292473, -0.8090169943749473, -0.9510565162951535, -1.0, -0.9510565162951536, -0.8090169943749476, -0.5877852522924734, -0.3090169943749476},
}

var bubblesRingCos = [21][20]float64{
	{},
	{1.0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, -1.0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, -0.4999999999999998, -0.5000000000000004, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 6.123233995736766e-17, -1.0, -1.8369701987210297e-16, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.30901699437494745, -0.8090169943749473, -0.8090169943749476, 0.30901699437494723, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.5000000000000001, -0.4999999999999998, -1.0, -0.5000000000000004, 0.49999999999999933, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.6234898018587336, -0.22252093395631434, -0.900968867902419, -0.9009688679024191, -0.2225209339563146, 0.6234898018587334, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.7071067811865476, 6.123233995736766e-17, -0.7071067811865475, -1.0, -0.7071067811865477, -1.8369701987210297e-16, 0.7071067811865474, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.766044443118978, 0.17364817766693041, -0.4999999999999998, -0.9396926207859083, -0.9396926207859084, -0.5000000000000004, 0.17364817766692997, 0.7660444431189778, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.8090169943749475, 0.30901699437494745, -0.30901699437494734, -0.8090169943749473, -1.0, -0.8090169943749476, -0.30901699437494756, 0.30901699437494723, 0.8090169943749473, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.8412535328311812, 0.41541501300188644, -0.142314838273285, -0.654860733945285, -0.9594929736144974, -0.9594929736144975, -0.6548607339452852, -0.14231483827328523, 0.41541501300188605, 0.8412535328311812, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.8660254037844387, 0.5000000000000001, 6.123233995736766e-17, -0.4999999999999998, -0.8660254037844385, -1.0, -0.8660254037844388, -0.5000000000000004, -1.8369701987210297e-16, 0.49999999999999933, 0.8660254037844384, 0, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.8854560256532099, 0.5680647467311559, 0.12053668025532323, -0.35460488704253545, -0.7485107481711009, -0.9709418174260519, -0.9709418174260521, -0.7485107481711013, -0.3546048870425359, 0.12053668025532233, 0.5680647467311556, 0.8854560256532096, 0, 0, 0, 0, 0, 0, 0},
	{1.0, 0.9009688679024191, 0.6234898018587336, 0.22252093395631445, -0.22252093395631434, -0.6234898018587335, -0.900968867902419, -1.0, -0.9009688679024191, -0.6234898018587337, -0.2225209339563146, 0.22252093395631423, 0.6234898018587334, 0.900968867902419, 0, 0, 0, 0, 0, 0},
	{1.0, 0.9135454576426009, 0.6691306063588582, 0.30901699437494745, -0.10452846326765333, -0.4999999999999998, -0.8090169943749473, -0.9781476007338056, -0.9781476007338057, -0.8090169943749476, -0.5000000000000004, -0.10452846326765423, 0.30901699437494723, 0.6691306063588578, 0.9135454576426005, 0, 0, 0, 0, 0},
	{1.0, 0.9238795325112867, 0.7071067811865476, 0.38268343236508984, 6.123233995736766e-17, -0.3826834323650897, -0.7071067811865475, -0.9238795325112867, -1.0, -0.9238795325112868, -0.7071067811865477, -0.38268343236509034, -1.8369701987210297e-16, 0.38268343236509, 0.7071067811865474, 0.9238795325112865, 0, 0, 0, 0},
	{1.0, 0.9324722294043558, 0.7390089172206591, 0.4457383557765383, 0.09226835946330202, -0.2736629900720829, -0.6026346363792563, -0.8502171357296142, -0.9829730996839018, -0.9829730996839018, -0.8502171357296141, -0.6026346363792565, -0.2736629900720831, 0.09226835946330154, 0.44573835577653853, 0.7390089172206592, 0.9324722294043558, 0, 0, 0},
	{1.0, 0.9396926207859084, 0.766044443118978, 0.5000000000000001, 0.17364817766693041, -0.1736481776669303, -0.4999999999999998, -0.7660444431189779, -0.9396926207859083, -1.0, -0.9396926207859084, -0.766044443118978, -0.5000000000000004, -0.17364817766693033, 0.17364817766692997, 0.5000000000000001, 0.7660444431189778, 0.9396926207859081, 0, 0},
	{1.0, 0.9458172417006346, 0.7891405093963936, 0.546948158122427, 0.24548548714079924, -0.08257934547233227, -0.40169542465296926, -0.6772815716257409, -0.879473751206489, -0.9863613034027223, -0.9863613034027224, -0.8794737512064891, -0.6772815716257414, -0.40169542465296987, -0.08257934547233274, 0.2454854871407988, 0.5469481581224266, 0.7891405093963934, 0.9458172417006346, 0},
	{1.0, 0.9510565162951535, 0.8090169943749475, 0.5877852522924731, 0.30901699437494745, 6.123233995736766e-17, -0.30901699437494734, -0.587785252292473, -0.8090169943749473, -0.9510565162951535, -1.0, -0.9510565162951536, -0.8090169943749476, -0.5877852522924732, -0.30901699437494756, -1.8369701987210297e-16, 0.30901699437494723, 0.5877852522924729, 0.8090169943749473, 0.9510565162951535},
}

// bubblesRingValue returns the precomputed sine or cosine for ring point i of n.
func bubblesRingValue(table *[21][20]float64, n, i int) float64 {
	if n >= 1 && n <= 20 && i >= 0 && i < n {
		return table[n][i]
	}
	angle := (2 * math.Pi / float64(n)) * float64(i)
	if table == &bubblesRingSin {
		return math.Sin(angle)
	}
	return math.Cos(angle)
}

// Bubbles floats the text in drifting bubble rings, pops each ring in turn, and
// glides the released glyphs into their home cells.
//
// Bubble grouping, origins, pop columns, and colors replay terminaltexteffects'
// seeded Mersenne Twister stream so a seeded Tarang run matches TTE tick for
// tick.
func Bubbles(opts ...BubblesOption) tarang.Effect {
	cfg := bubblesConfig{
		gradient: tarang.NewGradient(bubblesDefaultStops[0], bubblesDefaultStops[1]),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &bubbles{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.custom && len(cfg.gradient.Stops) > 0,
		count:          cfg.count,
	}
}

type bubbles struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	count          int

	target      tarang.Target
	width       int
	height      int
	unstyled    bool
	spectrum    []tarang.Color
	final       []tarang.Color
	col         []int
	inRow       []int
	visible     []bool
	layer1      []bool
	posX        []int
	posY        []int
	bubbleColor []tarang.Color

	popped     []bool
	settled    []bool
	popOutDone []bool
	popOut     []bubPath
	finalPath  []bubPath
	finalDone  []bool
	sceneTick  []int

	bubbles   []bubBubble
	bubbleAt  int
	animating []int

	// Scratch circles, sized to the glyph count.
	circleA []int
	circleB []int

	// Simulation state (rewound in Reset).
	rng          ttePythonRand
	rngStart     ttePythonRand
	bubbleStep   int
	activeCount  int
	elapsed      time.Duration
	totalTick    int
	tick         int
	drawnInitial bool
	done         bool
}

type bubBubble struct {
	chars     []int
	radius    int
	lowestRow int
	color     tarang.Color

	anchorX int
	anchorY int

	startX  float64
	startY  float64
	endX    float64
	endY    float64
	total   float64
	maxStep int
	step    int

	landed bool
}

type bubPath struct {
	speed   float64
	ease    func(float64) float64
	startX  float64
	startY  float64
	endX    float64
	endY    float64
	total   float64
	maxStep int
	step    int
}

// activate starts a path from the given exact position.
func (p *bubPath) activate(fromX, fromY, toX, toY float64) {
	p.startX, p.startY = fromX, fromY
	p.endX, p.endY = toX, toY
	p.total = tteHypot(toX-fromX, (toY-fromY)*bubblesRowScale)
	p.maxStep = int(math.RoundToEven(p.total / p.speed))
	p.step = 0
}

// step advances the path once and returns the new exact position.
func (p *bubPath) stepOnce() (float64, float64) {
	if p.maxStep == 0 || p.step >= p.maxStep || p.total == 0 {
		return p.endX, p.endY
	}
	p.step++
	factor := float64(p.step) / float64(p.maxStep)
	if p.ease != nil {
		factor = p.ease(factor)
	}
	travel := float64(factor * p.total)
	t := travel / p.total
	u := 1 - t
	return float64(u*p.startX) + float64(t*p.endX), float64(u*p.startY) + float64(t*p.endY)
}

// Init replays terminaltexteffects' build RNG to form every bubble, then
// dry-runs the timeline so an explicit duration maps its final tick.
func (b *bubbles) Init(target tarang.Target, seed uint64) {
	b.target = target
	b.width, b.height = target.Width, target.Height
	b.totalTick = 0
	b.bubbles = b.bubbles[:0]
	b.bubbleAt = 0
	b.animating = b.animating[:0]

	n := len(target.Glyphs)
	if n == 0 || b.width <= 0 || b.height <= 0 {
		b.Reset()
		return
	}

	b.unstyled = len(b.gradient.Stops) == 0

	var stops []tarang.Color
	if b.customGradient {
		stops = b.gradient.Stops
	} else {
		stops = bubblesDefaultStops[:]
	}
	b.spectrum = tteBuildSpectrum(b.spectrum[:0], stops, []int{bubblesGradientSteps})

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
	minCol, maxCol := minX+1, maxX+1
	minRow, maxRow := b.height-maxY, b.height-minY

	b.col = resizeInts(b.col, n)
	b.inRow = resizeInts(b.inRow, n)
	b.posX = resizeInts(b.posX, n)
	b.posY = resizeInts(b.posY, n)
	b.bubbleColor = resizeColors(b.bubbleColor, n)
	b.visible = resizeBools(b.visible, n)
	b.layer1 = resizeBools(b.layer1, n)
	b.popped = resizeBools(b.popped, n)
	b.settled = resizeBools(b.settled, n)
	b.popOutDone = resizeBools(b.popOutDone, n)
	b.finalDone = resizeBools(b.finalDone, n)
	b.sceneTick = resizeInts(b.sceneTick, n)
	b.final = resizeColors(b.final, n)
	b.popOut = resizePaths(b.popOut, n)
	b.finalPath = resizePaths(b.finalPath, n)
	b.circleA = resizeInts(b.circleA, 2*n)
	b.circleB = resizeInts(b.circleB, 2*n)

	for i, g := range target.Glyphs {
		b.col[i] = g.X + 1
		b.inRow[i] = b.height - g.Y
		b.layer1[i] = true
		if b.unstyled {
			b.final[i] = tarang.Color{}
		} else {
			b.final[i] = tteDiagonalColor(b.spectrum, b.col[i], b.inRow[i], minCol, maxCol, minRow, maxRow)
		}
	}

	// Build the bottom-to-top, left-to-right character order TTE groups with.
	order := b.bottomToTopOrder()
	rng := newTTEPythonRand(seed)
	cursor := 0
	for cursor < len(order) {
		var size int
		switch {
		case b.count > 0:
			remainingBubbles := b.count - len(b.bubbles)
			remainingChars := len(order) - cursor
			size = max((remainingChars+remainingBubbles-1)/remainingBubbles, 1)
		case len(order)-cursor < bubblesMinGroup:
			size = len(order) - cursor
		default:
			upper := min(len(order)-cursor, bubblesMaxGroup)
			size = bubblesMinGroup + rng.below(upper-bubblesMinGroup+1)
		}
		group := make([]int, size)
		copy(group, order[cursor:cursor+size])
		cursor += size

		originCol := 1 + rng.below(b.width)
		waypointCol := 1 + rng.below(b.width)
		color := bubblesColors[rng.below(len(bubblesColors))]
		b.bubbles = append(b.bubbles, b.makeBubble(group, originCol, waypointCol, color))
	}
	b.rngStart = rng

	b.Reset()
	for {
		b.advanceTick()
		if b.complete() {
			break
		}
	}
	b.totalTick = b.tick
	b.Reset()
}

// bottomToTopOrder returns glyph indices sorted by TTE row ascending then
// column ascending, matching get_characters_grouped(ROW_BOTTOM_TO_TOP).
func (b *bubbles) bottomToTopOrder() []int {
	order := make([]int, len(b.target.Glyphs))
	byRow := make(map[int][]int, b.height)
	rows := make([]int, 0, b.height)
	for i := range b.target.Glyphs {
		row := b.inRow[i]
		if _, ok := byRow[row]; !ok {
			rows = append(rows, row)
		}
		byRow[row] = append(byRow[row], i)
	}
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j] < rows[j-1]; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
	at := 0
	for _, row := range rows {
		group := byRow[row]
		for i := 1; i < len(group); i++ {
			for j := i; j > 0 && b.col[group[j]] < b.col[group[j-1]]; j-- {
				group[j], group[j-1] = group[j-1], group[j]
			}
		}
		at += copy(order[at:], group)
	}
	return order
}

// makeBubble constructs one bubble and places its characters on the ring.
func (b *bubbles) makeBubble(chars []int, originCol, waypointCol int, color tarang.Color) bubBubble {
	bub := bubBubble{
		chars:     chars,
		radius:    bubblesRowScale * max(len(chars)/5, 1),
		color:     color,
		anchorX:   originCol,
		anchorY:   b.height + bubblesOriginOffset,
		startX:    float64(originCol),
		startY:    float64(b.height + bubblesOriginOffset),
		endX:      float64(waypointCol),
		lowestRow: b.inRow[chars[0]],
	}
	for _, gi := range chars[1:] {
		if b.inRow[gi] < bub.lowestRow {
			bub.lowestRow = b.inRow[gi]
		}
	}
	for _, gi := range chars {
		b.bubbleColor[gi] = color
	}
	bub.endY = float64(bub.lowestRow)
	bub.total = tteHypot(bub.endX-bub.startX, (bub.endY-bub.startY)*bubblesRowScale)
	bub.maxStep = int(math.RoundToEven(bub.total / bubblesSpeed))
	b.setBubbleCoords(&bub, bub.anchorX, bub.anchorY)
	return bub
}

// setBubbleCoords places every character on the bubble's ring and records
// whether the ring reached its lowest row.
func (b *bubbles) setBubbleCoords(bub *bubBubble, centerX, centerY int) {
	bub.landed = false
	bub.anchorX, bub.anchorY = centerX, centerY
	b.circlePoints(b.circleA, centerX, centerY, bub.radius, len(bub.chars), false)
	for i, gi := range bub.chars {
		b.posX[gi] = b.circleA[2*i]
		b.posY[gi] = b.circleA[2*i+1]
		if b.posY[gi] == bub.lowestRow {
			bub.landed = true
		}
	}
}

// circlePoints writes 2*limit ints (x, y) of TTE's terminal-adjusted circle.
func (b *bubbles) circlePoints(dst []int, originX, originY, radius, limit int, unique bool) int {
	if radius == 0 {
		if limit > 0 {
			dst[0], dst[1] = originX, originY
			for i := 1; i < limit; i++ {
				dst[2*i], dst[2*i+1] = originX, originY
			}
			return limit
		}
		return 0
	}
	rowRadius := radius / bubblesRowScale
	count := 0
	for i := range limit {
		x := int(math.RoundToEven(float64(originX) + float64(float64(radius)*bubblesRingValue(&bubblesRingCos, limit, i))))
		y := int(math.RoundToEven(float64(originY) + float64(float64(rowRadius)*bubblesRingValue(&bubblesRingSin, limit, i))))
		if unique {
			duplicate := false
			for k := range count {
				if dst[2*k] == x && dst[2*k+1] == y {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
		}
		dst[2*count], dst[2*count+1] = x, y
		count++
	}
	return count
}

// complete reports whether the TTE iterator would stop.
func (b *bubbles) complete() bool {
	return b.bubbleAt >= len(b.bubbles) && len(b.animating) == 0 && b.activeCount == 0
}

// Reset rewinds the animation, keeping the built target and timing.
func (b *bubbles) Reset() {
	b.rng = b.rngStart
	b.bubbleAt = 0
	b.animating = b.animating[:0]
	b.bubbleStep = 0
	b.activeCount = 0
	b.tick = 0
	b.elapsed = 0
	b.drawnInitial = false
	b.done = len(b.target.Glyphs) == 0
	for i := range b.visible {
		b.visible[i] = false
		b.layer1[i] = true
		b.popped[i] = false
		b.settled[i] = false
		b.popOutDone[i] = false
		b.finalDone[i] = false
		b.sceneTick[i] = 0
		b.posX[i] = 0
		b.posY[i] = 0
	}
	for i := range b.bubbles {
		bub := &b.bubbles[i]
		bub.anchorX = int(bub.startX)
		bub.anchorY = int(bub.startY)
		bub.step = 0
		b.setBubbleCoords(bub, bub.anchorX, bub.anchorY)
	}
}

// advanceTick runs one terminaltexteffects frame.
func (b *bubbles) advanceTick() {
	b.tick++
	if b.totalTick > 0 && b.tick >= b.totalTick {
		b.done = true
	}

	if b.bubbleAt < len(b.bubbles) && b.bubbleStep >= bubblesDelay {
		bub := &b.bubbles[b.bubbleAt]
		b.bubbleAt++
		for _, gi := range bub.chars {
			b.visible[gi] = true
		}
		b.animating = append(b.animating, b.bubbleAt-1)
		b.bubbleStep = 0
	}
	b.bubbleStep++

	// Pop landed bubbles before moving the rest.
	kept := b.animating[:0]
	for _, bi := range b.animating {
		bub := &b.bubbles[bi]
		if bub.landed {
			b.popBubble(bub)
			continue
		}
		kept = append(kept, bi)
	}
	b.animating = kept

	for _, bi := range b.animating {
		b.moveBubble(&b.bubbles[bi])
	}

	for i := range b.popped {
		if !b.popped[i] {
			continue
		}
		b.tickPopped(i)
	}
}

// moveBubble advances the anchor and re-places the ring's characters.
func (b *bubbles) moveBubble(bub *bubBubble) {
	if bub.maxStep > 0 && bub.step < bub.maxStep {
		bub.step++
	}
	t := 1.0
	if bub.maxStep > 0 {
		travel := float64((float64(bub.step) / float64(bub.maxStep)) * bub.total)
		t = travel / bub.total
	}
	u := 1 - t
	x := int(math.RoundToEven(float64(float64(u)*bub.startX) + float64(float64(t)*bub.endX)))
	y := int(math.RoundToEven(float64(float64(u)*bub.startY) + float64(float64(t)*bub.endY)))
	b.setBubbleCoords(bub, x, y)
}

// popBubble expands each character onto the pop ring and starts its pop scenes.
func (b *bubbles) popBubble(bub *bubBubble) {
	count := b.circlePoints(b.circleB, bub.anchorX, bub.anchorY, bub.radius+3*bubblesRowScale, len(bub.chars), true)
	for i, gi := range bub.chars {
		b.popped[gi] = true
		b.settled[gi] = false
		b.popOutDone[gi] = false
		b.finalDone[gi] = false
		b.sceneTick[gi] = 0
		b.layer1[gi] = true
		b.activeCount++
		if i >= count {
			b.popOut[gi] = bubPath{}
			b.popOut[gi].activate(float64(b.posX[gi]), float64(b.posY[gi]), float64(b.posX[gi]), float64(b.posY[gi]))
			b.popOut[gi].speed = bubblesPopSpeed
			b.popOut[gi].ease = bubblesOutExpo
			continue
		}
		p := bubPath{speed: bubblesPopSpeed, ease: bubblesOutExpo}
		p.activate(float64(b.posX[gi]), float64(b.posY[gi]), float64(b.circleB[2*i]), float64(b.circleB[2*i+1]))
		b.popOut[gi] = p
	}
}

// tickPopped advances one popped character's pop path, final path, and scene.
func (b *bubbles) tickPopped(i int) {
	if b.settled[i] {
		return
	}
	if !b.popOutDone[i] {
		p := &b.popOut[i]
		x, y := p.stepOnce()
		b.posX[i] = int(math.RoundToEven(x))
		b.posY[i] = int(math.RoundToEven(y))
		if p.step >= p.maxStep {
			b.popOutDone[i] = true
			fp := &b.finalPath[i]
			fp.speed = bubblesPopSpeed
			fp.ease = bubblesInOutExpo
			fp.activate(x, y, float64(b.col[i]), float64(b.inRow[i]))
		}
	} else if !b.finalDone[i] {
		p := &b.finalPath[i]
		x, y := p.stepOnce()
		b.posX[i] = int(math.RoundToEven(x))
		b.posY[i] = int(math.RoundToEven(y))
		if p.step >= p.maxStep {
			b.finalDone[i] = true
			b.layer1[i] = false
		}
	}

	if b.sceneTick[i] < bubblesSceneTicks {
		b.sceneTick[i]++
	}
	if b.finalDone[i] && b.sceneTick[i] >= bubblesSceneTicks {
		b.settled[i] = true
		b.activeCount--
	}
}

// Step advances the animation by dt and draws the current frame.
func (b *bubbles) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.drawnInitial = true
		b.done = true
		return true, true
	}

	if b.done && b.drawnInitial {
		return false, true
	}
	if dt > 0 {
		b.elapsed += dt
	}
	targetTick := b.targetTick()

	if !b.drawnInitial {
		if b.duration > 0 && b.totalTick <= 1 {
			if b.elapsed < b.duration {
				b.drawnInitial = true
				b.render(dst)
				return true, false
			}
			b.advanceTick()
			b.drawnInitial = true
			b.done = true
			b.render(dst)
			return true, true
		}
		b.advanceTick()
		b.drawnInitial = true
		for b.tick < targetTick && !b.done {
			b.advanceTick()
		}
		b.render(dst)
		return true, b.done
	}

	if b.duration > 0 && b.totalTick <= 1 {
		if b.elapsed < b.duration {
			return false, false
		}
		b.done = true
		b.render(dst)
		return true, true
	}
	if targetTick <= b.tick {
		return false, false
	}
	for b.tick < targetTick && !b.done {
		b.advanceTick()
	}
	b.render(dst)
	return true, b.done
}

// targetTick maps elapsed time to the 1-based simulation tick.
func (b *bubbles) targetTick() int {
	if b.duration > 0 {
		return tteScaleTargetTick(b.elapsed, b.duration, b.totalTick) + 1
	}
	return tteScaleTargetTick(b.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints layer 0 (settled) characters before layer 1 (bubbling) ones.
func (b *bubbles) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	for layer := range 2 {
		layer1 := layer == 1
		for i := range b.target.Glyphs {
			if !b.visible[i] || b.layer1[i] != layer1 {
				continue
			}
			b.drawGlyph(dst, i)
		}
	}
}

// drawGlyph writes one character at its current coordinate and visual.
func (b *bubbles) drawGlyph(dst *tarang.Frame, i int) {
	g := b.target.Glyphs[i]
	y := b.height - b.posY[i]
	x := b.posX[i] - 1
	if y < 0 || y >= b.height || x < 0 || x >= b.width {
		return
	}

	style := tarang.Style{}
	useGlyph := true
	var symbol rune
	if !b.popped[i] {
		style.FG = b.bubbleColor[i]
	} else {
		switch {
		case b.sceneTick[i] < bubblesPopTicks:
			useGlyph = false
			symbol = '*'
			style.FG = bubblesPopColor
		case b.sceneTick[i] < bubblesPopTicks*2:
			useGlyph = false
			symbol = '\''
			style.FG = bubblesPopColor
		default:
			if !b.unstyled {
				frame := (b.sceneTick[i] - (bubblesPopTicks*2 + 1)) / bubblesFinalDur
				frame = min(max(frame, 0), bubblesFinalFrames-1)
				style.FG = tteLerpColor(bubblesPopColor, b.final[i], float64(frame)/float64(bubblesFinalSteps))
			}
		}
	}
	if useGlyph {
		dst.SetGlyph(x, y, g, style)
		return
	}
	dst.SetRune(x, y, symbol, style)
}

// resizePaths resizes a bubPath slice to n, reusing its backing array.
func resizePaths(s []bubPath, n int) []bubPath {
	if cap(s) < n {
		return make([]bubPath, n)
	}
	s = s[:n]
	clear(s)
	return s
}

// bubblesOutExpo mirrors terminaltexteffects' out_expo easing.
func bubblesOutExpo(t float64) float64 {
	if t == 1 {
		return 1
	}
	return 1 - math.Pow(2, -10*t)
}

// bubblesInOutExpo mirrors terminaltexteffects' in_out_expo easing.
func bubblesInOutExpo(t float64) float64 {
	if t == 0 {
		return 0
	}
	if t == 1 {
		return 1
	}
	if t < 0.5 {
		return math.Pow(2, 20*t-10) / 2
	}
	return (2 - math.Pow(2, -20*t+10)) / 2
}
