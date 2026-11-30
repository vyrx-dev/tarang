// Package ease provides standard easing curves for Tarang effects.
//
// Every function clamps its input to [0, 1] and reports 0 at the start and 1
// at the end, so effects can sample progress without guarding bounds.
package ease

import "math"

// Func maps linear progress in [0, 1] to eased progress.
type Func func(t float64) float64

func clamp(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// Linear returns t unchanged.
func Linear(t float64) float64 {
	return clamp(t)
}

// InQuad accelerates from zero velocity.
func InQuad(t float64) float64 {
	t = clamp(t)
	return t * t
}

// OutQuad decelerates to zero velocity.
func OutQuad(t float64) float64 {
	t = clamp(t)
	return 1 - (1-t)*(1-t)
}

// InOutQuad accelerates then decelerates.
func InOutQuad(t float64) float64 {
	t = clamp(t)
	if t < 0.5 {
		return 2 * t * t
	}
	u := -2*t + 2
	return 1 - u*u/2
}

// InCubic accelerates sharply from zero velocity.
func InCubic(t float64) float64 {
	t = clamp(t)
	return t * t * t
}

// OutCubic decelerates sharply to zero velocity.
func OutCubic(t float64) float64 {
	t = clamp(t)
	u := 1 - t
	return 1 - u*u*u
}

// InOutCubic accelerates then decelerates sharply.
func InOutCubic(t float64) float64 {
	t = clamp(t)
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

// InOutSine follows one half period of a cosine.
func InOutSine(t float64) float64 {
	t = clamp(t)
	return -(math.Cos(math.Pi*t) - 1) / 2
}

// OutBack overshoots the target before settling.
func OutBack(t float64) float64 {
	const c1 = 1.70158
	const c3 = c1 + 1

	t = clamp(t)
	u := t - 1
	return 1 + c3*u*u*u + c1*u*u
}

// OutBounce bounces against the target before settling.
func OutBounce(t float64) float64 {
	const (
		n1 = 7.5625
		d1 = 2.75
	)

	t = clamp(t)
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		t -= 1.5 / d1
		return n1*t*t + 0.75
	case t < 2.5/d1:
		t -= 2.25 / d1
		return n1*t*t + 0.9375
	default:
		t -= 2.625 / d1
		return n1*t*t + 0.984375
	}
}
