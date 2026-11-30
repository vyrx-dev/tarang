package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func TestHighlightCompletionAndFinal(t *testing.T) {
	p := tarang.New("amit",
		effects.Highlight(effects.WithHighlightDuration(400*time.Millisecond)),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithMaxStep(200*time.Millisecond),
	)
	p.Advance(200 * time.Millisecond)
	if p.Done() {
		t.Fatal("finished before the duration elapsed")
	}
	for !p.Done() {
		p.Advance(100 * time.Millisecond)
	}
	batchACheckFinal(t, p, "amit")

	buf := make([]byte, 0, 1<<10)
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	})
	if allocs != 0 {
		t.Fatalf("Highlight allocs = %v, want 0", allocs)
	}
}

func TestHighlightEmptyText(t *testing.T) {
	batchACheckEmpty(t, effects.Highlight())
}

func TestHighlightDeterminismAndReset(t *testing.T) {
	newFX := func() tarang.Effect {
		return effects.Highlight(effects.WithHighlightDuration(600 * time.Millisecond))
	}
	batchACheckDeterminism(t, newFX)
	batchACheckReset(t, newFX)
}

func TestHighlightWideGlyphs(t *testing.T) {
	batchACheckWide(t, func() tarang.Effect {
		return effects.Highlight(effects.WithHighlightDuration(400 * time.Millisecond))
	})
}

func TestHighlightOptions(t *testing.T) {
	t.Run("non-positive duration keeps default", func(t *testing.T) {
		fx := effects.Highlight(effects.WithHighlightDuration(0))
		f := tarang.NewFrame(2, 1)
		fx.Init(tarang.ParseTarget("ab", 2, 1), 1)
		if _, dn := fx.Step(1199*time.Millisecond, f); dn {
			t.Fatal("finished before the 1200ms default duration")
		}
		if _, dn := fx.Step(time.Millisecond, f); !dn {
			t.Fatal("did not finish at the 1200ms default duration")
		}
	})

	t.Run("highlight color reaches the band", func(t *testing.T) {
		p := tarang.New("x",
			effects.Highlight(
				effects.WithHighlightDuration(time.Second),
				effects.WithHighlightColor(tarang.RGB(1, 2, 3)),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		p.Advance(90 * time.Millisecond)
		if !strings.Contains(p.View(), "38;2;1;2;3") {
			t.Fatalf("band view = %q, want the custom highlight color", p.View())
		}
	})

	t.Run("direction moves the band", func(t *testing.T) {
		left := tarang.New("ab",
			effects.Highlight(
				effects.WithHighlightDuration(time.Second),
				effects.WithHighlightDirection(effects.LeftToRight),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		left.Advance(90 * time.Millisecond)
		if left.Frame().At(0, 0).Style.Attr&tarang.AttrBold == 0 {
			t.Fatal("left-to-right band did not reach the first glyph")
		}
		if left.Frame().At(1, 0).Style.Attr&tarang.AttrBold != 0 {
			t.Fatal("left-to-right band reached the last glyph too early")
		}

		right := tarang.New("ab",
			effects.Highlight(
				effects.WithHighlightDuration(time.Second),
				effects.WithHighlightDirection(effects.RightToLeft),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		right.Advance(90 * time.Millisecond)
		if right.Frame().At(0, 0).Style.Attr&tarang.AttrBold != 0 {
			t.Fatal("right-to-left band reached the first glyph too early")
		}
		if right.Frame().At(1, 0).Style.Attr&tarang.AttrBold == 0 {
			t.Fatal("right-to-left band did not reach the last glyph")
		}
	})

	t.Run("width clamps above one", func(t *testing.T) {
		narrow := tarang.New("ab",
			effects.Highlight(effects.WithHighlightDuration(time.Second)),
			tarang.WithMaxStep(2*time.Second),
		)
		wide := tarang.New("ab",
			effects.Highlight(
				effects.WithHighlightDuration(time.Second),
				effects.WithHighlightWidth(2),
			),
			tarang.WithMaxStep(2*time.Second),
		)
		narrow.Advance(450 * time.Millisecond)
		wide.Advance(450 * time.Millisecond)
		if narrow.Frame().At(0, 0).Style.Attr&tarang.AttrBold != 0 {
			t.Fatal("default band unexpectedly reached the first glyph")
		}
		if wide.Frame().At(0, 0).Style.Attr&tarang.AttrBold == 0 {
			t.Fatal("clamped wide band did not reach the first glyph")
		}
	})

	t.Run("empty gradient settles unstyled", func(t *testing.T) {
		p := tarang.New("ab",
			effects.Highlight(
				effects.WithHighlightDuration(100*time.Millisecond),
				effects.WithHighlightGradient(tarang.Gradient{}),
			),
			tarang.WithMaxStep(200*time.Millisecond),
		)
		for !p.Done() {
			p.Advance(100 * time.Millisecond)
		}
		if got := p.View(); got != "ab" {
			t.Fatalf("final view = %q, want %q", got, "ab")
		}
	})
}

func BenchmarkHighlight80x24(b *testing.B) {
	text := benchGrid(80, 24)
	p := tarang.New(text, effects.Highlight(), tarang.WithSize(80, 24))
	buf := make([]byte, 0, 1<<20)

	b.ReportAllocs()
	for b.Loop() {
		p.Reset()
		p.Advance(33 * time.Millisecond)
		buf = p.AppendANSI(buf[:0])
	}
}
