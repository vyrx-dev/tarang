package ease

import (
	"math"
	"testing"
)

var sink float64

func all() map[string]Func {
	return map[string]Func{
		"Linear": Linear, "InQuad": InQuad, "OutQuad": OutQuad, "InOutQuad": InOutQuad,
		"InCubic": InCubic, "OutCubic": OutCubic, "InOutCubic": InOutCubic,
		"InOutSine": InOutSine, "OutBack": OutBack, "OutBounce": OutBounce,
	}
}

func TestEaseEndpointsAndClamp(t *testing.T) {
	funcs := all()
	for name, fn := range funcs {
		t.Run(name, func(t *testing.T) {
			if math.Abs(fn(0)) > 1e-6 || math.Abs(fn(-0.5)) > 1e-6 {
				t.Errorf("fn(0)=%v fn(-0.5)=%v, want 0", fn(0), fn(-0.5))
			}
			if math.Abs(fn(1)-1) > 1e-6 || math.Abs(fn(1.5)-1) > 1e-6 {
				t.Errorf("fn(1)=%v fn(1.5)=%v, want 1", fn(1), fn(1.5))
			}
		})
	}
	if OutBack(0.5) <= 0.5 {
		t.Errorf("OutBack(0.5)=%v expected overshoot trajectory > 0.5", OutBack(0.5))
	}
}

func TestEaseMidpoints(t *testing.T) {
	cases := []struct {
		name string
		fn   Func
		want float64
	}{
		{"Linear", Linear, 0.5},
		{"InQuad", InQuad, 0.25},
		{"OutQuad", OutQuad, 0.75},
		{"InOutQuad", InOutQuad, 0.5},
		{"InCubic", InCubic, 0.125},
		{"OutCubic", OutCubic, 0.875},
		{"InOutCubic", InOutCubic, 0.5},
		{"InOutSine", InOutSine, 0.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.fn(0.5); math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("%s(0.5) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestEaseMonotonic(t *testing.T) {
	monotone := map[string]Func{
		"Linear": Linear, "InQuad": InQuad, "OutQuad": OutQuad, "InOutQuad": InOutQuad,
		"InCubic": InCubic, "OutCubic": OutCubic, "InOutCubic": InOutCubic,
		"InOutSine": InOutSine,
	}
	for name, fn := range monotone {
		t.Run(name, func(t *testing.T) {
			prev := fn(0)
			for i := 1; i <= 100; i++ {
				cur := fn(float64(i) / 100)
				if cur < prev-1e-12 {
					t.Fatalf("%s decreased at t=%v: %v < %v", name, float64(i)/100, cur, prev)
				}
				prev = cur
			}
		})
	}
}

func TestOutBounceBounds(t *testing.T) {
	if got := OutBounce(0); got != 0 {
		t.Fatalf("OutBounce(0) = %v, want 0", got)
	}
	for i := 1; i <= 1000; i++ {
		cur := OutBounce(float64(i) / 1000)
		if cur < 0 || cur > 1 {
			t.Fatalf("OutBounce(%v) = %v, want in [0, 1]", float64(i)/1000, cur)
		}
	}
	if math.Abs(OutBounce(1)-1) > 1e-12 {
		t.Fatalf("OutBounce(1) = %v, want 1", OutBounce(1))
	}
	if math.Abs(OutBounce(1/2.75)-1) > 1e-9 {
		t.Fatalf("OutBounce(first peak) = %v, want 1", OutBounce(1/2.75))
	}
	if OutBounce(0.75) <= OutBounce(0.81) {
		t.Fatalf("OutBounce did not fall into a valley: %v <= %v", OutBounce(0.75), OutBounce(0.81))
	}
	if OutBounce(0.81) >= OutBounce(0.95) {
		t.Fatalf("OutBounce did not rebound: %v >= %v", OutBounce(0.81), OutBounce(0.95))
	}
}

func TestOutBackOvershoot(t *testing.T) {
	max := 0.0
	for i := 0; i <= 1000; i++ {
		if v := OutBack(float64(i) / 1000); v > max {
			max = v
		}
	}
	if max <= 1 {
		t.Fatalf("OutBack max = %v, want overshoot above 1", max)
	}
	if max > 1.2 {
		t.Fatalf("OutBack max = %v, want overshoot under 1.2", max)
	}
}

func TestEaseZeroAlloc(t *testing.T) {
	for name, fn := range all() {
		t.Run(name, func(t *testing.T) {
			if got := testing.AllocsPerRun(100, func() { sink = fn(0.37) }); got != 0 {
				t.Errorf("%s allocs/op = %v, want 0", name, got)
			}
		})
	}
}

func BenchmarkEase(b *testing.B) {
	for name, fn := range all() {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				sink = fn(0.37)
			}
		})
	}
}
