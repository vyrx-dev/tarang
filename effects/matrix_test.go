package effects_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

var updateGolden = flag.Bool("update", false, "update golden files")

const (
	matrixText     = "amit"
	matrixStep     = 100 * time.Millisecond
	matrixMaxSteps = 300
)

// effectCase pairs a human-readable name with a fresh effect constructor so
// every matrix subtest gets independent state.
type effectCase struct {
	name string
	new  func() tarang.Effect
}

func matrixEffects() []effectCase {
	return []effectCase{
		{"typewriter", func() tarang.Effect { return effects.Typewriter() }},
		{"wipe", func() tarang.Effect { return effects.Wipe() }},
		{"slide", func() tarang.Effect { return effects.Slide() }},
		{"decrypt", func() tarang.Effect { return effects.Decrypt() }},
		{"rain", func() tarang.Effect { return effects.Rain() }},
		{"waves", func() tarang.Effect { return effects.Waves() }},
		{"colorshift", func() tarang.Effect {
			return effects.ColorShift(effects.WithColorShiftLoop(false))
		}},
		{"beams", func() tarang.Effect { return effects.Beams() }},
		{"binarypath", func() tarang.Effect { return effects.BinaryPath() }},
		{"blackhole", func() tarang.Effect { return effects.Blackhole() }},
		{"bouncyballs", func() tarang.Effect { return effects.BouncyBalls() }},
		{"bubbles", func() tarang.Effect { return effects.Bubbles() }},
		{"burn", func() tarang.Effect { return effects.Burn() }},
		{"crumble", func() tarang.Effect { return effects.Crumble() }},
		{"errorcorrect", func() tarang.Effect { return effects.ErrorCorrect() }},
		{"expand", func() tarang.Effect { return effects.Expand() }},
		{"fireworks", func() tarang.Effect { return effects.Fireworks() }},
		{"highlight", func() tarang.Effect { return effects.Highlight() }},
		{"laseretch", func() tarang.Effect { return effects.LaserEtch() }},
		{"matrix", func() tarang.Effect { return effects.Matrix() }},
		{"middleout", func() tarang.Effect { return effects.MiddleOut() }},
		{"orbitingvolley", func() tarang.Effect { return effects.OrbitingVolley() }},
		{"overflow", func() tarang.Effect { return effects.Overflow() }},
		{"pour", func() tarang.Effect { return effects.Pour() }},
		{"print", func() tarang.Effect { return effects.Print() }},
		{"randomsequence", func() tarang.Effect { return effects.RandomSequence() }},
		{"rings", func() tarang.Effect { return effects.Rings() }},
		{"scattered", func() tarang.Effect { return effects.Scattered() }},
		{"slice", func() tarang.Effect { return effects.Slice() }},
		{"smoke", func() tarang.Effect { return effects.Smoke() }},
		{"spotlights", func() tarang.Effect { return effects.Spotlights() }},
		{"spray", func() tarang.Effect { return effects.Spray() }},
		{"swarm", func() tarang.Effect { return effects.Swarm() }},
		{"sweep", func() tarang.Effect { return effects.Sweep() }},
		{"synthgrid", func() tarang.Effect { return effects.SynthGrid() }},
		{"thunderstorm", func() tarang.Effect { return effects.Thunderstorm() }},
		{"unstable", func() tarang.Effect { return effects.Unstable() }},
		{"vhstape", func() tarang.Effect { return effects.VHSTape() }},
	}
}

func matrixCombinators() []effectCase {
	return []effectCase{
		{"sequence", func() tarang.Effect {
			return tarang.Sequence(effects.Wipe(), effects.ColorShift())
		}},
		{"parallel", func() tarang.Effect {
			return tarang.Parallel(effects.Slide(), effects.ColorShift())
		}},
	}
}

func newMatrixPlayer(text string, fx tarang.Effect, opts ...tarang.Option) *tarang.Player {
	return tarang.New(text, fx, append([]tarang.Option{tarang.WithSeed(1)}, opts...)...)
}

func driveToDone(t *testing.T, p *tarang.Player) {
	t.Helper()
	for range matrixMaxSteps {
		if p.Done() {
			return
		}
		p.Advance(matrixStep)
	}
	if !p.Done() {
		t.Fatalf("effect did not finish within %d steps of %v", matrixMaxSteps, matrixStep)
	}
}

// checkWideCellInvariant asserts every cell is a coherent narrow cell, wide
// lead with its continuation partner, or a continuation owned by a wide lead.
func checkWideCellInvariant(t *testing.T, f *tarang.Frame) {
	t.Helper()
	w, h := f.Width(), f.Height()
	for y := range h {
		for x := range w {
			c := f.At(x, y)
			switch c.Width {
			case 0:
				if x == 0 || f.At(x-1, y).Width != 2 {
					t.Fatalf("orphan continuation cell at (%d,%d)", x, y)
				}
			case 1:
				if c.Rune == 0 && c.Extra == "" {
					t.Fatalf("narrow cell at (%d,%d) has no content", x, y)
				}
			case 2:
				if x+1 >= w || f.At(x+1, y).Width != 0 {
					t.Fatalf("wide lead at (%d,%d) lacks a continuation partner", x, y)
				}
			default:
				t.Fatalf("cell at (%d,%d) has width %d, want 0..2", x, y, c.Width)
			}
		}
	}
}

func TestEffectMatrix(t *testing.T) {
	t.Run("empty text terminates", func(t *testing.T) {
		for _, tc := range matrixEffects() {
			t.Run(tc.name, func(t *testing.T) {
				p := newMatrixPlayer("", tc.new())
				driveToDone(t, p)
				if got := p.View(); got != "" {
					t.Fatalf("View() = %q, want empty output", got)
				}
				if p.Advance(matrixStep) {
					t.Fatal("Advance after empty-text completion reported a change")
				}
				if !p.Done() {
					t.Fatal("Done() = false after empty-text completion")
				}
			})
		}
	})

	t.Run("final frame matches static target", func(t *testing.T) {
		texts := []struct {
			name string
			text string
		}{
			{"single rune", "a"},
			{"wide cjk", "你好"},
			{"combining mark", "e\u0301"},
			{"zwj emoji", "👨‍👩‍👧‍👦"},
		}
		for _, tc := range matrixEffects() {
			for _, text := range texts {
				t.Run(tc.name+"/"+text.name, func(t *testing.T) {
					p := newMatrixPlayer(text.text, tc.new())
					driveToDone(t, p)
					want := tarang.New(text.text, nil).Frame().PlainString()
					if got := p.Frame().PlainString(); got != want {
						t.Fatalf("final plain = %q, want %q", got, want)
					}
					checkWideCellInvariant(t, p.Frame())
				})
			}
		}
	})

	t.Run("tiny bounds", func(t *testing.T) {
		bounds := []struct {
			name string
			w, h int
		}{
			{"natural", 0, 0},
			{"1x1", 1, 1},
			{"2x1", 2, 1},
		}
		for _, tc := range matrixEffects() {
			for _, b := range bounds {
				t.Run(tc.name+"/"+b.name, func(t *testing.T) {
					p := newMatrixPlayer("你好a", tc.new(), tarang.WithSize(b.w, b.h))
					checkWideCellInvariant(t, p.Frame())
					for range matrixMaxSteps {
						if p.Done() {
							break
						}
						p.Advance(matrixStep)
						checkWideCellInvariant(t, p.Frame())
					}
					if !p.Done() {
						t.Fatalf("effect did not finish within %d steps of %v", matrixMaxSteps, matrixStep)
					}
					want := tarang.New("你好a", nil, tarang.WithSize(b.w, b.h)).Frame().PlainString()
					if got := p.Frame().PlainString(); got != want {
						t.Fatalf("final plain = %q, want %q", got, want)
					}
					if w, h := p.Size(); w != p.Frame().Width() || h != p.Frame().Height() {
						t.Fatalf("Size() = (%d,%d), frame = (%d,%d)", w, h, p.Frame().Width(), p.Frame().Height())
					}
				})
			}
		}
	})

	t.Run("resize and reset are reproducible", func(t *testing.T) {
		for _, tc := range matrixEffects() {
			t.Run(tc.name, func(t *testing.T) {
				p := newMatrixPlayer(matrixText, tc.new())
				p.Advance(3 * matrixStep)
				p.Resize(5, 2)
				if p.Done() {
					t.Fatal("Done() = true after a mid-animation Resize")
				}
				checkWideCellInvariant(t, p.Frame())

				advance := func() {
					for range 4 {
						p.Advance(matrixStep)
					}
					checkWideCellInvariant(t, p.Frame())
				}
				advance()
				first, firstDone := p.View(), p.Done()

				p.Reset()
				if p.Done() {
					t.Fatal("Done() = true immediately after Reset")
				}
				advance()
				if got := p.View(); got != first {
					t.Fatalf("view after Reset = %q, want the pre-Reset view %q", got, first)
				}
				if got := p.Done(); got != firstDone {
					t.Fatalf("Done() after Reset = %v, want %v", got, firstDone)
				}
			})
		}
	})

	t.Run("advance after done is inert", func(t *testing.T) {
		for _, tc := range matrixEffects() {
			t.Run(tc.name, func(t *testing.T) {
				p := newMatrixPlayer(matrixText, tc.new())
				driveToDone(t, p)
				before := string(p.AppendANSI(nil))
				plain := p.Frame().PlainString()
				for _, dt := range []time.Duration{matrixStep, 0, -matrixStep, time.Hour} {
					if p.Advance(dt) {
						t.Fatalf("Advance(%v) after Done reported a change", dt)
					}
				}
				if got := string(p.AppendANSI(nil)); got != before {
					t.Fatal("frame mutated by Advance after Done")
				}
				if got := p.Frame().PlainString(); got != plain {
					t.Fatalf("plain frame after Done = %q, want %q", got, plain)
				}
			})
		}
	})

	t.Run("combinators complete", func(t *testing.T) {
		for _, tc := range matrixCombinators() {
			t.Run(tc.name, func(t *testing.T) {
				p := newMatrixPlayer(matrixText, tc.new())
				driveToDone(t, p)
				if got := p.Frame().PlainString(); got != matrixText {
					t.Fatalf("final plain = %q, want %q", got, matrixText)
				}
				checkWideCellInvariant(t, p.Frame())
			})
		}
	})

	t.Run("golden", func(t *testing.T) {
		got := buildMatrixGolden(t)
		path := filepath.Join("testdata", "all_effects_amit.golden")
		if *updateGolden {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("create golden dir: %v", err)
			}
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatalf("write golden: %v", err)
			}
			return
		}

		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read golden %s: %v (run go test -run TestEffectMatrix -update)", path, err)
		}
		if string(want) != got {
			t.Fatalf("golden mismatch for %s\n got:\n%s\nwant:\n%s", path, got, want)
		}
	})
}

// buildMatrixGolden renders the shared t=0/500/1000/1500/2000ms timeline for
// every effect, plus a final t=done snapshot for effects whose authentic
// default duration exceeds 2000ms.
func buildMatrixGolden(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# tarang effect matrix golden: seed=1, text=\"amit\", truecolor\n")
	for _, tc := range matrixEffects() {
		p := newMatrixPlayer(matrixText, tc.new(), tarang.WithMaxStep(2*time.Second))
		elapsed := time.Duration(0)
		for _, advance := range []time.Duration{0, 500 * time.Millisecond, 500 * time.Millisecond, 500 * time.Millisecond, 500 * time.Millisecond} {
			if advance > 0 {
				p.Advance(advance)
				elapsed += advance
			}
			fmt.Fprintf(&b, "%s t=%s %q\n", tc.name, elapsed, p.View())
		}
		if !p.Done() {
			for range 60 {
				if p.Done() {
					break
				}
				p.Advance(500 * time.Millisecond)
			}
			if !p.Done() {
				t.Fatalf("%s: golden timeline did not finish within 32s", tc.name)
			}
			fmt.Fprintf(&b, "%s t=done %q\n", tc.name, p.View())
		}
	}
	return b.String()
}

func TestEffectsZeroAlloc(t *testing.T) {
	line := strings.Repeat("x", 80)
	text := strings.Repeat(line+"\n", 23) + line

	cases := append(matrixEffects(), matrixCombinators()...)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newMatrixPlayer(text, tc.new(), tarang.WithSize(80, 24))
			buf := make([]byte, 0, 1<<20)
			allocs := testing.AllocsPerRun(20, func() {
				p.Reset()
				p.Advance(33 * time.Millisecond)
				buf = p.AppendANSI(buf[:0])
			})
			if allocs != 0 {
				t.Fatalf("%s Advance+AppendANSI allocs/op = %v, want 0", tc.name, allocs)
			}
			if len(buf) == 0 {
				t.Fatal("AppendANSI produced no output")
			}
		})
	}
}
