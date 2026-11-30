// Package effects provides ready-to-use text animation effects for tarang.
package effects

import (
	"math"
	"math/rand/v2"
	"time"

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

func leftToRight(x, w int) float64 {
	return clamp01(float64(x) / float64(max(1, w-1)))
}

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
func finalColor(g tarang.Gradient, x, y, w, h int, dir Direction) tarang.Color {
	if len(g.Stops) == 0 {
		return tarang.Color{}
	}
	return g.At(dirNorm(x, y, w, h, dir))
}

// newRNG returns a deterministic PCG source for an effect seed.
func newRNG(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

// resizeInts resizes an int slice to n, reusing its backing array.
func resizeInts(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// resizeFloats resizes a float64 slice to n, reusing its backing array.
func resizeFloats(s []float64, n int) []float64 {
	if cap(s) < n {
		return make([]float64, n)
	}
	return s[:n]
}

// resizeColors resizes a Color slice to n, reusing its backing array.
func resizeColors(s []tarang.Color, n int) []tarang.Color {
	if cap(s) < n {
		return make([]tarang.Color, n)
	}
	return s[:n]
}

// resizeRunes resizes a rune slice to n, reusing its backing array.
func resizeRunes(s []rune, n int) []rune {
	if cap(s) < n {
		return make([]rune, n)
	}
	return s[:n]
}

// resizeDurations resizes a Duration slice to n, reusing its backing array.
func resizeDurations(s []time.Duration, n int) []time.Duration {
	if cap(s) < n {
		return make([]time.Duration, n)
	}
	return s[:n]
}

// absInt returns the absolute value of v.
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// lerpRound linearly interpolates from to by t and rounds to the nearest int.
func lerpRound(from, to int, t float64) int {
	return int(math.Round(float64(from) + (float64(to)-float64(from))*t))
}

// fadeColor scales c toward black by f, clamped to [0, 1].
func fadeColor(c tarang.Color, f float64) tarang.Color {
	if !c.Set {
		return c
	}
	return tarang.RGB(0, 0, 0).Lerp(c, clamp01(f))
}

// mixHash returns a deterministic 64-bit hash of three integers.
func mixHash(a, b, c int) uint64 {
	h := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xc2b2ae3d27d4eb4f ^ uint64(c)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}
