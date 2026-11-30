package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

// VHSTapeOption configures a [VHSTape] effect.
type VHSTapeOption func(*vhsTapeConfig)

type vhsTapeConfig struct {
	duration    time.Duration
	gradient    tarang.Gradient
	glitchColor tarang.Color
}

// WithVHSTapeDuration sets how long the VHS playback takes.
//
// Non-positive durations are ignored, keeping the 1600ms default.
func WithVHSTapeDuration(d time.Duration) VHSTapeOption {
	return func(c *vhsTapeConfig) {
		if d > 0 {
			c.duration = d
		}
	}
}

// WithVHSTapeGradient sets the color ramp applied to settled glyphs.
//
// An empty gradient renders settled glyphs unstyled.
func WithVHSTapeGradient(g tarang.Gradient) VHSTapeOption {
	return func(c *vhsTapeConfig) {
		c.gradient = g
	}
}

// WithVHSTapeGlitchColor sets the red side of the chromatic glitch tint.
func WithVHSTapeGlitchColor(c tarang.Color) VHSTapeOption {
	return func(cfg *vhsTapeConfig) {
		cfg.glitchColor = c
	}
}

// VHSTape plays text back like an old tape, with tracking glitches and snow.
//
// Glitch intensity fades over the final quarter so the text locks in clean.
func VHSTape(opts ...VHSTapeOption) tarang.Effect {
	cfg := vhsTapeConfig{
		duration:    1600 * time.Millisecond,
		gradient:    defaultGradient(),
		glitchColor: tarang.MustHex("#ff3366"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &vhsTape{
		duration:    cfg.duration,
		gradient:    cfg.gradient,
		glitchColor: cfg.glitchColor,
	}
}

type vhsTape struct {
	duration    time.Duration
	gradient    tarang.Gradient
	glitchColor tarang.Color
	target      tarang.Target
	colors      []tarang.Color
	seed        uint64
	elapsed     time.Duration
	cleared     bool
}

const (
	vhsFrameStep  = 16 * time.Millisecond
	vhsSnowPeriod = 700 * time.Millisecond
	vhsSnowBurst  = 90 * time.Millisecond
)

var vhsSnowSymbols = [4]rune{'░', '▒', '▓', '#'}

var vhsCyan = tarang.RGB(0, 255, 255)

// Init prepares the effect for target and rewinds the playback.
func (v *vhsTape) Init(target tarang.Target, seed uint64) {
	v.target = target
	v.seed = seed
	v.colors = resizeColors(v.colors, len(target.Glyphs))
	for i, g := range target.Glyphs {
		v.colors[i] = finalColor(v.gradient, g.X, g.Y, target.Width, target.Height, LeftToRight)
	}
	v.Reset()
}

// Reset rewinds the playback, keeping the target and options.
func (v *vhsTape) Reset() {
	v.elapsed = 0
	v.cleared = false
}

// Step advances the playback by dt and draws the current frame.
func (v *vhsTape) Step(dt time.Duration, dst *tarang.Frame) (bool, bool) {
	if len(v.target.Glyphs) == 0 {
		if v.cleared {
			return false, true
		}
		dst.Clear(tarang.Style{})
		v.cleared = true
		return true, true
	}

	if dt > 0 {
		v.elapsed += dt
	}
	done := v.elapsed >= v.duration
	dst.Clear(tarang.Style{})

	if done {
		v.drawFinal(dst)
		return true, true
	}

	progress := clamp01(float64(v.elapsed) / float64(v.duration))
	intensity := 1.0
	if progress > 0.75 {
		intensity = clamp01((1 - progress) / 0.25)
	}
	frame := int(v.elapsed / vhsFrameStep)
	unstyled := len(v.gradient.Stops) == 0
	snow := intensity > 0.2 && (v.elapsed+300*time.Millisecond)%vhsSnowPeriod < vhsSnowBurst

	for i, g := range v.target.Glyphs {
		style := tarang.Style{}
		if !unstyled {
			style.FG = v.colors[i]
		}
		offset := 0
		glitched := intensity > 0 && (g.Y*7+frame)%10 < int(intensity*4)
		if glitched {
			offset = int(math.Round(float64(int(vhsNoise(v.seed, g.Y, frame/2)%5)-2) * intensity))
		}
		if glitched && !unstyled {
			if v.glitchColor.Set {
				dst.SetGlyph(g.X-1+offset, g.Y, g, tarang.Style{FG: v.glitchColor})
			}
			dst.SetGlyph(g.X+1+offset, g.Y, g, tarang.Style{FG: vhsCyan})
		}
		dst.SetGlyph(g.X+offset, g.Y, g, style)
	}
	if snow {
		v.drawSnow(dst, frame, intensity, unstyled)
	}
	return true, false
}

func (v *vhsTape) drawFinal(dst *tarang.Frame) {
	for i, g := range v.target.Glyphs {
		style := tarang.Style{}
		if len(v.gradient.Stops) > 0 {
			style.FG = v.colors[i]
		}
		dst.SetGlyph(g.X, g.Y, g, style)
	}
}

func (v *vhsTape) drawSnow(dst *tarang.Frame, frame int, intensity float64, unstyled bool) {
	style := tarang.Style{}
	if !unstyled && v.glitchColor.Set {
		style.FG = v.glitchColor
	}
	limit := max(1, int(intensity*22))
	for y := range v.target.Height {
		for x := range v.target.Width {
			n := vhsNoise(v.seed^0x5bd1e995, x+frame*7, y)
			if int(n%100) >= limit {
				continue
			}
			dst.SetRune(x, y, vhsSnowSymbols[(n>>8)%uint64(len(vhsSnowSymbols))], style)
		}
	}
}

func vhsNoise(seed uint64, a, b int) uint64 {
	h := seed + uint64(a)*0x9e3779b97f4a7c15 + uint64(b)*0xbf58476d1ce4e5b9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}
