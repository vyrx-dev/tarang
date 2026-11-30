package tarang

import (
	"strings"
	"testing"
)

var (
	sinkColor Color
	sinkByte  uint8
)

func TestHex(t *testing.T) {
	c, ok := Hex("#0aFf10")
	if !ok || c != RGB(10, 255, 16) {
		t.Fatalf("Hex(#0aFf10) = (%+v, %v)", c, ok)
	}
	c, ok = Hex("000000")
	if !ok || c != RGB(0, 0, 0) {
		t.Fatalf("Hex(000000) = (%+v, %v)", c, ok)
	}
	for _, bad := range []string{"", "#fff", "#12345g", "1234567", " #112233"} {
		if _, ok := Hex(bad); ok {
			t.Errorf("Hex(%q) expected false", bad)
		}
	}
}

func TestHexEdgeCases(t *testing.T) {
	valid := map[string]Color{
		"#0aFf10": RGB(10, 255, 16),
		"0aFf10":  RGB(10, 255, 16),
		"#000000": RGB(0, 0, 0),
		"ffffff":  RGB(255, 255, 255),
		"ABCDEF":  RGB(0xAB, 0xCD, 0xEF),
		"123456":  RGB(0x12, 0x34, 0x56),
		"#aBcDeF": RGB(0xAB, 0xCD, 0xEF),
		"#FFFFFF": RGB(255, 255, 255),
	}

	for in, want := range valid {
		got, ok := Hex(in)
		if !ok || got != want {
			t.Errorf("Hex(%q) = (%+v, %v), want %+v", in, got, ok, want)
		}
	}

	bad := []string{
		"", "#", "fff", "#fff", "##12345", "1234567", "12345", "12",
		" #112233", "#ffffff ", " 112233", "12 345", "0x1122",
		"\t112233", "112233\n", "12345g", "#12345G", "＋12345",
	}
	for _, in := range bad {
		if _, ok := Hex(in); ok {
			t.Errorf("Hex(%q) expected false", in)
		}
	}
}

func TestMustHex(t *testing.T) {
	if got := MustHex("#1a2B3c"); got != RGB(0x1A, 0x2B, 0x3C) {
		t.Fatalf("MustHex = %+v", got)
	}

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("MustHex did not panic on invalid input")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "12345") {
			t.Fatalf("panic = %v, want message naming invalid input", r)
		}
	}()
	MustHex("12345")
}

func TestColorDowngrade(t *testing.T) {
	cases := []struct {
		c       Color
		ansi256 uint8
		ansi16  uint8
	}{
		{RGB(0, 0, 0), 16, 0},
		{RGB(255, 0, 0), 196, 9},
		{RGB(0, 255, 0), 46, 10},
		{RGB(0, 0, 255), 21, 12},
		{RGB(255, 255, 255), 231, 15},
		{RGB(128, 128, 128), 244, 8},
		{RGB(18, 18, 18), 233, 0},
		{RGB(95, 135, 175), 67, 8},
	}
	for _, tc := range cases {
		if got := tc.c.ToANSI256(); got != tc.ansi256 {
			t.Errorf("%+v.ToANSI256() = %d, want %d", tc.c, got, tc.ansi256)
		}
		if got := tc.c.ToANSI16(); got != tc.ansi16 {
			t.Errorf("%+v.ToANSI16() = %d, want %d", tc.c, got, tc.ansi16)
		}
	}
}

func TestColorDowngradeRanges(t *testing.T) {
	for r := range 256 {
		for g := 0; g < 256; g += 17 {
			for b := 0; b < 256; b += 17 {
				c := RGB(uint8(r), uint8(g), uint8(b))
				if got := c.ToANSI256(); got < 16 {
					t.Fatalf("%+v.ToANSI256() = %d, want >= 16", c, got)
				}
				if got := c.ToANSI16(); got > 15 {
					t.Fatalf("%+v.ToANSI16() = %d, want <= 15", c, got)
				}
			}
		}
	}
}

func TestColorLerpAndGradient(t *testing.T) {
	if got := RGB(0, 0, 0).Lerp(RGB(100, 200, 50), 0.5); got != RGB(50, 100, 25) {
		t.Fatalf("Lerp(0.5) = %+v", got)
	}
	if got := (Color{}).Lerp(Color{}, 0.5); got != (Color{}) {
		t.Fatalf("unset Lerp = %+v", got)
	}
	g := NewGradient(RGB(0, 0, 0), RGB(100, 0, 0), RGB(100, 100, 0))
	if got := g.At(0.5); got != RGB(100, 0, 0) {
		t.Fatalf("Gradient.At(0.5) = %+v", got)
	}
	if got := g.At(0.75); got != RGB(100, 50, 0) {
		t.Fatalf("Gradient.At(0.75) = %+v", got)
	}
}

func TestColorLerpClampAndUnset(t *testing.T) {
	black := RGB(0, 0, 0)
	target := RGB(100, 200, 50)

	if got := black.Lerp(target, -1); got != black {
		t.Errorf("Lerp(-1) = %+v, want %+v", got, black)
	}
	if got := black.Lerp(target, 2); got != target {
		t.Errorf("Lerp(2) = %+v, want %+v", got, target)
	}
	if got := black.Lerp(target, 0.25); got != RGB(25, 50, 13) {
		t.Errorf("Lerp(0.25) = %+v, want RGB(25, 50, 13)", got)
	}
	if got := RGB(10, 20, 30).Lerp(Color{}, 0.5); got != RGB(5, 10, 15) {
		t.Errorf("Lerp to unset = %+v, want RGB(5, 10, 15)", got)
	}
	if got := (Color{}).Lerp(RGB(10, 20, 30), 0.5); got != RGB(5, 10, 15) {
		t.Errorf("Lerp from unset = %+v, want RGB(5, 10, 15)", got)
	}
	if got := RGB(1, 2, 3).Lerp(Color{}, 0); got != RGB(1, 2, 3) || !got.Set {
		t.Errorf("Lerp to unset at 0 = %+v, want set RGB(1, 2, 3)", got)
	}
}

func TestGradientEdgeCases(t *testing.T) {
	if got := (Gradient{}).At(0.5); got != (Color{}) {
		t.Errorf("empty Gradient.At = %+v, want zero Color", got)
	}

	only := RGB(7, 8, 9)
	single := NewGradient(only)
	if got := single.At(-3); got != only {
		t.Errorf("single stop At(-3) = %+v, want %+v", got, only)
	}
	if got := single.At(0.5); got != only {
		t.Errorf("single stop At(0.5) = %+v, want %+v", got, only)
	}

	g := NewGradient(RGB(0, 0, 0), RGB(100, 0, 0), RGB(100, 100, 0))
	if got := g.At(-1); got != RGB(0, 0, 0) {
		t.Errorf("At(-1) = %+v, want clamped first stop", got)
	}
	if got := g.At(2); got != RGB(100, 100, 0) {
		t.Errorf("At(2) = %+v, want clamped last stop", got)
	}
	if got := g.At(0); got != RGB(0, 0, 0) {
		t.Errorf("At(0) = %+v, want first stop", got)
	}
	if got := g.At(1); got != RGB(100, 100, 0) {
		t.Errorf("At(1) = %+v, want last stop", got)
	}
}

func TestNewGradientCopiesStops(t *testing.T) {
	stops := []Color{RGB(1, 2, 3), RGB(4, 5, 6)}
	g := NewGradient(stops...)

	stops[0] = RGB(9, 9, 9)
	if got := g.At(0); got != RGB(1, 2, 3) {
		t.Fatalf("gradient mutated through caller slice: At(0) = %+v", got)
	}
	if g.Stops[0] != RGB(1, 2, 3) {
		t.Fatalf("gradient stop = %+v, want RGB(1, 2, 3)", g.Stops[0])
	}
}

func TestColorZeroAlloc(t *testing.T) {
	c := RGB(18, 100, 200)
	g := NewGradient(RGB(0, 0, 0), RGB(255, 0, 0), RGB(255, 255, 255))

	tests := []struct {
		name string
		fn   func()
	}{
		{"ToANSI256", func() { sinkByte = c.ToANSI256() }},
		{"ToANSI16", func() { sinkByte = c.ToANSI16() }},
		{"GradientAt", func() { sinkColor = g.At(0.37) }},
		{"Lerp", func() { sinkColor = c.Lerp(RGB(1, 2, 3), 0.6) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := testing.AllocsPerRun(100, tc.fn); got != 0 {
				t.Errorf("%s allocs/op = %v, want 0", tc.name, got)
			}
		})
	}
}

func BenchmarkColorToANSI256(b *testing.B) {
	c := RGB(18, 100, 200)
	for b.Loop() {
		sinkByte = c.ToANSI256()
	}
}

func BenchmarkColorToANSI16(b *testing.B) {
	c := RGB(18, 100, 200)
	for b.Loop() {
		sinkByte = c.ToANSI16()
	}
}

func BenchmarkGradientAt(b *testing.B) {
	g := NewGradient(RGB(0, 0, 0), RGB(255, 0, 0), RGB(255, 255, 255))
	for b.Loop() {
		sinkColor = g.At(0.37)
	}
}
