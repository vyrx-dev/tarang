---
id: T02
title: Target Unicode parser and Frame SGR buffer
branch: feat/m1-target-frame
depends: [T01]
effort: max
parallel_safe: false
---
## Goal
Implement UAX #29/UAX #11 text parsing (`ParseTarget` via `rivo/uniseg`) and the flat, reusable 2D `Frame` cell buffer with wide-cell invariants and canonical zero-allocation ANSI SGR emission.

## Contract
`docs/ARCHITECTURE.md` §2.2, §2.3; ADR-0002; `docs/PERF-BUDGETS.md`.

## Files
- modify `go.mod`, `go.sum`: add `github.com/rivo/uniseg v0.4.7`
- create `target.go`: `Glyph`, `Target`, `ParseTarget`
- create `target_test.go`: acceptance tests below plus edge cases
- create `frame.go`: `Cell`, `Frame`, all methods per contract
- create `frame_test.go`: acceptance tests below, `TestFrameZeroAlloc`, and 80x24 / 200x60 benchmarks

## Behavior
1. `ParseTarget` edge cases:
   - `Target.Text` stores the original raw `text` input string unchanged.
   - `""` with `(0, 0)` -> `Target{Width: 0, Height: 0, Glyphs: nil, Text: ""}`.
   - `""` with `(10, 3)` -> `Target{Width: 10, Height: 3, Glyphs: nil, Text: ""}`.
   - `"a\r\nb\rc"` -> 3 lines (`y = 0, 1, 2`).
   - `"\tA"` -> `'A'` at `(4, 0)`, natural width `5`.
   - Wide CJK `"界"` at `x=0` has `Width: 2`; if `width == 1`, `"界"` does not fit (`0+2 > 1`) and is excluded from `Glyphs`.
   - Multi-rune grapheme `"e\u0301"` or `"👨‍👩‍👧‍👦"` sets `Rune: 0`, `Extra: cluster`, `Width: uint8(w)`.
   - Control runes (`\x00`, `\x07`, `\x1b`, `\x7f`) are stripped before segmentation so no raw escape bytes enter `Target`.
2. `Frame` methods and wide-cell invariants:
   - `At(x, y)` returns `Cell{}` when out of bounds. `SetRune(x, y, r, style)` writes `Cell{Rune: r, Width: 1, Style: style}`.
   - `Set` clamps `c.Width > 2` to `2`; cleared wide-cell partners become `Cell{Rune: ' ', Width: 1}` (zero style).
   - Setting a wide glyph (`Width == 2`) at `(0, 0)` writes `(0, 0)` and sets `(1, 0) = Cell{Width: 0}`.
   - Overwriting `(1, 0)` with `'x'` resets `(0, 0)` to `Cell{Rune: ' ', Width: 1}` (prevents orphaned half-wide glyph).
   - Overwriting `(0, 0)` with `'x'` resets `(1, 0)` to `Cell{Rune: ' ', Width: 1}`.
   - Setting a wide glyph at `(width-1, 0)` is a no-op (never overflows row).
   - `String(profile)` MUST reuse `f.scratch = f.AppendANSI(f.scratch[:0], profile)` and return `string(f.scratch)` (`<= 1 alloc` in steady state).
   - `PlainString()` emits plain cell text separated by `\n` (no trailing `\n`, skips `Width == 0`, empty cell `Rune == 0 && Extra == ""` emits `' '`).
3. `Frame.AppendANSI`:
   - Uses `strconv.AppendUint` and `utf8.AppendRune` directly into `dst`; never calls `fmt.Sprintf` or allocates strings.
   - Emits exact canonical SGR per `docs/ARCHITECTURE.md` §2.3, deduplicating FG/BG on the downgraded palette index under `ProfileANSI256`/`ProfileANSI16`.
   - Under `ProfileNone`, suppresses `FG`/`BG` while keeping `Attr`; when `Attr == 0`, emits zero `\x1b` bytes.
   - Under `ProfileANSI16`, FG indices `0..7` emit `30..37`, `8..15` emit `90..97`; BG indices `0..7` emit `40..47`, `8..15` emit `100..107`.
   - Resets `\x1b[0m` before `\n` and at end of frame whenever `cur != Style{}`.

## Acceptance tests
```go
// target_test.go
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
```

```go
// frame_test.go
package tarang

import (
	"bytes"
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
```

## Benchmarks and budgets
Implement in `frame_test.go` using `for b.Loop()`:
- `BenchmarkFrameAppendANSI80x24Uniform`: `0 allocs/op`, `<= 40,000 ns/op`
- `BenchmarkFrameAppendANSI80x24Gradient`: `0 allocs/op`, `<= 180,000 ns/op`
- `BenchmarkFrameAppendANSI200x60Gradient`: `0 allocs/op`, `<= 1,100,000 ns/op`

## Dependencies
`go get github.com/rivo/uniseg@v0.4.7`

## Commits
1. `feat(target): add Unicode grapheme Target parser via uniseg`: `go.mod`, `go.sum`, `target.go`, `target_test.go`
2. `feat(frame): add reusable cell grid and canonical ANSI SGR emitter`: `frame.go`, `frame_test.go`

## Verify
`go test . -run 'TestParseTarget|TestFrame' -race -count=1` passes; `go test -run='^$' -bench=BenchmarkFrame -benchmem .` reports `0 allocs/op`; `./scripts/gate.sh` passes.

## Out of scope
No `Effect`, `Player`, or other dependencies beyond `github.com/rivo/uniseg v0.4.7`.
