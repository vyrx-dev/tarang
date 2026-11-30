package tarang_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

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
	}
}

// advanceDegraded drives a player to completion with fixed steps.
func advanceDegraded(t *testing.T, p *tarang.Player) {
	t.Helper()
	const step = 100 * time.Millisecond
	for range 100 {
		if p.Done() {
			return
		}
		p.Advance(step)
	}
	t.Fatalf("player did not finish after 100 steps of %v", step)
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
			if view := p.View(); strings.Contains(view, "\x1b") {
				t.Fatalf("NO_COLOR View() = %q, want no escape sequences", view)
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
