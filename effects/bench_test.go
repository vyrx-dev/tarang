package effects_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// benchPattern is a 10-column line of six narrow ASCII runes, two wide CJK
// glyphs, and one two-wide ZWJ cluster, so every step exercises narrow, wide,
// and multi-rune cell paths.
const (
	benchPattern   = "ab你好👨‍👩‍👧‍👦cd"
	benchLineWidth = 10
)

func benchGrid(width, height int) string {
	line := strings.Repeat(benchPattern, width/benchLineWidth)
	if rem := width % benchLineWidth; rem > 0 {
		line += strings.Repeat("x", rem)
	}
	return strings.Repeat(line+"\n", height-1) + line
}

// benchEffects returns the matrix catalog with ColorShift looping so its
// steady-state cost is measured instead of its one-shot finish.
func benchEffects() []effectCase {
	cases := matrixEffects()
	for i := range cases {
		if cases[i].name == "colorshift" {
			cases[i].new = func() tarang.Effect {
				return effects.ColorShift(effects.WithColorShiftLoop(true))
			}
		}
	}
	return cases
}

func benchmarkEffectStep(b *testing.B, width, height int) {
	b.Helper()
	text := benchGrid(width, height)
	for _, tc := range benchEffects() {
		b.Run(tc.name, func(b *testing.B) {
			p := tarang.New(text, tc.new(), tarang.WithSize(width, height), tarang.WithSeed(1))
			dst := make([]byte, 0, 1<<20)

			b.ReportAllocs()
			for b.Loop() {
				if p.Done() {
					p.Reset()
				}
				p.Advance(16 * time.Millisecond)
				dst = p.AppendANSI(dst[:0])
			}
		})
	}
}

func BenchmarkEffectStep80x24(b *testing.B) {
	benchmarkEffectStep(b, 80, 24)
}

func BenchmarkEffectStep200x60(b *testing.B) {
	benchmarkEffectStep(b, 200, 60)
}
