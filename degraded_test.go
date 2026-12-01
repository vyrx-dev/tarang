package tarang_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// hasColorEscape reports whether s contains an SGR sequence that sets or
// resets a foreground or background color. ProfileNone preserves attributes
// per no-color.org, so attribute-only SGR sequences are not color escapes.
func hasColorEscape(s string) bool {
	for i := 0; i < len(s); {
		if s[i] != 0x1b || i+1 >= len(s) || s[i+1] != '[' {
			i++
			continue
		}
		end := strings.IndexByte(s[i+2:], 'm')
		if end < 0 {
			return true
		}
		end += i + 2
		for field := range strings.SplitSeq(s[i+2:end], ";") {
			n, err := strconv.Atoi(field)
			if err != nil {
				continue
			}
			if n == 38 || n == 48 || n == 39 || n == 49 ||
				(n >= 30 && n <= 37) || (n >= 40 && n <= 47) ||
				(n >= 90 && n <= 97) || (n >= 100 && n <= 107) {
				return true
			}
		}
		i = end + 1
	}
	return false
}

const degradedText = "amit"

type degradedEffect struct {
	name string
	new  func() tarang.Effect
}

func degradedEffects() []degradedEffect {
	return []degradedEffect{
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

// advanceDegraded drives a player to completion with fixed steps.
func advanceDegraded(t *testing.T, p *tarang.Player) {
	t.Helper()
	const (
		step  = 100 * time.Millisecond
		limit = 400
	)
	for range limit {
		if p.Done() {
			return
		}
		p.Advance(step)
	}
	t.Fatalf("player did not finish after %d steps of %v", limit, step)
}

func TestDegradedNOColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("REDUCED_MOTION", "")
	t.Setenv("TERM", "xterm-256color")

	for _, fx := range degradedEffects() {
		t.Run(fx.name, func(t *testing.T) {
			p := tarang.New(degradedText, fx.new(), tarang.FromEnv())
			if p.Done() {
				t.Fatal("NO_COLOR must not stop the animation")
			}
			if view := p.View(); hasColorEscape(view) {
				t.Fatalf("NO_COLOR View() = %q, want no color escapes", view)
			}
			advanceDegraded(t, p)
			if got := p.View(); got != degradedText {
				t.Fatalf("final View() = %q, want %q", got, degradedText)
			}
		})
	}
}

func TestDegradedReducedMotion(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("REDUCED_MOTION", "1")
	t.Setenv("TERM", "xterm-256color")

	for _, fx := range degradedEffects() {
		t.Run(fx.name, func(t *testing.T) {
			p := tarang.New(degradedText, fx.new(), tarang.FromEnv())
			if !p.Done() {
				t.Fatal("REDUCED_MOTION must finish immediately")
			}
			if got := p.View(); got != degradedText {
				t.Fatalf("View() = %q, want %q", got, degradedText)
			}
			if strings.Contains(p.View(), "\x1b") {
				t.Fatalf("reduced-motion View() = %q, want no escape sequences", p.View())
			}
			if p.Advance(time.Second) {
				t.Fatal("Advance after reduced-motion completion returned true")
			}
		})
	}
}

func TestDegradedTermDumb(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("REDUCED_MOTION", "")
	t.Setenv("TERM", "dumb")

	for _, fx := range degradedEffects() {
		t.Run(fx.name, func(t *testing.T) {
			p := tarang.New(degradedText, fx.new(), tarang.FromEnv())
			if !p.Done() {
				t.Fatal("TERM=dumb must finish immediately")
			}
			if got := p.View(); got != degradedText {
				t.Fatalf("View() = %q, want %q", got, degradedText)
			}
			if strings.Contains(p.View(), "\x1b") {
				t.Fatalf("TERM=dumb View() = %q, want no escape sequences", p.View())
			}
		})
	}
}

func TestDegradedOverridePrecedence(t *testing.T) {
	t.Run("color", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		t.Setenv("REDUCED_MOTION", "")
		t.Setenv("TERM", "xterm-256color")

		for _, fx := range degradedEffects() {
			t.Run(fx.name, func(t *testing.T) {
				p := tarang.New(degradedText, fx.new(), tarang.FromEnv(),
					tarang.WithColorProfile(tarang.ProfileTrueColor))
				if p.Done() {
					t.Fatal("explicit profile must keep the animation running")
				}
				advanceDegraded(t, p)
				if !strings.Contains(p.View(), "\x1b[38;2;") {
					t.Fatalf("View() = %q, want truecolor escapes", p.View())
				}
			})
		}
	})

	t.Run("motion", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		t.Setenv("REDUCED_MOTION", "1")
		t.Setenv("TERM", "xterm-256color")

		for _, fx := range degradedEffects() {
			t.Run(fx.name, func(t *testing.T) {
				p := tarang.New(degradedText, fx.new(), tarang.FromEnv(),
					tarang.WithReducedMotion(false))
				if p.Done() {
					t.Fatal("explicit motion must override REDUCED_MOTION")
				}
				advanceDegraded(t, p)
				if !strings.Contains(p.View(), "\x1b[38;2;") {
					t.Fatalf("View() = %q, want truecolor escapes", p.View())
				}
			})
		}
	})

	t.Run("all", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		t.Setenv("REDUCED_MOTION", "1")
		t.Setenv("TERM", "dumb")

		for _, fx := range degradedEffects() {
			t.Run(fx.name, func(t *testing.T) {
				p := tarang.New(degradedText, fx.new(), tarang.FromEnv(),
					tarang.WithColorProfile(tarang.ProfileTrueColor),
					tarang.WithReducedMotion(false))
				if p.Done() {
					t.Fatal("explicit options must override every environment hint")
				}
				advanceDegraded(t, p)
				if !strings.Contains(p.View(), "\x1b[38;2;") {
					t.Fatalf("View() = %q, want truecolor escapes", p.View())
				}
			})
		}
	})
}
