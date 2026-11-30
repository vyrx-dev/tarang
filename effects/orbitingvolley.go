package effects

import (
	"math"
	"sort"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// OrbitingVolleyOption configures an [OrbitingVolley] effect.
type OrbitingVolleyOption func(*orbitingVolleyConfig)

type orbitingVolleyConfig struct {
	duration      time.Duration
	gradient      tarang.Gradient
	launcherColor tarang.Color
}

// WithOrbitingVolleyDuration sets how long the volley takes to assemble.
//
// Non-positive durations are ignored, keeping the 1800ms default.
func WithOrbitingVolleyDuration(d time.Duration) OrbitingVolleyOption {
	return func(c *orbitingVolleyConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithOrbitingVolleyGradient sets the color ramp assembled glyphs settle into.
//
// An empty gradient renders assembled glyphs unstyled.
func WithOrbitingVolleyGradient(g tarang.Gradient) OrbitingVolleyOption {
	return func(c *orbitingVolleyConfig) {
		c.gradient = g
	}
}

// WithOrbitingVolleyLauncherColor sets the color of the orbiting launchers.
func WithOrbitingVolleyLauncherColor(c tarang.Color) OrbitingVolleyOption {
	return func(cfg *orbitingVolleyConfig) {
		cfg.launcherColor = c
	}
}

const orbitingCycles = 1.5

// OrbitingVolley fires glyphs inward from four perimeter launchers in
// center-out radial order until the text is assembled.
func OrbitingVolley(opts ...OrbitingVolleyOption) tarang.Effect {
	cfg := orbitingVolleyConfig{
		duration:      1800 * time.Millisecond,
		gradient:      defaultGradient(),
		launcherColor: tarang.MustHex("#f472b6"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &orbitingVolley{
		duration:      cfg.duration,
		gradient:      cfg.gradient,
		launcherColor: cfg.launcherColor,
	}
}

type orbitingVolley struct {
	duration      time.Duration
	gradient      tarang.Gradient
	launcherColor tarang.Color
	target        tarang.Target
	startX        []int
	startY        []int
	fireAt        []time.Duration
	travel        time.Duration
	elapsed       time.Duration
	done          bool
}

// Init schedules each glyph's launch and its launcher start cell.
func (o *orbitingVolley) Init(target tarang.Target, _ uint64) {
	o.target = target
	n := len(target.Glyphs)
	o.startX = resizeInts(o.startX, n)
	o.startY = resizeInts(o.startY, n)
	o.fireAt = resizeDurations(o.fireAt, n)

	o.travel = max(time.Nanosecond, o.duration*30/100)
	maxDelay := max(time.Duration(0), o.duration-o.travel)

	w, h := target.Width, target.Height
	cx := float64(w-1) / 2
	cy := float64(h-1) / 2

	order := make([]int, n)
	dist := make([]float64, n)
	for i, g := range target.Glyphs {
		order[i] = i
		dx := float64(g.X) - cx
		dy := float64(g.Y) - cy
		dist[i] = dx*dx + dy*dy
	}
	sort.Slice(order, func(a, b int) bool {
		return dist[order[a]] < dist[order[b]]
	})

	denom := float64(max(1, n-1))
	for k, idx := range order {
		o.fireAt[idx] = time.Duration(float64(maxDelay) * float64(k) / denom)
	}
	for i, g := range target.Glyphs {
		edge := orbitingEdge(g, cx, cy, w, h)
		q := 0.0
		if o.duration > 0 {
			q = float64(o.fireAt[i]) / float64(o.duration)
		}
		o.startX[i], o.startY[i] = orbitingLauncherPos(edge, q, w, h)
	}
	o.Reset()
}

// Reset rewinds the volley, keeping the target and schedule.
func (o *orbitingVolley) Reset() {
	o.elapsed = 0
	o.done = false
}

// Step advances the volley by dt and draws the current frame.
func (o *orbitingVolley) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(o.target.Glyphs) == 0 {
		if o.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		o.done = true
		return true, true
	}
	if o.done {
		return false, true
	}

	if dt > 0 {
		o.elapsed += dt
	}
	progress := 1.0
	if o.duration > 0 {
		progress = clamp01(float64(o.elapsed) / float64(o.duration))
	}

	w, h := o.target.Width, o.target.Height
	dst.Clear(tarang.Style{})
	unstyled := len(o.gradient.Stops) == 0

	for i, g := range o.target.Glyphs {
		if o.elapsed < o.fireAt[i] {
			continue
		}
		local := 1.0
		if o.elapsed < o.duration {
			local = clamp01(float64(o.elapsed-o.fireAt[i]) / float64(o.travel))
		}
		t := ease.OutCubic(local)
		x := lerpRound(o.startX[i], g.X, t)
		y := lerpRound(o.startY[i], g.Y, t)

		style := tarang.Style{}
		if !unstyled {
			fc := finalColor(o.gradient, g.X, g.Y, w, h, LeftToRight)
			if o.launcherColor.Set {
				style.FG = o.launcherColor.Lerp(fc, local)
			} else {
				style.FG = fc
			}
		}
		dst.SetGlyph(x, y, g, style)
	}

	if o.elapsed < o.duration {
		for edge := range 4 {
			x, y := orbitingLauncherPos(edge, progress, w, h)
			dst.SetRune(x, y, '◆', tarang.Style{FG: o.launcherColor})
		}
	}

	done := progress >= 1
	o.done = done
	return true, done
}

// orbitingEdge picks the perimeter edge nearest a glyph.
func orbitingEdge(g tarang.Glyph, cx, cy float64, w, h int) int {
	xr := float64(max(1, (w-1)/2))
	yr := float64(max(1, (h-1)/2))
	dx := (float64(g.X) - cx) / xr
	dy := (float64(g.Y) - cy) / yr
	if math.Abs(dx) >= math.Abs(dy) {
		if dx >= 0 {
			return 1
		}
		return 3
	}
	if dy >= 0 {
		return 2
	}
	return 0
}

// orbitingLauncherPos returns an edge launcher's cell at normalized time q.
func orbitingLauncherPos(edge int, q float64, w, h int) (int, int) {
	u := orbitingTriangle(q*orbitingCycles + float64(edge)*0.25)
	switch edge {
	case 0:
		return int(math.Round(u * float64(w-1))), 0
	case 1:
		return w - 1, int(math.Round(u * float64(h-1)))
	case 2:
		return int(math.Round((1 - u) * float64(w-1))), h - 1
	default:
		return 0, int(math.Round((1 - u) * float64(h-1)))
	}
}

// orbitingTriangle folds its input into a bouncing [0, 1] position.
func orbitingTriangle(u float64) float64 {
	u = math.Mod(u, 2)
	if u < 0 {
		u += 2
	}
	if u > 1 {
		return 2 - u
	}
	return u
}
