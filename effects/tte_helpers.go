package effects

import (
	"math"
	"time"

	"github.com/vyrx-dev/tarang"
)

const tteTickRate = 60

// tteLerpChannel interpolates one 8-bit RGB channel using round-half-to-even
// to match Python's Gradient._interpolate_rgb identically across amd64 and
// arm64 (the explicit float64 conversion prevents FMA contraction).
func tteLerpChannel(a, b uint8, f float64) uint8 {
	v := math.RoundToEven(float64(a) + float64((float64(b)-float64(a))*f))
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// tteBuildSpectrum builds a multi-stop linear RGB spectrum into dst.
//
// Each entry in steps specifies the number of transitions for the corresponding
// adjacent stop pair; if steps has fewer entries than transitions, its last
// value is repeated. A single-stop gradient produces a 1-color spectrum.
func tteBuildSpectrum(dst, stops []tarang.Color, steps []int) []tarang.Color {
	dst = dst[:0]
	if len(stops) == 0 {
		return dst
	}
	if len(stops) == 1 {
		return append(dst, stops[0])
	}
	dst = append(dst, stops[0])
	for pair := 0; pair < len(stops)-1; pair++ {
		stepCount := 1
		if len(steps) > 0 {
			if pair < len(steps) {
				stepCount = steps[pair]
			} else {
				stepCount = steps[len(steps)-1]
			}
		}
		if stepCount < 1 {
			stepCount = 1
		}
		a, b := stops[pair], stops[pair+1]
		for i := 1; i < stepCount; i++ {
			f := float64(i) / float64(stepCount)
			dst = append(dst, tarang.RGB(
				tteLerpChannel(a.R, b.R, f),
				tteLerpChannel(a.G, b.G, f),
				tteLerpChannel(a.B, b.B, f),
			))
		}
		dst = append(dst, b)
	}
	return dst
}

// tteSpectrumAt returns the nearest precomputed spectrum color for frac in
// [0, 1] using round-half-to-even ties.
func tteSpectrumAt(spectrum []tarang.Color, frac float64) tarang.Color {
	if len(spectrum) == 0 {
		return tarang.Color{}
	}
	if frac <= 0 {
		return spectrum[0]
	}
	if frac >= 1 {
		return spectrum[len(spectrum)-1]
	}
	idx := int(math.RoundToEven(frac * float64(len(spectrum)-1)))
	if idx < 0 {
		idx = 0
	} else if idx >= len(spectrum) {
		idx = len(spectrum) - 1
	}
	return spectrum[idx]
}

// tteAdjustBrightness scales a color's HSL lightness by brightness, matching
// terminaltexteffects' Animation.adjust_color_brightness.
func tteAdjustBrightness(c tarang.Color, brightness float64) tarang.Color {
	r := float64(c.R) / 255.0
	g := float64(c.G) / 255.0
	b := float64(c.B) / 255.0

	maxVal := max(r, max(g, b))
	minVal := min(r, min(g, b))
	lightness := (maxVal + minVal) / 2.0

	var hue, sat float64
	if maxVal != minVal {
		diff := maxVal - minVal
		if lightness > 0.5 {
			sat = diff / (2.0 - maxVal - minVal)
		} else {
			sat = diff / (maxVal + minVal)
		}
		switch maxVal {
		case r:
			hue = (g - b) / diff
			if g < b {
				hue += 6.0
			}
		case g:
			hue = (b-r)/diff + 2.0
		default:
			hue = (r-g)/diff + 4.0
		}
		hue /= 6.0
	}

	lightness *= brightness
	if lightness < 0 {
		lightness = 0
	} else if lightness > 1 {
		lightness = 1
	}

	var outR, outG, outB float64
	if sat == 0 {
		outR, outG, outB = lightness, lightness, lightness
	} else {
		var intensity float64
		if lightness < 0.5 {
			intensity = lightness * (1.0 + sat)
		} else {
			intensity = lightness + sat - float64(lightness*sat)
		}
		scaled := float64(2.0*lightness) - intensity
		outR = tteHueToRGB(scaled, intensity, hue+1.0/3.0)
		outG = tteHueToRGB(scaled, intensity, hue)
		outB = tteHueToRGB(scaled, intensity, hue-1.0/3.0)
	}

	return tarang.RGB(
		tteRoundByte(outR*255.0),
		tteRoundByte(outG*255.0),
		tteRoundByte(outB*255.0),
	)
}

func tteHueToRGB(p, q, t float64) float64 {
	if t < 0 {
		t += 1.0
	}
	if t > 1 {
		t -= 1.0
	}
	if t < 1.0/6.0 {
		return p + float64((q-p)*6.0*t)
	}
	if t < 0.5 {
		return q
	}
	if t < 2.0/3.0 {
		return p + float64((q-p)*(2.0/3.0-t)*6.0)
	}
	return p
}

func tteRoundByte(v float64) uint8 {
	r := math.RoundToEven(v)
	if r < 0 {
		return 0
	}
	if r > 255 {
		return 255
	}
	return uint8(r)
}

// tteScaleTargetTick converts elapsed time into a 0-based target tick index.
// When duration > 0 and totalTicks > 0, the animation is scaled so that it
// completes exactly when elapsed >= duration. Otherwise it runs at native
// 60 FPS tick speed.
func tteScaleTargetTick(elapsed, duration time.Duration, totalTicks int) int {
	if duration > 0 && totalTicks > 0 {
		lastTick := totalTicks - 1
		if elapsed >= duration {
			return lastTick
		}
		ratio := float64(elapsed) / float64(duration)
		target := int(math.Floor(ratio * float64(lastTick)))
		if target >= lastTick {
			target = lastTick - 1
		}
		if target < 0 {
			target = 0
		}
		return target
	}
	return int((elapsed * tteTickRate) / time.Second)
}
