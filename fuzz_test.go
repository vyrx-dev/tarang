package tarang_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// FuzzParseTarget checks the Target parsing invariants for arbitrary text.
func FuzzParseTarget(f *testing.F) {
	seeds := []string{
		"",
		"amit",
		"你好世界",
		"e\u0301",
		"👨‍👩‍👧‍👦",
		"\r\n\t\x00\x1b[31mhi",
		"\xff\xfe\xfd",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		tg := tarang.ParseTarget(text, 0, 0)
		if tg.Text != text {
			t.Fatalf("Target.Text = %q, want %q", tg.Text, text)
		}
		if tg.Width < 0 || tg.Height < 0 {
			t.Fatalf("Target size = (%d, %d), want non-negative", tg.Width, tg.Height)
		}

		for i, g := range tg.Glyphs {
			if g.Width != 1 && g.Width != 2 {
				t.Fatalf("glyph %d width = %d, want 1 or 2", i, g.Width)
			}
			if g.X < 0 || g.X+int(g.Width) > tg.Width {
				t.Fatalf("glyph %d x range [%d, %d) outside width %d", i, g.X, g.X+int(g.Width), tg.Width)
			}
			if g.Y < 0 || g.Y >= tg.Height {
				t.Fatalf("glyph %d y = %d outside height %d", i, g.Y, tg.Height)
			}
			if g.Index != i {
				t.Fatalf("glyph %d index = %d, want %d", i, g.Index, i)
			}
			if g.Extra == "" && g.Rune == 0 {
				t.Fatalf("glyph %d has neither Rune nor Extra", i)
			}
			if g.Extra != "" && g.Rune != 0 {
				t.Fatalf("glyph %d has both Rune %q and Extra %q", i, g.Rune, g.Extra)
			}
			if g.Rune != 0 && isControlRune(g.Rune) {
				t.Fatalf("glyph %d contains control rune %#U", i, g.Rune)
			}
			for _, r := range g.Extra {
				if isControlRune(r) {
					t.Fatalf("glyph %d extra %q contains control rune %#U", i, g.Extra, r)
				}
			}
		}
	})
}

func isControlRune(r rune) bool {
	return r < 0x20 || r == 0x7f
}

// FuzzRenderANSI checks ANSI emission and wide-cell pairing for arbitrary
// frames.
func FuzzRenderANSI(f *testing.F) {
	f.Add("amit", 8, 2, 255, 0, 128, 0, 0)
	f.Add("你好世界\n👨‍👩‍👧‍👦", 16, 3, 56, 189, 248, 0, 1)
	f.Add("e\u0301\n\t\x00\x1b[31mhi", 32, 4, 10, 20, 30, 31, 3)
	f.Add("\xff\xfe\xfd", 0, 0, 0, 0, 0, 0, 0)

	f.Fuzz(func(t *testing.T, text string, w, h, fgR, fgG, fgB, attr, profile int) {
		if len(text) > 256 {
			text = text[:256]
		}
		w = int(uint(w) % 65)
		h = int(uint(h) % 17)
		style := tarang.Style{
			FG:   tarang.RGB(uint8(fgR), uint8(fgG), uint8(fgB)),
			BG:   tarang.RGB(uint8(fgB), uint8(fgR), uint8(fgG)),
			Attr: tarang.Attr(attr) & (tarang.AttrBold | tarang.AttrDim | tarang.AttrItalic | tarang.AttrUnderline | tarang.AttrReverse),
		}
		prof := tarang.ColorProfile(uint(profile) % 4)

		tg := tarang.ParseTarget(text, w, h)
		frame := tarang.NewFrame(tg.Width, tg.Height)
		frame.Clear(style)
		for _, g := range tg.Glyphs {
			frame.SetGlyph(g.X, g.Y, g, style)
		}

		got := string(frame.AppendANSI(nil, prof))
		assertSGRTerminated(t, got)
		if prof == tarang.ProfileNone && style.Attr == 0 && strings.Contains(got, "\x1b") {
			t.Fatalf("ProfileNone without attrs emitted escapes: %q", got)
		}
		assertWideContinuations(t, frame)
	})
}

// assertSGRTerminated verifies every line with an SGR sequence ends with a
// reset, so styled lines never bleed into the next line.
func assertSGRTerminated(t *testing.T, rendered string) {
	t.Helper()
	for i, line := range strings.Split(rendered, "\n") {
		if !strings.Contains(line, "\x1b[") {
			continue
		}
		last := ""
		for j := 0; j < len(line); {
			if line[j] != '\x1b' || j+1 >= len(line) || line[j+1] != '[' {
				j++
				continue
			}
			k := j + 2
			for k < len(line) && (line[k] == ';' || (line[k] >= '0' && line[k] <= '9')) {
				k++
			}
			if k < len(line) && line[k] == 'm' {
				last = line[j : k+1]
				j = k + 1
				continue
			}
			j++
		}
		if last != "\x1b[0m" {
			t.Fatalf("line %d has unterminated SGR: %q (last %q)", i, line, last)
		}
	}
}

// assertWideContinuations verifies every wide glyph owns its following
// continuation cell, and every continuation belongs to a wide glyph.
func assertWideContinuations(t *testing.T, frame *tarang.Frame) {
	t.Helper()
	w, h := frame.Width(), frame.Height()
	for y := range h {
		for x := range w {
			c := frame.At(x, y)
			switch c.Width {
			case 0:
				if x == 0 || frame.At(x-1, y).Width != 2 {
					t.Fatalf("orphan continuation cell at (%d, %d)", x, y)
				}
			case 2:
				if x+1 >= w {
					t.Fatalf("wide cell at (%d, %d) has no continuation", x, y)
				}
				if next := frame.At(x+1, y); next.Width != 0 {
					t.Fatalf("wide cell at (%d, %d) followed by width %d", x, y, next.Width)
				}
			}
		}
	}
}

type fuzzEffect struct {
	name string
	new  func() tarang.Effect
}

func fuzzEffects() []fuzzEffect {
	return []fuzzEffect{
		{"typewriter", func() tarang.Effect { return effects.Typewriter() }},
		{"wipe", func() tarang.Effect { return effects.Wipe() }},
		{"slide", func() tarang.Effect { return effects.Slide() }},
		{"decrypt", func() tarang.Effect { return effects.Decrypt() }},
		{"rain", func() tarang.Effect { return effects.Rain() }},
		{"waves", func() tarang.Effect { return effects.Waves() }},
		{"colorshift", func() tarang.Effect { return effects.ColorShift() }},
	}
}

func fuzzTexts() []string {
	return []string{
		"",
		"amit",
		"你好世界",
		"e\u0301",
		"👨‍👩‍👧‍👦",
		"a\nb",
		"\t\x00hi",
	}
}

// FuzzPlayerLifecycle checks the Player state machine under arbitrary operation
// sequences.
func FuzzPlayerLifecycle(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0})
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11})
	f.Add([]byte{5, 0, 1, 2, 3, 4, 255, 128, 64, 32, 16, 8})

	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 512 {
			ops = ops[:512]
		}
		pos := 0
		next := func() byte {
			if pos >= len(ops) {
				return 0
			}
			b := ops[pos]
			pos++
			return b
		}

		effectList := fuzzEffects()
		textList := fuzzTexts()
		fx := effectList[int(next())%len(effectList)].new()
		p := tarang.New(textList[int(next())%len(textList)], fx, tarang.WithSeed(uint64(next())))

		for pos < len(ops) {
			switch next() % 6 {
			case 0:
				p.Advance(time.Duration(int8(next())) * time.Millisecond)
			case 1:
				p.Pause()
			case 2:
				p.Resume()
			case 3:
				p.Reset()
			case 4:
				p.Resize(int(next()%65)-8, int(next()%17)-2)
			case 5:
				p.SetText(textList[int(next())%len(textList)])
			}

			_ = p.View()
			_ = p.AppendANSI(nil)
			if p.Elapsed() < 0 {
				t.Fatalf("Elapsed() = %v, want non-negative", p.Elapsed())
			}
			if w, h := p.Size(); w < 0 || h < 0 {
				t.Fatalf("Size() = (%d, %d), want non-negative", w, h)
			}
			if p.Done() && p.Advance(time.Second) {
				t.Fatal("Advance after Done returned true")
			}
		}
	})
}
