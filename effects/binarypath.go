package effects

import (
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/ease"
)

// BinaryPathOption configures a [BinaryPath] effect.
type BinaryPathOption func(*binaryPathConfig)

type binaryPathConfig struct {
	duration time.Duration
	gradient tarang.Gradient
	bitColor tarang.Color
}

// WithBinaryPathDuration sets how long glyphs take to travel their paths.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithBinaryPathDuration(d time.Duration) BinaryPathOption {
	return func(c *binaryPathConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithBinaryPathGradient sets the color ramp arrived glyphs settle into.
//
// An empty gradient renders arrived glyphs unstyled.
func WithBinaryPathGradient(g tarang.Gradient) BinaryPathOption {
	return func(c *binaryPathConfig) {
		c.gradient = g
	}
}

// WithBinaryPathBitColor sets the color of the traveling 0/1 bit streams.
func WithBinaryPathBitColor(c tarang.Color) BinaryPathOption {
	return func(cfg *binaryPathConfig) {
		cfg.bitColor = c
	}
}

const (
	binaryMargin    = 2
	binaryTrail     = 5
	binaryFlash     = 120 * time.Millisecond
	binaryFrameStep = 50 * time.Millisecond
)

// BinaryPath sends streams of 0/1 bits along L-shaped Manhattan paths from
// outside the canvas into each glyph, which then flashes and settles.
func BinaryPath(opts ...BinaryPathOption) tarang.Effect {
	cfg := binaryPathConfig{
		duration: 1600 * time.Millisecond,
		gradient: defaultGradient(),
		bitColor: tarang.MustHex("#38bdf8"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &binaryPath{
		duration: cfg.duration,
		gradient: cfg.gradient,
		bitColor: cfg.bitColor,
	}
}

type binaryPath struct {
	duration time.Duration
	gradient tarang.Gradient
	bitColor tarang.Color
	target   tarang.Target
	startX   []int
	startY   []int
	elbowX   []int
	elbowY   []int
	seg1     []float64
	seg2     []float64
	total    []float64
	delay    []time.Duration
	travel   time.Duration
	elapsed  time.Duration
	done     bool
}

// Init lays out each glyph's entry path and stagger from seed.
func (b *binaryPath) Init(target tarang.Target, seed uint64) {
	b.target = target
	n := len(target.Glyphs)
	b.startX = resizeInts(b.startX, n)
	b.startY = resizeInts(b.startY, n)
	b.elbowX = resizeInts(b.elbowX, n)
	b.elbowY = resizeInts(b.elbowY, n)
	b.seg1 = resizeFloats(b.seg1, n)
	b.seg2 = resizeFloats(b.seg2, n)
	b.total = resizeFloats(b.total, n)
	b.delay = resizeDurations(b.delay, n)

	b.travel = max(time.Nanosecond, b.duration*55/100)
	maxDelay := max(time.Duration(0), b.duration-b.travel)
	rng := newRNG(seed)
	w, h := target.Width, target.Height

	for i, g := range target.Glyphs {
		var sx, sy, ex, ey int
		switch rng.IntN(4) {
		case 0: // from the left edge
			dy := 1 + rng.IntN(3)
			if rng.IntN(2) == 0 {
				dy = -dy
			}
			sx, sy, ex, ey = -binaryMargin, g.Y+dy, g.X, g.Y+dy
		case 1: // from the right edge
			dy := 1 + rng.IntN(3)
			if rng.IntN(2) == 0 {
				dy = -dy
			}
			sx, sy, ex, ey = w-1+binaryMargin, g.Y+dy, g.X, g.Y+dy
		case 2: // from the top edge
			dx := 1 + rng.IntN(3)
			if rng.IntN(2) == 0 {
				dx = -dx
			}
			sx, sy, ex, ey = g.X+dx, -binaryMargin, g.X+dx, g.Y
		default: // from the bottom edge
			dx := 1 + rng.IntN(3)
			if rng.IntN(2) == 0 {
				dx = -dx
			}
			sx, sy, ex, ey = g.X+dx, h-1+binaryMargin, g.X+dx, g.Y
		}

		b.startX[i], b.startY[i] = sx, sy
		b.elbowX[i], b.elbowY[i] = ex, ey
		b.seg1[i] = float64(absInt(ex-sx) + absInt(ey-sy))
		b.seg2[i] = float64(absInt(g.X-ex) + absInt(g.Y-ey))
		b.total[i] = max(1, b.seg1[i]+b.seg2[i])
		b.delay[i] = time.Duration(rng.Int64N(int64(maxDelay) + 1))
	}
	b.Reset()
}

// Reset rewinds the streams, keeping the target and paths.
func (b *binaryPath) Reset() {
	b.elapsed = 0
	b.done = false
}

// Step advances the streams by dt and draws the current frame.
func (b *binaryPath) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(b.target.Glyphs) == 0 {
		if b.done {
			return false, true
		}
		dst.Clear(tarang.Style{})
		b.done = true
		return true, true
	}
	if b.done {
		return false, true
	}

	if dt > 0 {
		b.elapsed += dt
	}
	done := b.elapsed >= b.duration

	w, h := b.target.Width, b.target.Height
	dst.Clear(tarang.Style{})
	frame := int(b.elapsed / binaryFrameStep)
	unstyled := len(b.gradient.Stops) == 0

	for i, g := range b.target.Glyphs {
		if b.elapsed < b.delay[i] {
			continue
		}
		arrive := b.delay[i] + b.travel
		if b.elapsed >= arrive {
			style := tarang.Style{
				FG: finalColor(b.gradient, g.X, g.Y, w, h, LeftToRight),
			}
			if !unstyled && b.bitColor.Set {
				flash := 1.0
				if !done {
					flash = clamp01(float64(b.elapsed-arrive) / float64(binaryFlash))
				}
				if flash < 1 {
					style.FG = b.bitColor.Lerp(style.FG, flash)
				}
			}
			dst.SetGlyph(g.X, g.Y, g, style)
			continue
		}
		local := clamp01(float64(b.elapsed-b.delay[i]) / float64(b.travel))
		b.drawTrail(dst, i, g, ease.OutCubic(local), frame)
	}

	b.done = done
	return true, done
}

// drawTrail paints the bits behind a glyph's traveling head.
func (b *binaryPath) drawTrail(dst *tarang.Frame, i int, g tarang.Glyph, t float64, frame int) {
	total := b.total[i]
	for d := range binaryTrail {
		at := t - float64(d)/total
		if at < 0 {
			break
		}
		x, y := b.point(i, g, at)
		sym := '0'
		if mixHash(i+int(g.Rune), d, frame)&1 == 1 {
			sym = '1'
		}
		style := tarang.Style{FG: fadeColor(b.bitColor, 1-float64(d)/float64(binaryTrail))}
		dst.SetRune(x, y, sym, style)
	}
}

// point returns the integer cell at normalized position t along glyph i's path.
func (b *binaryPath) point(i int, g tarang.Glyph, t float64) (int, int) {
	pos := t * b.total[i]
	if pos <= b.seg1[i] {
		u := 0.0
		if b.seg1[i] > 0 {
			u = pos / b.seg1[i]
		}
		return lerpRound(b.startX[i], b.elbowX[i], u), lerpRound(b.startY[i], b.elbowY[i], u)
	}
	u := 1.0
	if b.seg2[i] > 0 {
		u = (pos - b.seg1[i]) / b.seg2[i]
	}
	return lerpRound(b.elbowX[i], g.X, u), lerpRound(b.elbowY[i], g.Y, u)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
