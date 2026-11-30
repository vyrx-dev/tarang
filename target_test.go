package tarang

import "testing"

func TestParseTargetUnicodeAndBounds(t *testing.T) {
	tg := ParseTarget("a界e\u0301\r\n\tb", 0, 0)
	if tg.Width != 5 || tg.Height != 2 {
		t.Fatalf("size = (%d,%d), want (5,2)", tg.Width, tg.Height)
	}
	if len(tg.Glyphs) != 4 {
		t.Fatalf("len(Glyphs) = %d, want 4", len(tg.Glyphs))
	}
	if tg.Glyphs[0].Rune != 'a' || tg.Glyphs[0].X != 0 || tg.Glyphs[0].Width != 1 {
		t.Errorf("glyph 0 = %+v", tg.Glyphs[0])
	}
	if tg.Glyphs[1].Rune != '界' || tg.Glyphs[1].X != 1 || tg.Glyphs[1].Width != 2 {
		t.Errorf("glyph 1 = %+v", tg.Glyphs[1])
	}
	if tg.Glyphs[2].Rune != 0 || tg.Glyphs[2].Extra != "e\u0301" || tg.Glyphs[2].X != 3 || tg.Glyphs[2].Width != 1 {
		t.Errorf("glyph 2 = %+v", tg.Glyphs[2])
	}
	if tg.Glyphs[3].Rune != 'b' || tg.Glyphs[3].X != 4 || tg.Glyphs[3].Y != 1 {
		t.Errorf("glyph 3 = %+v", tg.Glyphs[3])
	}
	// Wide glyph clipped when width=1
	clipped := ParseTarget("界", 1, 1)
	if len(clipped.Glyphs) != 0 {
		t.Fatalf("expected clipped wide glyph to be omitted, got %+v", clipped.Glyphs)
	}
}

func TestParseTargetEmpty(t *testing.T) {
	tg := ParseTarget("", 0, 0)
	if tg.Width != 0 || tg.Height != 0 || tg.Glyphs != nil || tg.Text != "" {
		t.Fatalf("empty target = %+v", tg)
	}

	tg = ParseTarget("", 10, 3)
	if tg.Width != 10 || tg.Height != 3 || tg.Glyphs != nil || tg.Text != "" {
		t.Fatalf("padded empty target = %+v", tg)
	}
}

func TestParseTargetLineEndings(t *testing.T) {
	raw := "a\r\nb\rc"
	tg := ParseTarget(raw, 0, 0)
	if tg.Width != 1 || tg.Height != 3 {
		t.Fatalf("size = (%d,%d), want (1,3)", tg.Width, tg.Height)
	}
	if tg.Text != raw {
		t.Fatalf("Text = %q, want raw input %q", tg.Text, raw)
	}
	want := []Glyph{
		{X: 0, Y: 0, Rune: 'a', Width: 1, Index: 0},
		{X: 0, Y: 1, Rune: 'b', Width: 1, Index: 1},
		{X: 0, Y: 2, Rune: 'c', Width: 1, Index: 2},
	}
	assertGlyphs(t, tg.Glyphs, want)
}

func TestParseTargetTabExpansion(t *testing.T) {
	tg := ParseTarget("\tA", 0, 0)
	if tg.Width != 5 || tg.Height != 1 {
		t.Fatalf("size = (%d,%d), want (5,1)", tg.Width, tg.Height)
	}
	want := []Glyph{{X: 4, Y: 0, Rune: 'A', Width: 1, Index: 0}}
	assertGlyphs(t, tg.Glyphs, want)
}

func TestParseTargetGraphemeClusters(t *testing.T) {
	tg := ParseTarget("e\u0301", 0, 0)
	if len(tg.Glyphs) != 1 {
		t.Fatalf("len(Glyphs) = %d, want 1", len(tg.Glyphs))
	}
	g := tg.Glyphs[0]
	if g.Rune != 0 || g.Extra != "e\u0301" || g.Width != 1 || g.X != 0 {
		t.Fatalf("combining glyph = %+v", g)
	}

	const family = "👨‍👩‍👧‍👦"
	tg = ParseTarget(family, 0, 0)
	if tg.Width != 2 || tg.Height != 1 {
		t.Fatalf("family size = (%d,%d), want (2,1)", tg.Width, tg.Height)
	}
	if len(tg.Glyphs) != 1 {
		t.Fatalf("len(family Glyphs) = %d, want 1", len(tg.Glyphs))
	}
	g = tg.Glyphs[0]
	if g.Rune != 0 || g.Extra != family || g.Width != 2 {
		t.Fatalf("family glyph = %+v", g)
	}
}

func TestParseTargetStripsControls(t *testing.T) {
	raw := "\x00\x07\x1b\x7fA"
	tg := ParseTarget(raw, 0, 0)
	if tg.Text != raw {
		t.Fatalf("Text = %q, want raw input", tg.Text)
	}
	if tg.Width != 1 || tg.Height != 1 {
		t.Fatalf("size = (%d,%d), want (1,1)", tg.Width, tg.Height)
	}
	want := []Glyph{{X: 0, Y: 0, Rune: 'A', Width: 1, Index: 0}}
	assertGlyphs(t, tg.Glyphs, want)
}

func TestParseTargetBounds(t *testing.T) {
	tg := ParseTarget("abcd", 2, 1)
	if tg.Width != 2 || tg.Height != 1 {
		t.Fatalf("size = (%d,%d), want (2,1)", tg.Width, tg.Height)
	}
	want := []Glyph{
		{X: 0, Y: 0, Rune: 'a', Width: 1, Index: 0},
		{X: 1, Y: 0, Rune: 'b', Width: 1, Index: 1},
	}
	assertGlyphs(t, tg.Glyphs, want)

	tg = ParseTarget("a\nb\nc", 0, 2)
	if tg.Width != 1 || tg.Height != 2 {
		t.Fatalf("size = (%d,%d), want (1,2)", tg.Width, tg.Height)
	}
	assertGlyphs(t, tg.Glyphs, []Glyph{
		{X: 0, Y: 0, Rune: 'a', Width: 1, Index: 0},
		{X: 0, Y: 1, Rune: 'b', Width: 1, Index: 1},
	})

	tg = ParseTarget("a界", 2, 1)
	assertGlyphs(t, tg.Glyphs, []Glyph{
		{X: 0, Y: 0, Rune: 'a', Width: 1, Index: 0},
	})

	tg = ParseTarget("ab", -1, -1)
	if tg.Width != 2 || tg.Height != 1 {
		t.Fatalf("negative bounds size = (%d,%d), want (2,1)", tg.Width, tg.Height)
	}
}

func TestParseTargetSpacesAndIndex(t *testing.T) {
	tg := ParseTarget("a b", 0, 0)
	if tg.Width != 3 {
		t.Fatalf("Width = %d, want 3", tg.Width)
	}
	want := []Glyph{
		{X: 0, Y: 0, Rune: 'a', Width: 1, Index: 0},
		{X: 2, Y: 0, Rune: 'b', Width: 1, Index: 1},
	}
	assertGlyphs(t, tg.Glyphs, want)

	tg = ParseTarget(" ", 0, 0)
	if tg.Width != 1 || tg.Height != 1 || len(tg.Glyphs) != 0 {
		t.Fatalf("blank target = %+v", tg)
	}

	tg = ParseTarget("界a", 0, 0)
	assertGlyphs(t, tg.Glyphs, []Glyph{
		{X: 0, Y: 0, Rune: '界', Width: 2, Index: 0},
		{X: 2, Y: 0, Rune: 'a', Width: 1, Index: 1},
	})
}

func assertGlyphs(t *testing.T, got, want []Glyph) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len(Glyphs) = %d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("glyph %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
