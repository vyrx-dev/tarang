package tarang

import (
	"bytes"
	"strings"
	"testing"
)

func TestFrameCanonicalSGR(t *testing.T) {
	f := NewFrame(3, 2)
	redBold := Style{FG: RGB(255, 0, 0), Attr: AttrBold}
	f.SetRune(0, 0, 'a', redBold)
	f.SetRune(1, 0, 'b', redBold)
	f.SetRune(2, 0, 'c', Style{})
	f.SetRune(0, 1, 'd', Style{FG: RGB(0, 255, 0)})

	got := string(f.AppendANSI(nil, ProfileTrueColor))
	want := "\x1b[1;38;2;255;0;0mab\x1b[0mc\n\x1b[38;2;0;255;0md\x1b[0m  "
	if got != want {
		t.Fatalf("TrueColor ANSI:\ngot:  %q\nwant: %q", got, want)
	}

	gotNone := string(f.AppendANSI(nil, ProfileNone))
	wantNone := "\x1b[1mab\x1b[0mc\nd  "
	if gotNone != wantNone {
		t.Fatalf("ProfileNone ANSI:\ngot:  %q\nwant: %q", gotNone, wantNone)
	}

	got16 := string(f.AppendANSI(nil, ProfileANSI16))
	want16 := "\x1b[1;91mab\x1b[0mc\n\x1b[92md\x1b[0m  "
	if got16 != want16 {
		t.Fatalf("ProfileANSI16 ANSI:\ngot:  %q\nwant: %q", got16, want16)
	}
}

func TestFrameWideOverwriteInvariant(t *testing.T) {
	f := NewFrame(4, 1)
	f.Set(0, 0, Cell{Rune: '界', Width: 2})
	if f.At(1, 0).Width != 0 {
		t.Fatalf("expected continuation cell at (1,0), got %+v", f.At(1, 0))
	}
	f.SetRune(1, 0, 'x', Style{})
	if f.At(0, 0).Rune != ' ' || f.At(0, 0).Width != 1 {
		t.Fatalf("overwriting right half must clear left half, got %+v", f.At(0, 0))
	}
	f.Set(3, 0, Cell{Rune: '界', Width: 2}) // out of fit at right edge
	if f.At(3, 0).Rune != ' ' {
		t.Fatalf("wide glyph at right edge must be no-op, got %+v", f.At(3, 0))
	}
}

func TestFrameZeroAlloc(t *testing.T) {
	f := NewFrame(80, 24)
	for y := range 24 {
		for x := range 80 {
			f.SetRune(x, y, 'A', Style{FG: RGB(uint8(x*3), uint8(y*10), 120)})
		}
	}
	buf := make([]byte, 0, 64*1024)
	allocs := testing.AllocsPerRun(50, func() {
		buf = f.AppendANSI(buf[:0], ProfileTrueColor)
	})
	if allocs != 0 {
		t.Fatalf("AppendANSI allocs = %v, want 0", allocs)
	}
	if !bytes.HasSuffix(buf, []byte("\x1b[0m")) {
		t.Fatalf("expected trailing reset")
	}
}

func TestFramePaletteDedup(t *testing.T) {
	t.Run("ANSI256", func(t *testing.T) {
		f := NewFrame(2, 1)
		f.SetRune(0, 0, 'a', Style{FG: RGB(0, 0, 0)})
		f.SetRune(1, 0, 'b', Style{FG: RGB(1, 1, 1)})

		got := string(f.AppendANSI(nil, ProfileANSI256))
		want := "\x1b[38;5;16mab\x1b[0m"
		if got != want {
			t.Fatalf("ANSI256 dedup:\ngot:  %q\nwant: %q", got, want)
		}

		got = string(f.AppendANSI(nil, ProfileTrueColor))
		want = "\x1b[38;2;0;0;0ma\x1b[38;2;1;1;1mb\x1b[0m"
		if got != want {
			t.Fatalf("TrueColor must not dedup:\ngot:  %q\nwant: %q", got, want)
		}
	})

	t.Run("ANSI16", func(t *testing.T) {
		f := NewFrame(2, 1)
		f.SetRune(0, 0, 'a', Style{FG: RGB(255, 0, 0)})
		f.SetRune(1, 0, 'b', Style{FG: RGB(254, 0, 0)})

		got := string(f.AppendANSI(nil, ProfileANSI16))
		want := "\x1b[91mab\x1b[0m"
		if got != want {
			t.Fatalf("ANSI16 dedup:\ngot:  %q\nwant: %q", got, want)
		}
	})
}

func TestFrameProfileNoneWithoutAttrs(t *testing.T) {
	f := NewFrame(2, 1)
	f.SetRune(0, 0, 'a', Style{FG: RGB(255, 0, 0), BG: RGB(0, 0, 255)})
	f.SetRune(1, 0, 'b', Style{FG: RGB(0, 255, 0)})

	got := string(f.AppendANSI(nil, ProfileNone))
	if got != "ab" {
		t.Fatalf("ProfileNone with colors only = %q, want %q", got, "ab")
	}
	if strings.Contains(got, "\x1b") {
		t.Fatalf("ProfileNone with colors only must emit no escapes: %q", got)
	}
}

func TestFrameAttributeRemovalResets(t *testing.T) {
	f := NewFrame(2, 1)
	f.SetRune(0, 0, 'a', Style{Attr: AttrBold | AttrUnderline})
	f.SetRune(1, 0, 'b', Style{Attr: AttrBold})

	got := string(f.AppendANSI(nil, ProfileTrueColor))
	want := "\x1b[1;4ma\x1b[0m\x1b[1mb\x1b[0m"
	if got != want {
		t.Fatalf("attribute removal:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestFrameBackgroundCodes(t *testing.T) {
	f := NewFrame(1, 1)
	f.SetRune(0, 0, 'x', Style{BG: RGB(0, 0, 255)})

	cases := []struct {
		profile ColorProfile
		want    string
	}{
		{ProfileTrueColor, "\x1b[48;2;0;0;255mx\x1b[0m"},
		{ProfileANSI256, "\x1b[48;5;21mx\x1b[0m"},
		{ProfileANSI16, "\x1b[104mx\x1b[0m"},
	}
	for _, tc := range cases {
		got := string(f.AppendANSI(nil, tc.profile))
		if got != tc.want {
			t.Errorf("profile %d:\ngot:  %q\nwant: %q", tc.profile, got, tc.want)
		}
	}
}

func TestFrameSetClampsWideWidth(t *testing.T) {
	f := NewFrame(4, 1)
	f.Set(0, 0, Cell{Rune: 'x', Width: 5})
	if got := f.At(0, 0); got.Rune != 'x' || got.Width != 2 {
		t.Fatalf("clamped cell = %+v, want rune x width 2", got)
	}
	if got := f.At(1, 0); got.Width != 0 {
		t.Fatalf("continuation cell = %+v, want width 0", got)
	}

	f.Set(0, 0, Cell{Rune: 'y', Width: 0})
	if got := f.At(0, 0); got.Rune != 'x' {
		t.Fatalf("zero-width set must be no-op, got %+v", got)
	}
}

func TestFrameWideChainOverwrite(t *testing.T) {
	f := NewFrame(6, 1)
	f.Set(0, 0, Cell{Rune: 'a', Width: 2})
	f.Set(2, 0, Cell{Rune: 'b', Width: 2})
	f.Set(1, 0, Cell{Rune: 'c', Width: 2})

	if got := f.At(0, 0); got != blankCell {
		t.Errorf("(0,0) = %+v, want blank", got)
	}
	if got := f.At(1, 0); got.Rune != 'c' || got.Width != 2 {
		t.Errorf("(1,0) = %+v, want wide c", got)
	}
	if got := f.At(2, 0); got.Width != 0 {
		t.Errorf("(2,0) = %+v, want continuation", got)
	}
	if got := f.At(3, 0); got != blankCell {
		t.Errorf("(3,0) = %+v, want blank", got)
	}
}

func TestFrameSetGlyphAndPlainString(t *testing.T) {
	f := NewFrame(5, 1)
	f.SetGlyph(0, 0, Glyph{Rune: '界', Width: 2}, Style{FG: RGB(255, 0, 0)})
	f.SetGlyph(2, 0, Glyph{Extra: "e\u0301", Width: 1}, Style{})
	f.SetRune(3, 0, 'x', Style{})

	wantPlain := "界e\u0301x "
	if got := f.PlainString(); got != wantPlain {
		t.Fatalf("PlainString = %q, want %q", got, wantPlain)
	}

	wantANSI := "\x1b[38;2;255;0;0m界\x1b[0me\u0301x "
	if got := string(f.AppendANSI(nil, ProfileTrueColor)); got != wantANSI {
		t.Fatalf("ANSI:\ngot:  %q\nwant: %q", got, wantANSI)
	}
}

func TestFrameClearAndResize(t *testing.T) {
	red := RGB(255, 0, 0)
	f := NewFrame(2, 2)
	f.SetRune(0, 0, 'x', Style{Attr: AttrBold})
	f.Clear(Style{FG: red})
	want := Cell{Rune: ' ', Width: 1, Style: Style{FG: red}}
	for y := range 2 {
		for x := range 2 {
			if got := f.At(x, y); got != want {
				t.Fatalf("At(%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}

	f.Resize(2, 3)
	if f.Width() != 2 || f.Height() != 3 {
		t.Fatalf("size = (%d,%d), want (2,3)", f.Width(), f.Height())
	}
	if got := f.At(2, 1); got != (Cell{}) {
		t.Fatalf("At out of bounds = %+v, want zero cell", got)
	}
	if got := f.At(1, 2); got != blankCell {
		t.Fatalf("resized cell = %+v, want blank", got)
	}
	if got, want := f.PlainString(), "  \n  \n  "; got != want {
		t.Fatalf("PlainString = %q, want %q", got, want)
	}
}

func TestFrameAtOutOfBounds(t *testing.T) {
	f := NewFrame(2, 2)
	for _, p := range [][2]int{{-1, 0}, {2, 0}, {0, -1}, {0, 2}} {
		if got := f.At(p[0], p[1]); got != (Cell{}) {
			t.Errorf("At(%d,%d) = %+v, want zero cell", p[0], p[1], got)
		}
	}
}

func TestFrameEmptyAppendANSI(t *testing.T) {
	frames := []*Frame{NewFrame(0, 0), NewFrame(0, 3), NewFrame(3, 0), NewFrame(-2, -1)}
	for _, f := range frames {
		if got := f.AppendANSI(nil, ProfileTrueColor); len(got) != 0 {
			t.Errorf("AppendANSI for %dx%d = %q, want empty", f.Width(), f.Height(), got)
		}
		if got := f.String(ProfileTrueColor); got != "" {
			t.Errorf("String for %dx%d = %q, want empty", f.Width(), f.Height(), got)
		}
		if got := f.PlainString(); got != "" {
			t.Errorf("PlainString for %dx%d = %q, want empty", f.Width(), f.Height(), got)
		}
	}
}

func TestFrameResetBeforeNewline(t *testing.T) {
	f := NewFrame(1, 2)
	f.SetRune(0, 0, 'a', Style{Attr: AttrBold})

	got := string(f.AppendANSI(nil, ProfileTrueColor))
	want := "\x1b[1ma\x1b[0m\n "
	if got != want {
		t.Fatalf("reset before newline:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestFrameWriteANSI(t *testing.T) {
	f := NewFrame(2, 1)
	f.SetRune(0, 0, 'a', Style{FG: RGB(255, 0, 0)})
	f.SetRune(1, 0, 'b', Style{FG: RGB(255, 0, 0)})

	want := string(f.AppendANSI(nil, ProfileTrueColor))
	var buf bytes.Buffer
	n, err := f.WriteANSI(&buf, ProfileTrueColor)
	if err != nil {
		t.Fatalf("WriteANSI error: %v", err)
	}
	if n != len(want) || buf.String() != want {
		t.Fatalf("WriteANSI = %d %q, want %d %q", n, buf.String(), len(want), want)
	}
}

func TestFrameStringReusesScratch(t *testing.T) {
	f := NewFrame(80, 24)
	for y := range 24 {
		for x := range 80 {
			f.SetRune(x, y, 'A', Style{FG: RGB(uint8(x*3), uint8(y*10), 120)})
		}
	}

	var s string
	allocs := testing.AllocsPerRun(20, func() {
		s = f.String(ProfileTrueColor)
	})
	if allocs > 1 {
		t.Fatalf("String allocs = %v, want <= 1 (string copy only)", allocs)
	}
	if s != string(f.AppendANSI(nil, ProfileTrueColor)) {
		t.Fatalf("String and AppendANSI disagree")
	}
}

func BenchmarkFrameAppendANSI80x24Uniform(b *testing.B) {
	f := NewFrame(80, 24)
	style := Style{FG: RGB(64, 160, 255), Attr: AttrBold}
	for y := range 24 {
		for x := range 80 {
			f.SetRune(x, y, 'A', style)
		}
	}
	buf := make([]byte, 0, 16*1024)
	b.ReportAllocs()
	for b.Loop() {
		buf = f.AppendANSI(buf[:0], ProfileTrueColor)
	}
}

func benchmarkFrameGradient(b *testing.B, width, height int) {
	b.Helper()
	f := NewFrame(width, height)
	for y := range height {
		for x := range width {
			f.SetRune(x, y, 'A', Style{FG: RGB(uint8(x*3), uint8(y*10), 120)})
		}
	}
	buf := make([]byte, 0, 1<<20)
	b.ReportAllocs()
	for b.Loop() {
		buf = f.AppendANSI(buf[:0], ProfileTrueColor)
	}
}

func BenchmarkFrameAppendANSI80x24Gradient(b *testing.B) {
	benchmarkFrameGradient(b, 80, 24)
}

func BenchmarkFrameAppendANSI200x60Gradient(b *testing.B) {
	benchmarkFrameGradient(b, 200, 60)
}
