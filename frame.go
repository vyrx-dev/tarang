package tarang

import (
	"io"
	"strconv"
	"unicode/utf8"
)

// Cell is one grid position in a [Frame].
//
// Width is 1 for a normal cell, 2 for the leading half of a wide glyph, and 0
// for the continuation cell that a wide glyph owns at the next column.
type Cell struct {
	Rune  rune
	Extra string
	Width uint8 // 0 = wide continuation, 1 = narrow, 2 = wide
	Style Style
}

// Frame is a flat, reusable 2D cell grid that effects draw into and hosts
// render as ANSI.
//
// A Frame is not safe for concurrent use. Its buffer stays valid until the
// next mutating call.
type Frame struct {
	width, height int
	cells         []Cell
	scratch       []byte
}

var blankCell = Cell{Rune: ' ', Width: 1}

// NewFrame returns a frame of width by height cells, cleared to spaces.
//
// Negative dimensions clamp to zero.
func NewFrame(width, height int) *Frame {
	f := &Frame{}
	f.Resize(width, height)
	return f
}

// Width returns the frame width in cells.
func (f *Frame) Width() int {
	return f.width
}

// Height returns the frame height in cells.
func (f *Frame) Height() int {
	return f.height
}

// Clear fills every cell with a space in the given style.
func (f *Frame) Clear(style Style) {
	c := Cell{Rune: ' ', Width: 1, Style: style}
	for i := range f.cells {
		f.cells[i] = c
	}
}

// Resize changes the frame dimensions, clearing all cells to spaces.
//
// Negative dimensions clamp to zero. The cell buffer is reused when it has
// enough capacity.
func (f *Frame) Resize(width, height int) {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	f.width = width
	f.height = height
	n := width * height
	if cap(f.cells) < n {
		f.cells = make([]Cell, n)
	} else {
		f.cells = f.cells[:n]
	}
	for i := range f.cells {
		f.cells[i] = blankCell
	}
}

// At returns the cell at x, y, or the zero Cell when out of bounds.
func (f *Frame) At(x, y int) Cell {
	if x < 0 || x >= f.width || y < 0 || y >= f.height {
		return Cell{}
	}
	return f.cells[y*f.width+x]
}

// Set writes c at x, y and keeps wide glyphs whole.
//
// Out-of-bounds writes, zero-width cells, and wide cells that do not fit on the
// row are no-ops. Writing over either half of an existing wide glyph clears the
// other half to a space.
func (f *Frame) Set(x, y int, c Cell) {
	if x < 0 || x >= f.width || y < 0 || y >= f.height || c.Width == 0 {
		return
	}
	if c.Width > 2 {
		c.Width = 2
	}
	if c.Width == 2 && x+1 >= f.width {
		return
	}

	i := y*f.width + x
	prev := f.cells[i]
	switch prev.Width {
	case 0:
		if x > 0 {
			f.cells[i-1] = blankCell
		}
	case 2:
		if x+1 < f.width {
			f.cells[i+1] = blankCell
		}
	}

	if c.Width == 2 {
		if f.cells[i+1].Width == 2 && x+2 < f.width {
			f.cells[i+2] = blankCell
		}
		f.cells[i] = c
		f.cells[i+1] = Cell{Width: 0}
		return
	}
	f.cells[i] = c
}

// SetRune writes a narrow single-rune cell at x, y.
func (f *Frame) SetRune(x, y int, r rune, style Style) {
	f.Set(x, y, Cell{Rune: r, Width: 1, Style: style})
}

// SetGlyph writes g at x, y with the given style.
func (f *Frame) SetGlyph(x, y int, g Glyph, style Style) {
	f.Set(x, y, Cell{Rune: g.Rune, Extra: g.Extra, Width: g.Width, Style: style})
}

// AppendANSI appends the frame as ANSI text to dst and returns the result.
//
// Each line is emitted without a trailing newline. Styles are tracked across
// cells so only changes are emitted, with a reset before each newline and at
// the end of the frame when a style is active. Under [ProfileANSI256] and
// [ProfileANSI16], colors that downgrade to the same palette index count as
// equal.
func (f *Frame) AppendANSI(dst []byte, profile ColorProfile) []byte {
	if f.width == 0 || f.height == 0 {
		return dst
	}

	var cur sgrState
	for y := range f.height {
		if y > 0 {
			if !cur.isZero() {
				dst = append(dst, resetSGR...)
				cur = sgrState{}
			}
			dst = append(dst, '\n')
		}
		row := f.cells[y*f.width : (y+1)*f.width]
		for i := range row {
			c := row[i]
			if c.Width == 0 {
				continue
			}
			next := styleState(c.Style, profile)
			if next != cur {
				if next.isZero() {
					dst = append(dst, resetSGR...)
				} else {
					dst = appendTransition(dst, cur, next)
				}
				cur = next
			}
			dst = appendCell(dst, c)
		}
	}
	if !cur.isZero() {
		dst = append(dst, resetSGR...)
	}
	return dst
}

// WriteANSI writes the frame as ANSI text to w.
func (f *Frame) WriteANSI(w io.Writer, profile ColorProfile) (int, error) {
	f.scratch = f.AppendANSI(f.scratch[:0], profile)
	return w.Write(f.scratch)
}

// String returns the frame as ANSI text.
func (f *Frame) String(profile ColorProfile) string {
	f.scratch = f.AppendANSI(f.scratch[:0], profile)
	return string(f.scratch)
}

// PlainString returns the frame as uncolored text, with lines separated by a
// newline and no trailing newline. Wide glyphs appear once and empty cells
// render as a space.
func (f *Frame) PlainString() string {
	if f.width == 0 || f.height == 0 {
		return ""
	}
	dst := make([]byte, 0, f.width*f.height)
	for y := range f.height {
		if y > 0 {
			dst = append(dst, '\n')
		}
		row := f.cells[y*f.width : (y+1)*f.width]
		for i := range row {
			c := row[i]
			if c.Width == 0 {
				continue
			}
			if c.Extra != "" {
				dst = append(dst, c.Extra...)
				continue
			}
			if c.Rune != 0 {
				dst = utf8.AppendRune(dst, c.Rune)
				continue
			}
			dst = append(dst, ' ')
		}
	}
	return string(dst)
}

const resetSGR = "\x1b[0m"

// allAttrs masks off undefined attribute bits so they cannot force an empty
// SGR sequence to be emitted.
const allAttrs = AttrBold | AttrDim | AttrItalic | AttrUnderline | AttrReverse

const (
	colorTagMask      uint32 = 3 << 24
	colorTagTrueColor uint32 = 1 << 24
	colorTagANSI256   uint32 = 2 << 24
	colorTagANSI16    uint32 = 3 << 24
)

// sgrState is the rendered style of a cell: attribute bits plus a packed color
// for the foreground and background. Packing makes palette-index deduplication
// a struct comparison.
type sgrState struct {
	attr Attr
	fg   uint32
	bg   uint32
}

func (s sgrState) isZero() bool {
	return s.attr == 0 && s.fg == 0 && s.bg == 0
}

// styleState normalizes a cell style for a color profile. The profile is
// encoded in the packed color tag, so states only compare equal when they emit
// the same SGR parameters.
func styleState(s Style, profile ColorProfile) sgrState {
	st := sgrState{attr: s.Attr & allAttrs}
	if profile == ProfileNone {
		return st
	}
	st.fg = encodeColor(s.FG, profile)
	st.bg = encodeColor(s.BG, profile)
	return st
}

func encodeColor(c Color, profile ColorProfile) uint32 {
	if !c.Set {
		return 0
	}
	switch profile {
	case ProfileANSI256:
		return colorTagANSI256 | uint32(c.ToANSI256())
	case ProfileANSI16:
		return colorTagANSI16 | uint32(c.ToANSI16())
	default:
		return colorTagTrueColor | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
	}
}

func appendCell(dst []byte, c Cell) []byte {
	if c.Extra != "" {
		return append(dst, c.Extra...)
	}
	if c.Rune != 0 {
		return utf8.AppendRune(dst, c.Rune)
	}
	return append(dst, ' ')
}

// appendTransition emits one combined SGR sequence changing cur to next.
func appendTransition(dst []byte, cur, next sgrState) []byte {
	if cur.attr&^next.attr != 0 {
		dst = append(dst, resetSGR...)
		cur = sgrState{}
	}

	dst = append(dst, '\x1b', '[')
	first := true
	added := next.attr &^ cur.attr
	if added&AttrBold != 0 {
		dst = appendParam(dst, first, 1)
		first = false
	}
	if added&AttrDim != 0 {
		dst = appendParam(dst, first, 2)
		first = false
	}
	if added&AttrItalic != 0 {
		dst = appendParam(dst, first, 3)
		first = false
	}
	if added&AttrUnderline != 0 {
		dst = appendParam(dst, first, 4)
		first = false
	}
	if added&AttrReverse != 0 {
		dst = appendParam(dst, first, 7)
		first = false
	}
	if next.fg != cur.fg {
		dst = appendColorParam(dst, first, next.fg, false)
		first = false
	}
	if next.bg != cur.bg {
		dst = appendColorParam(dst, first, next.bg, true)
	}
	return append(dst, 'm')
}

func appendParam(dst []byte, first bool, value uint32) []byte {
	if !first {
		dst = append(dst, ';')
	}
	return strconv.AppendUint(dst, uint64(value), 10)
}

// appendColorParam emits a foreground or background SGR parameter. A zero
// value is the terminal default (39 or 49).
func appendColorParam(dst []byte, first bool, value uint32, background bool) []byte {
	if !first {
		dst = append(dst, ';')
	}
	if value == 0 {
		if background {
			return append(dst, '4', '9')
		}
		return append(dst, '3', '9')
	}

	prefix := byte('3')
	if background {
		prefix = '4'
	}
	switch value & colorTagMask {
	case colorTagTrueColor:
		dst = append(dst, prefix, '8', ';', '2', ';')
		dst = strconv.AppendUint(dst, uint64(value>>16&0xff), 10)
		dst = append(dst, ';')
		dst = strconv.AppendUint(dst, uint64(value>>8&0xff), 10)
		dst = append(dst, ';')
		dst = strconv.AppendUint(dst, uint64(value&0xff), 10)
	case colorTagANSI256:
		dst = append(dst, prefix, '8', ';', '5', ';')
		dst = strconv.AppendUint(dst, uint64(value&0xff), 10)
	case colorTagANSI16:
		idx := value & 0xff
		code := uint32(30)
		if idx >= 8 {
			code = 90
			idx -= 8
		}
		code += idx
		if background {
			code += 10
		}
		dst = strconv.AppendUint(dst, uint64(code), 10)
	}
	return dst
}
