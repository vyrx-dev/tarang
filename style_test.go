package tarang

import "testing"

func TestAttrBits(t *testing.T) {
	cases := []struct {
		name string
		attr Attr
		want uint8
	}{
		{"Bold", AttrBold, 1},
		{"Dim", AttrDim, 2},
		{"Italic", AttrItalic, 4},
		{"Underline", AttrUnderline, 8},
		{"Reverse", AttrReverse, 16},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if uint8(tc.attr) != tc.want {
				t.Fatalf("%s = %d, want %d", tc.name, tc.attr, tc.want)
			}
		})
	}
}

func TestStyleWith(t *testing.T) {
	var zero Style
	if !zero.IsZero() {
		t.Fatal("zero Style is not IsZero")
	}

	fg := RGB(1, 2, 3)
	bg := RGB(4, 5, 6)
	s := zero.WithFG(fg).WithBG(bg).WithAttr(AttrBold | AttrItalic)

	if s.FG != fg || s.BG != bg {
		t.Fatalf("style colors = %+v, want FG %+v BG %+v", s, fg, bg)
	}
	if s.Attr != AttrBold|AttrItalic {
		t.Fatalf("style attrs = %d, want %d", s.Attr, AttrBold|AttrItalic)
	}
	if !zero.IsZero() || zero.FG.Set || zero.BG.Set || zero.Attr != 0 {
		t.Fatalf("With* mutated receiver: %+v", zero)
	}

	s = s.WithAttr(AttrUnderline)
	if s.Attr != AttrBold|AttrItalic|AttrUnderline {
		t.Fatalf("WithAttr did not accumulate: %d", s.Attr)
	}
	if s.IsZero() {
		t.Fatal("styled Style reported IsZero")
	}
}

func TestStyleIsZero(t *testing.T) {
	if (Style{FG: RGB(0, 0, 0)}).IsZero() {
		t.Error("Style with set FG reported IsZero")
	}
	if (Style{BG: RGB(0, 0, 0)}).IsZero() {
		t.Error("Style with set BG reported IsZero")
	}
	if (Style{Attr: AttrDim}).IsZero() {
		t.Error("Style with attribute reported IsZero")
	}
	var zero Style
	if !zero.IsZero() {
		t.Error("zero Style reported non-zero")
	}
}

func TestStyleOverwrite(t *testing.T) {
	s := Style{}.WithFG(RGB(1, 1, 1)).WithFG(RGB(2, 2, 2))
	if s.FG != RGB(2, 2, 2) {
		t.Fatalf("WithFG overwrite = %+v, want RGB(2, 2, 2)", s.FG)
	}
	s = s.WithBG(RGB(3, 3, 3)).WithBG(RGB(4, 4, 4))
	if s.BG != RGB(4, 4, 4) {
		t.Fatalf("WithBG overwrite = %+v, want RGB(4, 4, 4)", s.BG)
	}
}
