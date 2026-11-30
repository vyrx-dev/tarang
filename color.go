package tarang

import (
	"math"
	"strconv"
)

// Color is an RGB color with an explicit set flag.
//
// The zero Color is unset and renders as the terminal default. Use [RGB] or
// [Hex] to construct a set color.
type Color struct {
	R, G, B uint8
	Set     bool
}

// RGB returns a set Color from its red, green, and blue channels.
func RGB(r, g, b uint8) Color {
	return Color{R: r, G: g, B: b, Set: true}
}

// Hex parses a color written as six hexadecimal digits with an optional
// leading "#". Any other length, an extra prefix, whitespace, or a non-hex
// digit yields the zero Color and false.
func Hex(s string) (Color, bool) {
	if len(s) == 7 {
		if s[0] != '#' {
			return Color{}, false
		}
		s = s[1:]
	} else if len(s) != 6 {
		return Color{}, false
	}

	var channels [3]uint8
	for i := range channels {
		hi, ok := hexDigit(s[2*i])
		if !ok {
			return Color{}, false
		}
		lo, ok := hexDigit(s[2*i+1])
		if !ok {
			return Color{}, false
		}
		channels[i] = hi<<4 | lo
	}
	return RGB(channels[0], channels[1], channels[2]), true
}

// MustHex parses s like [Hex] and panics when s is not a valid hex color.
func MustHex(s string) Color {
	c, ok := Hex(s)
	if !ok {
		panic("tarang: invalid hex color " + strconv.Quote(s))
	}
	return c
}

func hexDigit(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}

// Lerp interpolates from c to to by t, clamped to [0, 1].
//
// An unset side is treated as opaque black. When both sides are unset the
// result is unset; otherwise the result is always set.
func (c Color) Lerp(to Color, t float64) Color {
	if !c.Set && !to.Set {
		return Color{}
	}
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}

	from := c
	if !from.Set {
		from = Color{}
	}
	dst := to
	if !dst.Set {
		dst = Color{}
	}

	return Color{
		R:   lerpChannel(from.R, dst.R, t),
		G:   lerpChannel(from.G, dst.G, t),
		B:   lerpChannel(from.B, dst.B, t),
		Set: true,
	}
}

func lerpChannel(from, to uint8, t float64) uint8 {
	v := float64(from) + (float64(to)-float64(from))*t
	return uint8(math.Round(v))
}

var ansi256Levels = [6]uint8{0, 95, 135, 175, 215, 255}

// ToANSI256 returns the nearest XTerm 256-color palette index.
//
// The nearest entry of the 6x6x6 color cube and the nearest entry of the
// 24-step grayscale ramp are compared by squared Euclidean distance; the cube
// wins ties. The result is in the range 16..255.
func (c Color) ToANSI256() uint8 {
	ri, rd := nearestLevel(c.R)
	gi, gd := nearestLevel(c.G)
	bi, bd := nearestLevel(c.B)
	cubeDist := rd + gd + bd

	grayIndex, grayDist := 0, 1<<30
	for i := range 24 {
		level := uint8(8 + 10*i)
		dr := int(c.R) - int(level)
		dg := int(c.G) - int(level)
		db := int(c.B) - int(level)
		if d := dr*dr + dg*dg + db*db; d < grayDist {
			grayIndex, grayDist = i, d
		}
	}

	if cubeDist <= grayDist {
		return 16 + 36*ri + 6*gi + bi
	}
	return uint8(232 + grayIndex)
}

func nearestLevel(v uint8) (index uint8, dist int) {
	bestDist := 1 << 30
	for i, level := range ansi256Levels {
		d := int(v) - int(level)
		if d < 0 {
			d = -d
		}
		if d*d < bestDist {
			index, bestDist = uint8(i), d*d
		}
	}
	return index, bestDist
}

var ansi16Palette = [16][3]uint8{
	{0, 0, 0},
	{128, 0, 0},
	{0, 128, 0},
	{128, 128, 0},
	{0, 0, 128},
	{128, 0, 128},
	{0, 128, 128},
	{192, 192, 192},
	{128, 128, 128},
	{255, 0, 0},
	{0, 255, 0},
	{255, 255, 0},
	{0, 0, 255},
	{255, 0, 255},
	{0, 255, 255},
	{255, 255, 255},
}

// ToANSI16 returns the nearest standard 16-color palette index (0..15) by
// squared Euclidean distance. The lowest index wins ties.
func (c Color) ToANSI16() uint8 {
	best, bestDist := 0, 1<<30
	for i, p := range ansi16Palette {
		dr := int(c.R) - int(p[0])
		dg := int(c.G) - int(p[1])
		db := int(c.B) - int(p[2])
		if d := dr*dr + dg*dg + db*db; d < bestDist {
			best, bestDist = i, d
		}
	}
	return uint8(best)
}

// ColorProfile selects how a [Frame] converts colors to SGR sequences.
type ColorProfile uint8

const (
	// ProfileTrueColor emits 24-bit SGR sequences (38;2;r;g;b / 48;2;r;g;b).
	ProfileTrueColor ColorProfile = iota
	// ProfileANSI256 emits 8-bit SGR sequences (38;5;n / 48;5;n).
	ProfileANSI256
	// ProfileANSI16 emits 4-bit SGR sequences (30-37, 90-97 / 40-47, 100-107).
	ProfileANSI16
	// ProfileNone suppresses colors while preserving text attributes.
	ProfileNone
)

// Gradient interpolates between ordered color stops.
type Gradient struct {
	Stops []Color
}

// NewGradient returns a Gradient over stops, copying the slice so later
// mutations of stops do not affect the gradient.
func NewGradient(stops ...Color) Gradient {
	return Gradient{Stops: append([]Color(nil), stops...)}
}

// At returns the color at position t, clamped to [0, 1].
//
// It returns the zero Color for no stops and the only stop for one stop.
func (g Gradient) At(t float64) Color {
	switch len(g.Stops) {
	case 0:
		return Color{}
	case 1:
		return g.Stops[0]
	}

	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}

	pos := t * float64(len(g.Stops)-1)
	i := int(pos)
	if i >= len(g.Stops)-1 {
		return g.Stops[len(g.Stops)-1]
	}
	return g.Stops[i].Lerp(g.Stops[i+1], pos-float64(i))
}
