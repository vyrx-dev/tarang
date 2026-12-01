package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// UnstableOption configures an [Unstable] effect.
type UnstableOption func(*unstableConfig)

type unstableConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	custom   bool
}

// WithUnstableDuration scales the three phases to finish in d.
//
// Non-positive durations are ignored, keeping terminaltexteffects' native
// 60 FPS timing.
func WithUnstableDuration(d time.Duration) UnstableOption {
	return func(c *unstableConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithUnstableGradient sets the color ramp the glyphs cool into.
//
// An empty gradient renders the glyphs unstyled.
func WithUnstableGradient(g tarang.Gradient) UnstableOption {
	return func(c *unstableConfig) {
		c.gradient = g
		c.custom = true
	}
}

// WithUnstableColor sets the hot color glyphs heat toward before exploding.
//
// An unset color keeps every phase on the final gradient.
func WithUnstableColor(c tarang.Color) UnstableOption {
	return func(cfg *unstableConfig) {
		cfg.color = c
	}
}

// TTE UnstableConfig defaults.
const (
	unstableGradientSteps = 12
	unstableRumbleFrames  = 150
	unstableRumbleJitter  = 30
	unstableRumbleDelay   = 18
	unstableHoldFrames    = 30
	unstableSceneFrames   = unstableGradientSteps + 1
	unstableRumbleTicks   = 10
	unstableFinalTicks    = 3
	unstableSceneTicks    = unstableSceneFrames * unstableFinalTicks
)

var unstableDefaultStops = [3]tarang.Color{
	tarang.MustHex("#8A008A"),
	tarang.MustHex("#00D1FF"),
	tarang.MustHex("#FFFFFF"),
}

// Unstable jitters glyphs around a shuffled copy of their own cells, explodes
// them to the canvas edge, then pulls them back into their target cells.
//
// The starting permutation, edge targets, and rumble offsets replay
// terminaltexteffects' seeded Mersenne Twister stream, so a seeded Tarang run
// matches TTE tick for tick.
func Unstable(opts ...UnstableOption) tarang.Effect {
	cfg := unstableConfig{
		gradient: tarang.NewGradient(unstableDefaultStops[0], unstableDefaultStops[1], unstableDefaultStops[2]),
		color:    tarang.MustHex("#ff9200"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	unstyled := cfg.custom && len(cfg.gradient.Stops) == 0
	return &unstable{
		duration: cfg.duration,
		gradient: cfg.gradient,
		color:    cfg.color,
		unstyled: unstyled,
	}
}

type unstable struct {
	duration time.Duration
	gradient tarang.Gradient
	color    tarang.Color
	unstyled bool
	target   tarang.Target

	width, height int

	targetCol   []int32
	targetRow   []int32
	jumbleCol   []int32
	jumbleRow   []int32
	blastCol    []int32
	blastRow    []int32
	blastStep   []int32
	homeStep    []int32
	blastArrive []int32
	homeArrive  []int32
	blastPosX   []float64
	blastPosY   []float64
	final       []tarang.Color
	blastTint   []tarang.Color

	jitterX []int8
	jitterY []int8

	spectrum  []tarang.Color
	remaining []int

	rumbleEnd int
	blastEnd  int
	holdEnd   int

	totalTick    int
	tick         int
	elapsed      time.Duration
	drawnInitial bool
	done         bool
}

// Init replays terminaltexteffects' jumbled spawn, edge assignments, and rumble
// offsets, then dry-runs the timeline so an explicit duration maps its last
// frame.
func (u *unstable) Init(target tarang.Target, seed uint64) {
	u.target = target
	u.width, u.height = target.Width, target.Height
	u.totalTick = 0

	n := len(target.Glyphs)
	if n == 0 || u.width <= 0 || u.height <= 0 {
		u.Reset()
		return
	}

	u.targetCol = resizeInt32s(u.targetCol, n)
	u.targetRow = resizeInt32s(u.targetRow, n)
	u.jumbleCol = resizeInt32s(u.jumbleCol, n)
	u.jumbleRow = resizeInt32s(u.jumbleRow, n)
	u.blastCol = resizeInt32s(u.blastCol, n)
	u.blastRow = resizeInt32s(u.blastRow, n)
	u.blastStep = resizeInt32s(u.blastStep, n)
	u.homeStep = resizeInt32s(u.homeStep, n)
	u.blastArrive = resizeInt32s(u.blastArrive, n)
	u.homeArrive = resizeInt32s(u.homeArrive, n)
	u.blastPosX = resizeFloats(u.blastPosX, n)
	u.blastPosY = resizeFloats(u.blastPosY, n)
	u.final = resizeColors(u.final, n)
	u.blastTint = resizeColors(u.blastTint, n)

	u.buildColors()

	rng := newTTEPythonRand(seed)
	if cap(u.remaining) < n {
		u.remaining = make([]int, 0, n)
	}
	remaining := u.remaining[:0]
	for i, g := range target.Glyphs {
		u.targetCol[i] = int32(g.X + 1)
		u.targetRow[i] = int32(u.height - g.Y)
		remaining = append(remaining, i)
	}

	blastFrames := 1
	homeFrames := unstableSceneTicks
	w, h := u.width, u.height
	for i := range target.Glyphs {
		pos := rng.below(4)
		var col, row int
		switch pos {
		case 0:
			col, row = 1, 1+rng.below(h)
		case 1:
			col, row = w, 1+rng.below(h)
		case 2:
			col, row = 1+rng.below(w), 1
		default:
			col, row = 1+rng.below(w), h
		}
		j := rng.below(len(remaining))
		source := remaining[j]
		remaining = append(remaining[:j], remaining[j+1:]...)

		u.jumbleCol[i] = u.targetCol[source]
		u.jumbleRow[i] = u.targetRow[source]
		u.blastCol[i] = int32(col)
		u.blastRow[i] = int32(row)

		jumbleX := float64(u.jumbleCol[i])
		jumbleY := float64(u.jumbleRow[i])
		blastX, blastY := float64(col), float64(row)
		blast := int(math.RoundToEven(tteHypot(blastX-jumbleX, (blastY-jumbleY)*2)))
		blastArrive := unstableArrival(jumbleX, jumbleY, blastX, blastY, blast)
		originX, originY := unstableStepPoint(jumbleX, jumbleY, blastX, blastY, blastArrive, blast)

		homeX, homeY := float64(u.targetCol[i]), float64(u.targetRow[i])
		home := int(math.RoundToEven(tteHypot(homeX-originX, (homeY-originY)*2)))
		homeArrive := unstableArrival(originX, originY, homeX, homeY, home)

		blastFrames = max(blastFrames, blastArrive)
		homeFrames = max(homeFrames, max(homeArrive, unstableSceneTicks))
		u.blastStep[i] = int32(blast)
		u.homeStep[i] = int32(home)
		u.blastArrive[i] = int32(blastArrive)
		u.homeArrive[i] = int32(homeArrive)
		u.blastPosX[i] = originX
		u.blastPosY[i] = originY
	}

	u.remaining = remaining

	u.rumbleEnd = unstableRumbleFrames
	u.blastEnd = u.rumbleEnd + blastFrames
	u.holdEnd = u.blastEnd + unstableHoldFrames
	u.totalTick = u.holdEnd + homeFrames

	u.buildJitter(&rng)
	u.Reset()
}

// buildColors resolves each glyph's final gradient color and the hot color its
// rumble scene ends on.
func (u *unstable) buildColors() {
	stops := u.gradient.Stops
	u.spectrum = tteBuildSpectrum(u.spectrum[:0], stops, []int{unstableGradientSteps})

	minY, maxY := 0, 0
	if len(u.target.Glyphs) > 0 {
		minY, maxY = u.target.Glyphs[0].Y, u.target.Glyphs[0].Y
		for _, g := range u.target.Glyphs[1:] {
			minY = min(minY, g.Y)
			maxY = max(maxY, g.Y)
		}
	}
	for i, g := range u.target.Glyphs {
		if u.unstyled {
			u.final[i] = tarang.Color{}
			u.blastTint[i] = tarang.Color{}
			continue
		}
		frac := 0.0
		if span := maxY - minY; span > 0 {
			frac = float64(maxY-g.Y) / float64(span)
		}
		u.final[i] = tteSpectrumAt(u.spectrum, frac)
		u.blastTint[i] = u.final[i]
		if u.color.Set {
			u.blastTint[i] = u.color
		}
	}
}

// buildJitter replays terminaltexteffects' rumble displacement cadence.
func (u *unstable) buildJitter(rng *ttePythonRand) {
	u.jitterX = resizeInt8s(u.jitterX, unstableRumbleFrames)
	u.jitterY = resizeInt8s(u.jitterY, unstableRumbleFrames)
	delay := unstableRumbleDelay
	for step := range unstableRumbleFrames {
		if step > unstableRumbleJitter && step%delay == 0 {
			u.jitterY[step] = int8(rng.below(3) - 1)
			u.jitterX[step] = int8(rng.below(3) - 1)
			delay = max(delay-1, 1)
		}
	}
}

// Reset rewinds the timeline, keeping the precomputed choreography.
func (u *unstable) Reset() {
	u.tick = 0
	u.elapsed = 0
	u.drawnInitial = false
	u.done = len(u.target.Glyphs) == 0
}

// Step advances the timeline by dt and draws the current frame.
func (u *unstable) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(u.target.Glyphs) == 0 {
		if u.drawnInitial {
			return false, true
		}
		dst.Clear(tarang.Style{})
		u.drawnInitial = true
		u.done = true
		return true, true
	}
	if u.done && u.drawnInitial {
		return false, true
	}
	if dt > 0 {
		u.elapsed += dt
	}

	if u.duration > 0 && u.totalTick <= 1 {
		changed := false
		if !u.drawnInitial {
			u.drawnInitial = true
			u.tick = 1
			changed = true
		}
		if u.elapsed >= u.duration {
			u.done = true
			u.render(dst)
			return changed, true
		}
		if changed {
			u.render(dst)
		}
		return changed, false
	}

	target := min(u.targetTick(), u.totalTick)
	if u.drawnInitial && target <= u.tick {
		return false, false
	}
	u.drawnInitial = true
	u.tick = target
	u.done = u.tick >= u.totalTick
	u.render(dst)
	return true, u.done
}

// targetTick maps elapsed time to the 1-based frame index.
func (u *unstable) targetTick() int {
	if u.duration > 0 {
		return tteScaleTargetTick(u.elapsed, u.duration, u.totalTick) + 1
	}
	return tteScaleTargetTick(u.elapsed+time.Second/(2*tteTickRate), 0, 0) + 1
}

// render paints every glyph for the current frame.
func (u *unstable) render(dst *tarang.Frame) {
	dst.Clear(tarang.Style{})
	switch {
	case u.tick <= u.rumbleEnd:
		u.renderRumble(dst, u.tick)
	case u.tick <= u.blastEnd:
		u.renderBlast(dst, u.tick-u.rumbleEnd)
	case u.tick <= u.holdEnd:
		u.renderHold(dst)
	default:
		u.renderHome(dst, u.tick-u.holdEnd)
	}
}

// renderRumble draws the shuffled glyphs while their colors heat toward the hot
// color.
func (u *unstable) renderRumble(dst *tarang.Frame, step int) {
	idx := min((step-1)/unstableRumbleTicks, unstableSceneFrames-1)
	dx := int(u.jitterX[step-1])
	dy := int(u.jitterY[step-1])
	for i, g := range u.target.Glyphs {
		style := tarang.Style{}
		if !u.unstyled {
			if u.color.Set {
				style.FG = tteLerpColor(u.final[i], u.color, float64(idx)/unstableGradientSteps)
			} else {
				style.FG = u.final[i]
			}
		}
		x := int(u.jumbleCol[i]) - 1 + dx
		y := u.height - int(u.jumbleRow[i]) - dy
		dst.SetGlyph(x, y, g, style)
	}
}

// renderBlast draws glyphs flying from their jumbled cells to the canvas edge.
func (u *unstable) renderBlast(dst *tarang.Frame, step int) {
	for i, g := range u.target.Glyphs {
		style := tarang.Style{}
		if !u.unstyled {
			style.FG = u.blastTint[i]
		}
		col, row := u.blastCell(i, step)
		dst.SetGlyph(col-1, u.height-row, g, style)
	}
}

// renderHold draws every glyph parked on the canvas edge.
func (u *unstable) renderHold(dst *tarang.Frame) {
	for i, g := range u.target.Glyphs {
		style := tarang.Style{}
		if !u.unstyled {
			style.FG = u.blastTint[i]
		}
		dst.SetGlyph(int(u.blastCol[i])-1, u.height-int(u.blastRow[i]), g, style)
	}
}

// renderHome draws the reassembly easing back into the input cells while the
// final scene cools the colors down.
func (u *unstable) renderHome(dst *tarang.Frame, step int) {
	idx := min((step-1)/unstableFinalTicks, unstableSceneFrames-1)
	for i, g := range u.target.Glyphs {
		style := tarang.Style{}
		if !u.unstyled {
			if u.color.Set {
				style.FG = tteLerpColor(u.color, u.final[i], float64(idx)/unstableGradientSteps)
			} else {
				style.FG = u.final[i]
			}
		}
		col, row := u.homeCell(i, step)
		dst.SetGlyph(col-1, u.height-row, g, style)
	}
}

// blastCell returns a glyph's cell during the explosion.
func (u *unstable) blastCell(i, step int) (int, int) {
	if step >= int(u.blastArrive[i]) {
		return int(u.blastCol[i]), int(u.blastRow[i])
	}
	x, y := unstableStepPoint(
		float64(u.jumbleCol[i]), float64(u.jumbleRow[i]),
		float64(u.blastCol[i]), float64(u.blastRow[i]),
		step, int(u.blastStep[i]),
	)
	return int(math.RoundToEven(x)), int(math.RoundToEven(y))
}

// homeCell returns a glyph's cell during the reassembly.
func (u *unstable) homeCell(i, step int) (int, int) {
	if step >= int(u.homeArrive[i]) {
		return int(u.targetCol[i]), int(u.targetRow[i])
	}
	x, y := unstableStepPoint(
		u.blastPosX[i], u.blastPosY[i],
		float64(u.targetCol[i]), float64(u.targetRow[i]),
		step, int(u.homeStep[i]),
	)
	return int(math.RoundToEven(x)), int(math.RoundToEven(y))
}

// unstableArrival returns the first step whose rounded cell is the path's end.
//
// terminaltexteffects drops a character from its active set as soon as its
// rounded cell equals the waypoint, which happens before the final eased step.
func unstableArrival(startX, startY, stopX, stopY float64, steps int) int {
	if steps <= 1 {
		return 1
	}
	stopCol, stopRow := int(math.RoundToEven(stopX)), int(math.RoundToEven(stopY))
	for step := 1; step < steps; step++ {
		x, y := unstableStepPoint(startX, startY, stopX, stopY, step, steps)
		if int(math.RoundToEven(x)) == stopCol && int(math.RoundToEven(y)) == stopRow {
			return step
		}
	}
	return steps
}

// unstableStepPoint interpolates one path step the way terminaltexteffects does.
func unstableStepPoint(startX, startY, stopX, stopY float64, step, steps int) (float64, float64) {
	dist := tteHypot(stopX-startX, (stopY-startY)*2)
	if steps < 1 || dist == 0 {
		return stopX, stopY
	}
	factor := unstableOutExpo(float64(step) / float64(steps))
	t := (factor * dist) / dist
	inv := 1 - t
	x := float64(inv*startX) + float64(t*stopX)
	y := float64(inv*startY) + float64(t*stopY)
	return x, y
}

// unstableOutExpo mirrors terminaltexteffects' out_expo easing.
func unstableOutExpo(t float64) float64 {
	if t >= 1 {
		return 1
	}
	if t <= 0 {
		return 0
	}
	return 1 - math.Pow(2, -10*t)
}
