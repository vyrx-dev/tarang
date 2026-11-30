package tarang

// Attr is a bit set of text attributes emitted as SGR parameters.
type Attr uint8

const (
	// AttrBold renders bold text (SGR 1).
	AttrBold Attr = 1 << iota
	// AttrDim renders faint text (SGR 2).
	AttrDim
	// AttrItalic renders italic text (SGR 3).
	AttrItalic
	// AttrUnderline renders underlined text (SGR 4).
	AttrUnderline
	// AttrReverse swaps foreground and background (SGR 7).
	AttrReverse
)

// Style is the foreground color, background color, and attribute set of a
// cell. The zero Style means default colors and no attributes.
type Style struct {
	FG, BG Color
	Attr   Attr
}

// WithFG returns a copy of s with foreground color c.
func (s Style) WithFG(c Color) Style {
	s.FG = c
	return s
}

// WithBG returns a copy of s with background color c.
func (s Style) WithBG(c Color) Style {
	s.BG = c
	return s
}

// WithAttr returns a copy of s with attribute a added to the existing set.
func (s Style) WithAttr(a Attr) Style {
	s.Attr |= a
	return s
}

// IsZero reports whether s sets no colors and no attributes.
func (s Style) IsZero() bool {
	return s == Style{}
}
