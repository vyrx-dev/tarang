// Package effects provides ready-to-use text animation effects for tarang.
package effects

import (
	"math/rand/v2"

	"github.com/vyrx-dev/tarang"
)

// Direction selects the axis an effect sweeps along.
type Direction uint8

const (
	// LeftToRight sweeps from the left edge to the right edge.
	LeftToRight Direction = iota
	// RightToLeft sweeps from the right edge to the left edge.
	RightToLeft
	// TopToBottom sweeps from the top edge to the bottom edge.
	TopToBottom
	// BottomToTop sweeps from the bottom edge to the top edge.
	BottomToTop
	// Diagonal sweeps from the top-left corner to the bottom-right corner.
	Diagonal
)

// defaultGradient returns the shared cyan-to-pink accent gradient.
func defaultGradient() tarang.Gradient {
	return tarang.NewGradient(
		tarang.MustHex("#38bdf8"),
		tarang.MustHex("#818cf8"),
		tarang.MustHex("#f472b6"),
	)
}

// dirNorm maps a cell position to a normalized sweep coordinate in [0, 1].
//
//nolint:unused // shared by the effects added in T07-T09.
func dirNorm(x, y, w, h int, dir Direction) float64 {
	switch dir {
	case RightToLeft:
		return 1 - leftToRight(x, w)
	case TopToBottom:
		return clamp01(float64(y) / float64(max(1, h-1)))
	case BottomToTop:
		return 1 - clamp01(float64(y)/float64(max(1, h-1)))
	case Diagonal:
		return clamp01(float64(x+y) / float64(max(1, w+h-2)))
	default:
		return leftToRight(x, w)
	}
}

//nolint:unused // shared by the effects added in T07-T09.
func leftToRight(x, w int) float64 {
	return clamp01(float64(x) / float64(max(1, w-1)))
}

//nolint:unused // shared by the effects added in T07-T09.
func clamp01(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// finalColor returns the gradient color at a cell's sweep position.
//
// A gradient with no stops yields the zero Color so glyphs render unstyled.
//
//nolint:unused // shared by the effects added in T07-T09.
func finalColor(g tarang.Gradient, x, y, w, h int, dir Direction) tarang.Color {
	if len(g.Stops) == 0 {
		return tarang.Color{}
	}
	return g.At(dirNorm(x, y, w, h, dir))
}

// newRNG returns a deterministic PCG source for an effect seed.
//
//nolint:unused // shared by the effects added in T07-T09.
func newRNG(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}
