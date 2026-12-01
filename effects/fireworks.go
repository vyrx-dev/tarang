package effects

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/vyrx-dev/tarang"
)

// FireworksOption configures a [Fireworks] effect.
type FireworksOption func(*fireworksConfig)

type fireworksConfig struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	shells         int
	customShells   bool
}

// WithFireworksDuration scales the fireworks launch, burst, and fall animation
// to finish in d.
//
// Non-positive durations are ignored, keeping the native 60 FPS timing.
func WithFireworksDuration(d time.Duration) FireworksOption {
	return func(c *fireworksConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithFireworksGradient sets the horizontal color ramp glyphs settle into.
//
// An empty gradient renders the shells, blooms, and final text unstyled.
func WithFireworksGradient(g tarang.Gradient) FireworksOption {
	return func(c *fireworksConfig) {
		c.gradient = g
		c.customGradient = true
	}
}

// WithFireworksShells sets how many firework shells share the glyphs.
//
// Values below 1 are clamped to 1.
func WithFireworksShells(n int) FireworksOption {
	return func(c *fireworksConfig) {
		c.shells = max(1, n)
		c.customShells = true
	}
}

// TTE FireworksConfig defaults.
const (
	fwVolumeRatio      = 0.05
	fwLaunchDelayBase  = 45
	fwExplodeDistRatio = 0.2
	fwExplodeDistCap   = 15
	fwApexSpeed        = 0.35
	fwExplodeSpeedMin  = 0.2
	fwExplodeSpeedMax  = 0.4
	fwInputSpeed       = 0.6
	fwBloomDropRows    = 7
	fwRowScale         = 2.0
	fwSymbol           = 'o'
	fwFinalGradSteps   = 12
	fwBloomSteps       = 5
	fwBloomFrames      = fwBloomSteps*2 + 1 // shell -> white -> shell (11 colors)
	fwFallSteps        = 15
	fwFallFrames       = fwFallSteps + 1 // shell -> final (16 colors)
	fwFallFrameDur     = 10
	fwBezierTol        = 1e-4
	fwBezierMaxDepth   = 12
)

var (
	fwDefaultShellColors = [5]tarang.Color{
		tarang.MustHex("#88F7E2"),
		tarang.MustHex("#44D492"),
		tarang.MustHex("#F5EB67"),
		tarang.MustHex("#FFA15C"),
		tarang.MustHex("#FA233E"),
	}
	fwDefaultFinalStops = [3]tarang.Color{
		tarang.MustHex("#8A008A"),
		tarang.MustHex("#00D1FF"),
		tarang.MustHex("#FFFFFF"),
	}
	fwWhite = tarang.RGB(255, 255, 255)
)

type fwCoord struct {
	x, y int
}

type fwPathStage uint8

const (
	fwPathApex fwPathStage = iota
	fwPathExplode
	fwPathInput
	fwPathDone
)

type fwSceneStage uint8

const (
	fwSceneLaunch fwSceneStage = iota
	fwSceneBloom
	fwSceneFall
	fwSceneSettled
)

type fwShellRange struct {
	start int
	end   int
}

type fwGlyph struct {
	// Immutable geometry & colors computed in Init.
	originX    int
	originY    int
	explodeX   int
	explodeY   int
	bloomCtrlX int
	bloomCtrlY int
	bloomX     int
	bloomY     int
	inputCtrlX int
	inputCtrlY int
	targetX    int
	targetY    int

	apexMaxSteps    int
	explodeSeg0Len  float64
	explodeSeg1Len  float64
	explodeTotalLen float64
	explodeMaxSteps int
	inputMaxSteps   int

	shellColor  tarang.Color
	finalColor  tarang.Color
	bloomColors [fwBloomFrames]tarang.Color
	fallColors  [fwFallFrames]tarang.Color

	// Mutable simulation state rewound in Reset.
	visible     bool
	layer       uint8
	cellX       int
	cellY       int
	pathStage   fwPathStage
	pathStep    int
	sceneStage  fwSceneStage
	launchTick  int
	fallFrame   int
	fallTicks   int
	drawScene   fwSceneStage
	drawFrame   int
	drawIsWhite bool
}

// Fireworks launches firework shells from the bottom edge, explodes them into
// circular blooms along curved Bezier arcs, and cascades every glyph into its
// final horizontal-gradient position.
func Fireworks(opts ...FireworksOption) tarang.Effect {
	cfg := fireworksConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &fireworks{
		duration:       cfg.duration,
		gradient:       cfg.gradient,
		customGradient: cfg.customGradient,
		shells:         cfg.shells,
		customShells:   cfg.customShells,
	}
}

type fireworks struct {
	duration       time.Duration
	gradient       tarang.Gradient
	customGradient bool
	shells         int
	customShells   bool

	target     tarang.Target
	seed       uint64
	unstyled   bool
	totalTicks int

	glyphs          []fwGlyph
	shellRanges     []fwShellRange
	active          []int
	circleScratch   []fwCoord
	spectrumScratch []tarang.Color

	rngPCG *rand.PCG
	rng    *rand.Rand

	// Mutable simulation state rewound in Reset.
	shellsLeft   int
	launchDelay  int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init partitions glyphs into firework shells, computes TTE Bezier trajectories
// and color ramps, and runs a dry-run when an explicit duration is configured.
func (f *fireworks) Init(target tarang.Target, seed uint64) {
	f.target = target
	f.seed = seed
	n := len(target.Glyphs)
	if n == 0 || target.Width <= 0 || target.Height <= 0 {
		f.glyphs = f.glyphs[:0]
		f.shellRanges = f.shellRanges[:0]
		f.active = f.active[:0]
		f.totalTicks = 0
		f.Reset()
		return
	}

	f.unstyled = f.customGradient && len(f.gradient.Stops) == 0

	// Build horizontal final gradient spectrum over text bounding box.
	var finalStops []tarang.Color
	if f.customGradient {
		finalStops = f.gradient.Stops
	} else {
		finalStops = fwDefaultFinalStops[:]
	}
	finalSteps := [1]int{fwFinalGradSteps}
	f.spectrumScratch = tteBuildSpectrum(f.spectrumScratch, finalStops, finalSteps[:])

	minX, maxX := target.Glyphs[0].X, target.Glyphs[0].X+int(target.Glyphs[0].Width)-1
	for _, g := range target.Glyphs[1:] {
		if g.X < minX {
			minX = g.X
		}
		if ex := g.X + int(g.Width) - 1; ex > maxX {
			maxX = ex
		}
	}
	spanX := maxX - minX

	if cap(f.glyphs) < n {
		f.glyphs = make([]fwGlyph, n)
	} else {
		f.glyphs = f.glyphs[:n]
	}

	// Partition glyphs into shells (top-to-bottom order; popped LIFO during play).
	f.shellRanges = f.shellRanges[:0]
	if f.customShells {
		numShells := max(1, min(f.shells, n))
		for k := range numShells {
			start := k * n / numShells
			end := (k + 1) * n / numShells
			if end > start {
				f.shellRanges = append(f.shellRanges, fwShellRange{start: start, end: end})
			}
		}
	} else {
		vol := max(1, int(math.RoundToEven(fwVolumeRatio*float64(n))))
		for start := 0; start < n; start += vol {
			end := min(start+vol, n)
			f.shellRanges = append(f.shellRanges, fwShellRange{start: start, end: end})
		}
	}

	w, h := target.Width, target.Height
	bottomY := h - 1
	explodeDist := min(fwExplodeDistCap, max(1, int(math.RoundToEven(float64(w)*fwExplodeDistRatio))))

	initRNG := newRNG(seed)
	var bloomTmp [fwBloomFrames]tarang.Color
	var fallTmp [fwFallFrames]tarang.Color
	bloomStepArr := [1]int{fwBloomSteps}
	fallStepArr := [1]int{fwFallSteps}

	for _, sr := range f.shellRanges {
		originX := initRNG.IntN(w)
		// Default explode_anywhere=false: explode at or above the first glyph's row.
		firstY := target.Glyphs[sr.start].Y
		originY := 0
		if firstY > 0 {
			originY = initRNG.IntN(firstY + 1)
		}

		f.buildCircleCoords(originX, originY, explodeDist)
		shellColor := fwDefaultShellColors[initRNG.IntN(len(fwDefaultShellColors))]

		var bloomPalette [fwBloomFrames]tarang.Color
		if !f.unstyled {
			stops := [3]tarang.Color{shellColor, fwWhite, shellColor}
			ramp := tteBuildSpectrum(bloomTmp[:0], stops[:], bloomStepArr[:])
			copy(bloomPalette[:], ramp)
		}

		apexDist := float64(bottomY-originY) * fwRowScale
		apexMax := int(math.RoundToEven(apexDist / fwApexSpeed))

		for i := sr.start; i < sr.end; i++ {
			g := target.Glyphs[i]
			expCoord := f.circleScratch[initRNG.IntN(len(f.circleScratch))]
			expSpeed := fwExplodeSpeedMin + initRNG.Float64()*(fwExplodeSpeedMax-fwExplodeSpeedMin)

			bloomCtrl := fwExtrapolateAlongRay(
				fwCoord{originX, originY},
				expCoord,
				float64(explodeDist/2),
			)
			bloomWpt := fwCoord{
				x: bloomCtrl.x,
				y: min(bottomY, bloomCtrl.y+fwBloomDropRows),
			}
			inputCtrl := fwCoord{x: bloomWpt.x, y: bottomY}

			seg0 := fwLineLength(fwCoord{originX, originY}, expCoord)
			seg1 := fwQuadBezierLength(expCoord, bloomCtrl, bloomWpt)
			expTotal := seg0 + seg1
			expMax := int(math.RoundToEven(expTotal / expSpeed))

			inputDist := fwQuadBezierLength(bloomWpt, inputCtrl, fwCoord{g.X, g.Y})
			inputMax := int(math.RoundToEven(inputDist / fwInputSpeed))

			fg := &f.glyphs[i]
			*fg = fwGlyph{
				originX:         originX,
				originY:         originY,
				explodeX:        expCoord.x,
				explodeY:        expCoord.y,
				bloomCtrlX:      bloomCtrl.x,
				bloomCtrlY:      bloomCtrl.y,
				bloomX:          bloomWpt.x,
				bloomY:          bloomWpt.y,
				inputCtrlX:      inputCtrl.x,
				inputCtrlY:      inputCtrl.y,
				targetX:         g.X,
				targetY:         g.Y,
				apexMaxSteps:    apexMax,
				explodeSeg0Len:  seg0,
				explodeSeg1Len:  seg1,
				explodeTotalLen: expTotal,
				explodeMaxSteps: expMax,
				inputMaxSteps:   inputMax,
				shellColor:      shellColor,
				bloomColors:     bloomPalette,
			}

			if !f.unstyled {
				frac := 0.0
				if spanX > 0 {
					frac = float64(g.X-minX) / float64(spanX)
				}
				fc := tteSpectrumAt(f.spectrumScratch, frac)
				fg.finalColor = fc
				pair := [2]tarang.Color{shellColor, fc}
				ramp := tteBuildSpectrum(fallTmp[:0], pair[:], fallStepArr[:])
				copy(fg.fallColors[:], ramp)
			}
		}
	}

	if cap(f.active) < n {
		f.active = make([]int, 0, n)
	} else {
		f.active = f.active[:0]
	}

	if f.rng == nil {
		f.rngPCG = rand.NewPCG(0, 0)
		f.rng = rand.New(f.rngPCG)
	}

	f.totalTicks = 0
	if f.duration > 0 {
		f.Reset()
		const maxDryTicks = 30000
		for !f.done && f.tick < maxDryTicks {
			f.advanceTick()
		}
		f.totalTicks = f.tick
	}
	f.Reset()
}

func (f *fireworks) buildCircleCoords(cx, cy, radius int) {
	f.circleScratch = f.circleScratch[:0]
	if radius <= 0 {
		f.circleScratch = append(f.circleScratch, fwCoord{cx, cy})
		return
	}
	a2 := float64(radius * radius)
	b := float64(radius) / fwRowScale
	b2 := b * b
	for dx := -radius; dx <= radius; dx++ {
		xComp := float64(dx*dx) / a2
		rem := 1.0 - xComp
		if rem < 0 {
			rem = 0
		}
		maxY := int(math.Sqrt(b2 * rem))
		for dy := -maxY; dy <= maxY; dy++ {
			f.circleScratch = append(f.circleScratch, fwCoord{cx + dx, cy + dy})
		}
	}
}

// Reset rewinds the fireworks simulation to tick 0 without reallocating.
func (f *fireworks) Reset() {
	if f.rngPCG != nil {
		f.rngPCG.Seed(f.seed^0x517cc1b727220a95, f.seed^0x9e3779b97f4a7c15)
	}
	f.shellsLeft = len(f.shellRanges)
	f.launchDelay = 0
	f.tick = 0
	f.elapsed = 0
	f.drawnInitial = false
	f.done = len(f.glyphs) == 0
	f.active = f.active[:0]

	bottomY := max(0, f.target.Height-1)
	for i := range f.glyphs {
		g := &f.glyphs[i]
		g.visible = false
		g.layer = 2
		g.cellX = g.originX
		g.cellY = bottomY
		g.pathStage = fwPathApex
		g.pathStep = 0
		g.sceneStage = fwSceneLaunch
		g.launchTick = 0
		g.fallFrame = 0
		g.fallTicks = 0
		g.drawScene = fwSceneLaunch
		g.drawFrame = 0
		g.drawIsWhite = false
	}
}

// Step advances the fireworks simulation by dt and draws the current frame.
func (f *fireworks) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(f.glyphs) == 0 {
		if f.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		f.drawnInitial = true
		f.done = true
		return true, true
	}

	if f.done && f.drawnInitial {
		return false, true
	}

	if dt > 0 {
		f.elapsed += dt
	}

	targetTick := tteScaleTargetTick(f.elapsed, f.duration, f.totalTicks)

	if !f.drawnInitial {
		f.advanceTick()
		f.drawnInitial = true
		for f.tick <= targetTick && !f.done {
			f.advanceTick()
		}
		f.render(dst)
		return true, f.done
	}

	if targetTick < f.tick {
		return false, false
	}

	for f.tick <= targetTick && !f.done {
		f.advanceTick()
	}
	f.render(dst)
	return true, f.done
}

func (f *fireworks) advanceTick() {
	f.tick++

	// Launch next shell from the bottom of the stack when delay reaches 0.
	if f.shellsLeft > 0 && f.launchDelay <= 0 {
		f.shellsLeft--
		sr := f.shellRanges[f.shellsLeft]
		for i := sr.start; i < sr.end; i++ {
			f.glyphs[i].visible = true
			f.active = append(f.active, i)
		}
		f.launchDelay = int(float64(fwLaunchDelayBase) * (0.5 + f.rng.Float64()))
	}
	f.launchDelay--

	bottomY := max(0, f.target.Height-1)
	kept := 0
	for _, idx := range f.active {
		g := &f.glyphs[idx]

		// 1. Step active motion path.
		switch g.pathStage {
		case fwPathApex:
			if g.apexMaxSteps <= 0 || g.pathStep >= g.apexMaxSteps {
				g.cellX = g.originX
				g.cellY = g.originY
				g.pathStage = fwPathExplode
				g.pathStep = 0
				g.sceneStage = fwSceneBloom
			} else {
				g.pathStep++
				ratio := float64(g.pathStep) / float64(g.apexMaxSteps)
				factor := fwOutExpo(ratio)
				y := (1.0-factor)*float64(bottomY) + factor*float64(g.originY)
				g.cellX = g.originX
				g.cellY = int(math.RoundToEven(y))
				if g.pathStep >= g.apexMaxSteps {
					g.cellX = g.originX
					g.cellY = g.originY
					g.pathStage = fwPathExplode
					g.pathStep = 0
					g.sceneStage = fwSceneBloom
				}
			}

		case fwPathExplode:
			if g.explodeMaxSteps <= 0 || g.explodeTotalLen == 0 || g.pathStep >= g.explodeMaxSteps {
				g.cellX = g.bloomX
				g.cellY = g.bloomY
				g.pathStage = fwPathInput
				g.pathStep = 0
				g.sceneStage = fwSceneFall
				g.fallFrame = 0
				g.fallTicks = 0
			} else {
				g.pathStep++
				ratio := float64(g.pathStep) / float64(g.explodeMaxSteps)
				dist := fwOutCirc(ratio) * g.explodeTotalLen
				var px, py float64
				if dist <= g.explodeSeg0Len {
					t := 0.0
					if g.explodeSeg0Len > 0 {
						t = dist / g.explodeSeg0Len
					}
					px = (1.0-t)*float64(g.originX) + t*float64(g.explodeX)
					py = (1.0-t)*float64(g.originY) + t*float64(g.explodeY)
				} else {
					t := 0.0
					if g.explodeSeg1Len > 0 {
						t = (dist - g.explodeSeg0Len) / g.explodeSeg1Len
					}
					u := 1.0 - t
					p, q, r := u*u, 2.0*u*t, t*t
					px = p*float64(g.explodeX) + q*float64(g.bloomCtrlX) + r*float64(g.bloomX)
					py = p*float64(g.explodeY) + q*float64(g.bloomCtrlY) + r*float64(g.bloomY)
				}
				g.cellX = int(math.RoundToEven(px))
				g.cellY = int(math.RoundToEven(py))
				if g.pathStep >= g.explodeMaxSteps {
					g.cellX = g.bloomX
					g.cellY = g.bloomY
					g.pathStage = fwPathInput
					g.pathStep = 0
					g.sceneStage = fwSceneFall
					g.fallFrame = 0
					g.fallTicks = 0
				}
			}

		case fwPathInput:
			if g.inputMaxSteps <= 0 || g.pathStep >= g.inputMaxSteps {
				g.cellX = g.targetX
				g.cellY = g.targetY
				g.pathStage = fwPathDone
				g.layer = 0
			} else {
				g.pathStep++
				ratio := float64(g.pathStep) / float64(g.inputMaxSteps)
				t := fwInOutQuart(ratio)
				u := 1.0 - t
				p, q, r := u*u, 2.0*u*t, t*t
				px := p*float64(g.bloomX) + q*float64(g.inputCtrlX) + r*float64(g.targetX)
				py := p*float64(g.bloomY) + q*float64(g.inputCtrlY) + r*float64(g.targetY)
				g.cellX = int(math.RoundToEven(px))
				g.cellY = int(math.RoundToEven(py))
				if g.pathStep >= g.inputMaxSteps {
					g.cellX = g.targetX
					g.cellY = g.targetY
					g.pathStage = fwPathDone
					g.layer = 0
				}
			}

		case fwPathDone:
		}

		// 2. Step active animation scene.
		switch g.sceneStage {
		case fwSceneLaunch:
			g.drawScene = fwSceneLaunch
			g.drawIsWhite = g.launchTick%3 == 2
			g.launchTick++

		case fwSceneBloom:
			g.drawScene = fwSceneBloom
			ratio := 0.0
			if g.pathStage == fwPathExplode && g.explodeMaxSteps > 0 {
				ratio = float64(g.pathStep) / float64(g.explodeMaxSteps)
			}
			ratio = clamp01(ratio)
			fi := int(math.RoundToEven(float64(fwBloomFrames-1) * ratio))
			if fi < 0 {
				fi = 0
			} else if fi >= fwBloomFrames {
				fi = fwBloomFrames - 1
			}
			g.drawFrame = fi

		case fwSceneFall:
			g.drawScene = fwSceneFall
			g.drawFrame = g.fallFrame
			g.fallTicks++
			if g.fallTicks >= fwFallFrameDur {
				g.fallTicks = 0
				g.fallFrame++
				if g.fallFrame >= fwFallFrames {
					g.sceneStage = fwSceneSettled
					g.drawScene = fwSceneSettled
					g.fallFrame = 0
				}
			}

		case fwSceneSettled:
		}

		if g.pathStage != fwPathDone || g.sceneStage != fwSceneSettled {
			f.active[kept] = idx
			kept++
		}
	}
	f.active = f.active[:kept]

	if f.shellsLeft == 0 && len(f.active) == 0 {
		f.done = true
	}
}

func (f *fireworks) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	// Layer 0 first (settled / fading in place), then layer 2 (launching / blooming / falling).
	for pass := range 2 {
		wantLayer := uint8(0)
		if pass == 1 {
			wantLayer = 2
		}
		for i := range f.glyphs {
			fg := &f.glyphs[i]
			if !fg.visible || fg.layer != wantLayer {
				continue
			}
			switch fg.drawScene {
			case fwSceneLaunch:
				var st tarang.Style
				if !f.unstyled {
					if fg.drawIsWhite {
						st.FG = fwWhite
					} else {
						st.FG = fg.shellColor
					}
				}
				dst.SetRune(fg.cellX, fg.cellY, fwSymbol, st)

			case fwSceneBloom:
				var st tarang.Style
				if !f.unstyled {
					st.FG = fg.bloomColors[fg.drawFrame]
				}
				dst.SetGlyph(fg.cellX, fg.cellY, f.target.Glyphs[i], st)

			case fwSceneFall:
				var st tarang.Style
				if !f.unstyled {
					st.FG = fg.fallColors[fg.drawFrame]
				}
				dst.SetGlyph(fg.cellX, fg.cellY, f.target.Glyphs[i], st)

			default:
				var st tarang.Style
				if !f.unstyled {
					st.FG = fg.finalColor
				}
				dst.SetGlyph(fg.cellX, fg.cellY, f.target.Glyphs[i], st)
			}
		}
	}
}

func fwLineLength(a, b fwCoord) float64 {
	return math.Hypot(float64(b.x-a.x), float64(b.y-a.y)*fwRowScale)
}

func fwExtrapolateAlongRay(origin, target fwCoord, offset float64) fwCoord {
	dist := fwLineLength(origin, target)
	if dist == 0 {
		return target
	}
	t := 1.0 + offset/dist
	x := (1.0-t)*float64(origin.x) + t*float64(target.x)
	y := (1.0-t)*float64(origin.y) + t*float64(target.y)
	return fwCoord{
		x: int(math.RoundToEven(x)),
		y: int(math.RoundToEven(y)),
	}
}

func fwQuadBezierLength(a, b, c fwCoord) float64 {
	return fwQuadBezierApprox(
		float64(a.x), float64(a.y)*fwRowScale,
		float64(b.x), float64(b.y)*fwRowScale,
		float64(c.x), float64(c.y)*fwRowScale,
		0,
	)
}

func fwQuadBezierApprox(ax, ay, bx, by, cx, cy float64, depth int) float64 {
	chord := math.Hypot(cx-ax, cy-ay)
	poly := math.Hypot(bx-ax, by-ay) + math.Hypot(cx-bx, cy-by)
	if depth >= fwBezierMaxDepth || poly-chord <= fwBezierTol {
		return (poly + chord) / 2.0
	}
	abx, aby := (ax+bx)/2.0, (ay+by)/2.0
	bcx, bcy := (bx+cx)/2.0, (by+cy)/2.0
	midx, midy := (abx+bcx)/2.0, (aby+bcy)/2.0
	return fwQuadBezierApprox(ax, ay, abx, aby, midx, midy, depth+1) +
		fwQuadBezierApprox(midx, midy, bcx, bcy, cx, cy, depth+1)
}

func fwOutExpo(t float64) float64 {
	if t >= 1 {
		return 1
	}
	return 1.0 - math.Exp2(-10.0*t)
}

func fwOutCirc(t float64) float64 {
	d := t - 1.0
	v := 1.0 - d*d
	if v <= 0 {
		return 0
	}
	return math.Sqrt(v)
}

func fwInOutQuart(t float64) float64 {
	if t < 0.5 {
		t2 := t * t
		return 8.0 * t2 * t2
	}
	u := -2.0*t + 2.0
	u2 := u * u
	return 1.0 - (u2*u2)/2.0
}
