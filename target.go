package tarang

import (
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Glyph is one visible grapheme cluster placed on a [Target] grid.
//
// Single-rune clusters carry their rune in Rune and leave Extra empty.
// Multi-rune clusters (combining marks, ZWJ sequences) leave Rune zero and
// store the whole cluster in Extra.
type Glyph struct {
	X, Y  int
	Rune  rune   // non-zero for single-rune grapheme clusters
	Extra string // non-empty only for multi-rune grapheme clusters (Rune == 0)
	Width uint8  // 1 (narrow) or 2 (wide)
	Index int    // 0-based reading-order index among visible glyphs
}

// Target is parsed text laid out on a fixed grid of glyphs.
//
// Spaces, controls, and glyphs clipped by the grid bounds are not emitted, so
// Glyphs contains only cells an effect needs to draw.
type Target struct {
	Width, Height int
	Glyphs        []Glyph
	Text          string // original raw input passed to ParseTarget
}

// ParseTarget lays out text on a width by height grid using UAX #29 grapheme
// clusters and UAX #11 display widths.
//
// Carriage returns are normalized to newlines, tabs expand to four spaces, and
// C0 controls and DEL are dropped. A non-positive width or height uses the
// text's natural bound on that axis. Text is only clipped, never wrapped.
func ParseTarget(text string, width, height int) Target {
	s := sanitizeTarget(text)

	var lines []string
	if s != "" {
		lines = strings.Split(s, "\n")
	}

	natW := 0
	for _, line := range lines {
		if w := lineWidth(line); w > natW {
			natW = w
		}
	}
	natH := len(lines)

	tg := Target{Text: text}
	tg.Width = natW
	if width > 0 {
		tg.Width = width
	}
	tg.Height = natH
	if height > 0 {
		tg.Height = height
	}

	if l := len(s); l > 0 {
		tg.Glyphs = make([]Glyph, 0, l)
	}
	for y, line := range lines {
		if y >= tg.Height {
			break
		}
		x := 0
		state := -1
		rest := line
		for rest != "" {
			cluster, next, w, newState := uniseg.FirstGraphemeClusterInString(rest, state)
			state = newState
			rest = next
			if w <= 0 {
				continue
			}
			if w > 2 {
				w = 2
			}
			if cluster != " " && x+w <= tg.Width {
				g := Glyph{X: x, Y: y, Width: uint8(w), Index: len(tg.Glyphs)}
				if utf8.RuneCountInString(cluster) == 1 {
					g.Rune, _ = utf8.DecodeRuneInString(cluster)
				} else {
					g.Extra = cluster
				}
				tg.Glyphs = append(tg.Glyphs, g)
			}
			x += w
		}
	}
	return tg
}

// sanitizeTarget normalizes line endings, expands tabs, and strips controls.
func sanitizeTarget(text string) string {
	out := make([]byte, 0, len(text))
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				continue
			}
			out = append(out, '\n')
		case '\n':
			out = append(out, '\n')
		case '\t':
			out = append(out, ' ', ' ', ' ', ' ')
		default:
			if c < 0x20 || c == 0x7f {
				continue
			}
			out = append(out, c)
		}
	}
	return string(out)
}

// lineWidth returns the display width of line in cells, clamping clusters
// wider than two cells so measurement matches ParseTarget emission.
func lineWidth(line string) int {
	x := 0
	state := -1
	for rest := line; rest != ""; {
		var w int
		_, rest, w, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if w <= 0 {
			continue
		}
		if w > 2 {
			w = 2
		}
		x += w
	}
	return x
}
