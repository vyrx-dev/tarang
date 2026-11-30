package tarang_test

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

func assertView(t *testing.T, p *tarang.Player, want string) {
	t.Helper()
	if got := p.View(); got != want {
		t.Fatalf("View() = %q, want %q", got, want)
	}
}

func assertSize(t *testing.T, p *tarang.Player, wantW, wantH int) {
	t.Helper()
	if w, h := p.Size(); w != wantW || h != wantH {
		t.Fatalf("Size() = (%d, %d), want (%d, %d)", w, h, wantW, wantH)
	}
}

func assertDone(t *testing.T, p *tarang.Player, want bool) {
	t.Helper()
	if got := p.Done(); got != want {
		t.Fatalf("Done() = %v, want %v", got, want)
	}
}

// plainTypewriter keeps output deterministic and escape-free.
func plainTypewriter(d time.Duration) tarang.Effect {
	return effects.Typewriter(
		effects.WithTypewriterDuration(d),
		effects.WithTypewriterCursor('_'),
		effects.WithTypewriterGradient(tarang.Gradient{}),
	)
}

func coloredTypewriter() tarang.Effect {
	return effects.Typewriter(effects.WithTypewriterDuration(800 * time.Millisecond))
}

func TestBlackboxEmptyText(t *testing.T) {
	t.Run("animated", func(t *testing.T) {
		p := tarang.New("", effects.Typewriter(), tarang.WithColorProfile(tarang.ProfileNone))
		assertDone(t, p, true)
		assertSize(t, p, 0, 0)
		assertView(t, p, "")
		if p.Advance(time.Second) {
			t.Fatal("Advance after empty-text completion reported a change")
		}
		if got := p.Elapsed(); got != 0 {
			t.Fatalf("Elapsed() = %v, want 0", got)
		}
	})

	t.Run("static", func(t *testing.T) {
		p := tarang.New("", nil)
		assertDone(t, p, true)
		assertSize(t, p, 0, 0)
		assertView(t, p, "")
		if got := p.Frame().PlainString(); got != "" {
			t.Fatalf("PlainString() = %q, want empty", got)
		}
	})

	t.Run("explicit size", func(t *testing.T) {
		p := tarang.New("", effects.Typewriter(), tarang.WithSize(3, 2), tarang.WithColorProfile(tarang.ProfileNone))
		assertDone(t, p, true)
		assertSize(t, p, 3, 2)
		assertView(t, p, "   \n   ")
	})
}

func TestBlackboxSingleRune(t *testing.T) {
	p := tarang.New("a", plainTypewriter(100*time.Millisecond), tarang.WithColorProfile(tarang.ProfileNone))
	assertDone(t, p, false)
	assertSize(t, p, 1, 1)
	assertView(t, p, "_")

	if p.Advance(50 * time.Millisecond) {
		t.Fatal("Advance before any reveal reported a change")
	}
	assertView(t, p, "_")
	if !p.Advance(50 * time.Millisecond) {
		t.Fatal("Advance at full duration reported no change")
	}
	assertDone(t, p, true)
	assertView(t, p, "a")
	if got := p.Elapsed(); got != 100*time.Millisecond {
		t.Fatalf("Elapsed() = %v, want 100ms", got)
	}

	static := tarang.New("a", nil)
	assertDone(t, static, true)
	assertSize(t, static, 1, 1)
	assertView(t, static, "a")
}

func TestBlackboxUnicodeGlyphs(t *testing.T) {
	t.Run("wide cjk", func(t *testing.T) {
		p := tarang.New("你好世界", plainTypewriter(800*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		assertSize(t, p, 8, 1)
		assertDone(t, p, false)
		assertView(t, p, "_       ")

		p.Advance(400 * time.Millisecond)
		assertView(t, p, "你好_   ")

		p.Advance(400 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "你好世界")

		f := p.Frame()
		if c := f.At(0, 0); c.Rune != '你' || c.Width != 2 {
			t.Fatalf("cell (0,0) = %+v, want rune 你 width 2", c)
		}
		if c := f.At(1, 0); c.Width != 0 {
			t.Fatalf("cell (1,0).Width = %d, want 0 (continuation)", c.Width)
		}
		if c := f.At(2, 0); c.Rune != '好' || c.Width != 2 {
			t.Fatalf("cell (2,0) = %+v, want rune 好 width 2", c)
		}
		if got := f.PlainString(); got != "你好世界" {
			t.Fatalf("PlainString() = %q, want %q", got, "你好世界")
		}
	})

	t.Run("combining mark", func(t *testing.T) {
		const text = "e\u0301"
		p := tarang.New(text, nil)
		assertSize(t, p, 1, 1)
		if c := p.Frame().At(0, 0); c.Extra != text || c.Rune != 0 || c.Width != 1 {
			t.Fatalf("cell (0,0) = %+v, want Extra %q width 1", c, text)
		}
		assertView(t, p, text)

		animated := tarang.New(text, plainTypewriter(100*time.Millisecond), tarang.WithColorProfile(tarang.ProfileNone))
		assertView(t, animated, "_")
		animated.Advance(100 * time.Millisecond)
		assertDone(t, animated, true)
		assertView(t, animated, text)
	})

	t.Run("zwj emoji", func(t *testing.T) {
		const family = "👨‍👩‍👧‍👦"
		p := tarang.New(family, nil)
		assertSize(t, p, 2, 1)
		if c := p.Frame().At(0, 0); c.Extra != family || c.Rune != 0 || c.Width != 2 {
			t.Fatalf("cell (0,0) = %+v, want the whole ZWJ cluster at width 2", c)
		}
		if c := p.Frame().At(1, 0); c.Width != 0 {
			t.Fatalf("cell (1,0).Width = %d, want 0 (continuation)", c.Width)
		}
		assertView(t, p, family)
	})

	t.Run("control bytes", func(t *testing.T) {
		p := tarang.New("\x1b[31mhi", nil, tarang.WithColorProfile(tarang.ProfileTrueColor))
		assertSize(t, p, 6, 1)
		assertDone(t, p, true)
		assertView(t, p, "[31mhi")
		if got := p.View(); strings.Contains(got, "\x1b") {
			t.Fatalf("View() = %q, want no control bytes from the input", got)
		}
	})
}

func TestBlackboxTinyBounds(t *testing.T) {
	t.Run("zero restores natural size", func(t *testing.T) {
		p := tarang.New("你a", nil, tarang.WithSize(0, 0))
		assertSize(t, p, 3, 1)
		assertView(t, p, "你a")

		empty := tarang.New("", nil, tarang.WithSize(0, 0))
		assertSize(t, empty, 0, 0)
		assertView(t, empty, "")
	})

	t.Run("1x1 clips wide rune", func(t *testing.T) {
		p := tarang.New("你", plainTypewriter(100*time.Millisecond),
			tarang.WithSize(1, 1), tarang.WithColorProfile(tarang.ProfileNone))
		assertSize(t, p, 1, 1)
		assertDone(t, p, true)
		assertView(t, p, " ")
		if got := p.Frame().PlainString(); got != " " {
			t.Fatalf("PlainString() = %q, want a single blank cell", got)
		}
	})

	t.Run("1x1 narrow rune", func(t *testing.T) {
		p := tarang.New("a", nil, tarang.WithSize(1, 1))
		assertSize(t, p, 1, 1)
		assertView(t, p, "a")
	})

	t.Run("2x1 fits exactly one wide rune", func(t *testing.T) {
		p := tarang.New("你好", plainTypewriter(100*time.Millisecond),
			tarang.WithSize(2, 1), tarang.WithColorProfile(tarang.ProfileNone))
		assertSize(t, p, 2, 1)
		assertDone(t, p, false)
		assertView(t, p, "_ ")

		p.Advance(100 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "你")
		if c := p.Frame().At(0, 0); c.Rune != '你' || c.Width != 2 {
			t.Fatalf("cell (0,0) = %+v, want rune 你 width 2", c)
		}
		if c := p.Frame().At(1, 0); c.Width != 0 {
			t.Fatalf("cell (1,0).Width = %d, want 0 (continuation)", c.Width)
		}
	})
}

func TestBlackboxResizeMidAnimation(t *testing.T) {
	t.Run("shrink", func(t *testing.T) {
		p := tarang.New("amit", plainTypewriter(800*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Advance(400 * time.Millisecond)
		assertView(t, p, "am_ ")

		p.Resize(2, 1)
		assertSize(t, p, 2, 1)
		assertDone(t, p, false)
		if got := p.Elapsed(); got != 0 {
			t.Fatalf("Elapsed() after Resize = %v, want 0", got)
		}
		assertView(t, p, "_ ")

		p.Advance(400 * time.Millisecond)
		assertView(t, p, "a_")
		p.Advance(400 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "am")
	})

	t.Run("grow", func(t *testing.T) {
		p := tarang.New("amit", plainTypewriter(800*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Advance(200 * time.Millisecond)
		assertView(t, p, "a_  ")

		p.Resize(8, 1)
		assertSize(t, p, 8, 1)
		assertDone(t, p, false)
		assertView(t, p, "_       ")

		p.Advance(400 * time.Millisecond)
		assertView(t, p, "am_     ")
		p.Advance(400 * time.Millisecond)
		assertView(t, p, "amit    ")
	})

	t.Run("paused state preserved", func(t *testing.T) {
		p := tarang.New("amit", plainTypewriter(800*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Pause()
		p.Resize(2, 1)
		if !p.Paused() {
			t.Fatal("Paused() = false after Resize")
		}
		if p.Advance(800 * time.Millisecond) {
			t.Fatal("paused player advanced after Resize")
		}
		p.Resume()
		p.Advance(800 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "am")
	})

	t.Run("finished player redraws statically", func(t *testing.T) {
		p := tarang.New("amit", plainTypewriter(100*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Advance(100 * time.Millisecond)
		assertDone(t, p, true)

		p.Resize(2, 1)
		assertDone(t, p, true)
		assertSize(t, p, 2, 1)
		assertView(t, p, "am")

		p.Resize(0, 0)
		assertSize(t, p, 4, 1)
		assertView(t, p, "amit")
	})
}

func TestBlackboxSetTextMidAnimation(t *testing.T) {
	t.Run("mid animation", func(t *testing.T) {
		p := tarang.New("amit", plainTypewriter(800*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Advance(400 * time.Millisecond)
		assertView(t, p, "am_ ")

		p.SetText("hi")
		assertSize(t, p, 2, 1)
		assertDone(t, p, false)
		if got := p.Elapsed(); got != 0 {
			t.Fatalf("Elapsed() after SetText = %v, want 0", got)
		}
		assertView(t, p, "_ ")

		p.Advance(400 * time.Millisecond)
		assertView(t, p, "h_")
		p.Advance(400 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "hi")
	})

	t.Run("after done", func(t *testing.T) {
		p := tarang.New("amit", plainTypewriter(800*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Advance(800 * time.Millisecond)
		assertDone(t, p, true)

		p.SetText("go")
		assertDone(t, p, false)
		assertSize(t, p, 2, 1)
		assertView(t, p, "_ ")

		p.Advance(800 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "go")
	})

	t.Run("explicit size preserved", func(t *testing.T) {
		p := tarang.New("ab", plainTypewriter(800*time.Millisecond),
			tarang.WithSize(3, 1), tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.SetText("abcdef")
		assertSize(t, p, 3, 1)
		p.Advance(800 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "abc")
	})

	t.Run("empty text finishes", func(t *testing.T) {
		p := tarang.New("hi", plainTypewriter(100*time.Millisecond),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		p.Advance(100 * time.Millisecond)
		p.SetText("")
		assertDone(t, p, true)
		assertSize(t, p, 0, 0)
		assertView(t, p, "")
	})

	t.Run("reduced motion stays static", func(t *testing.T) {
		p := tarang.New("ab", plainTypewriter(800*time.Millisecond),
			tarang.WithReducedMotion(true), tarang.WithColorProfile(tarang.ProfileNone))
		assertDone(t, p, true)
		assertView(t, p, "ab")

		p.SetText("xy")
		assertDone(t, p, true)
		assertSize(t, p, 2, 1)
		assertView(t, p, "xy")
	})
}

func TestBlackboxAdvanceAfterDone(t *testing.T) {
	p := tarang.New("ab", plainTypewriter(100*time.Millisecond),
		tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
	p.Advance(100 * time.Millisecond)
	assertDone(t, p, true)

	view := p.View()
	elapsed := p.Elapsed()
	for _, dt := range []time.Duration{time.Second, 0, -time.Second} {
		if p.Advance(dt) {
			t.Fatalf("Advance(%v) after Done reported a change", dt)
		}
	}
	if got := p.Elapsed(); got != elapsed {
		t.Fatalf("Elapsed() = %v after post-Done advances, want %v", got, elapsed)
	}
	if got := p.View(); got != view {
		t.Fatalf("View() = %q after post-Done advances, want %q", got, view)
	}
	if !p.Done() {
		t.Fatal("Done() = false after post-Done advances")
	}
}

func TestBlackboxAdvanceNonPositiveAndPause(t *testing.T) {
	p := tarang.New("ab", plainTypewriter(100*time.Millisecond), tarang.WithColorProfile(tarang.ProfileNone))
	if p.Advance(0) {
		t.Fatal("Advance(0) reported a change")
	}
	if p.Advance(-time.Millisecond) {
		t.Fatal("Advance(negative) reported a change")
	}
	if got := p.Elapsed(); got != 0 {
		t.Fatalf("Elapsed() = %v, want 0", got)
	}

	p.Pause()
	assertView(t, p, "_ ")
	if p.Advance(100 * time.Millisecond) {
		t.Fatal("paused player advanced")
	}
	if got := p.Elapsed(); got != 0 {
		t.Fatalf("Elapsed() while paused = %v, want 0", got)
	}

	p.Resume()
	if !p.Advance(100 * time.Millisecond) {
		t.Fatal("resumed player reported no change")
	}
	assertDone(t, p, true)
	assertView(t, p, "ab")
}

func TestBlackboxColorProfiles(t *testing.T) {
	newPlayer := func(profile tarang.ColorProfile) *tarang.Player {
		return tarang.New("ab", effects.Typewriter(
			effects.WithTypewriterDuration(100*time.Millisecond),
			effects.WithTypewriterCursor(0),
			effects.WithTypewriterGradient(tarang.NewGradient(
				tarang.RGB(255, 0, 0),
				tarang.RGB(0, 0, 255),
			)),
		), tarang.WithColorProfile(profile), tarang.WithMaxStep(time.Second))
	}

	cases := []struct {
		name    string
		profile tarang.ColorProfile
		want    string
	}{
		{"truecolor", tarang.ProfileTrueColor, "\x1b[38;2;255;0;0ma\x1b[38;2;0;0;255mb\x1b[0m"},
		{"ansi256", tarang.ProfileANSI256, "\x1b[38;5;196ma\x1b[38;5;21mb\x1b[0m"},
		{"ansi16", tarang.ProfileANSI16, "\x1b[91ma\x1b[94mb\x1b[0m"},
		{"none", tarang.ProfileNone, "ab"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlayer(tc.profile)
			p.Advance(100 * time.Millisecond)
			assertDone(t, p, true)
			assertView(t, p, tc.want)
			if tc.profile == tarang.ProfileNone && strings.Contains(p.View(), "\x1b") {
				t.Fatalf("ProfileNone View() = %q, want no escape sequences", p.View())
			}
		})
	}
}

func TestBlackboxEffectCompositionWithNil(t *testing.T) {
	t.Run("sequence", func(t *testing.T) {
		p := tarang.New("ab", tarang.Sequence(plainTypewriter(100*time.Millisecond), nil),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		assertView(t, p, "_ ")
		p.Advance(100 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "ab")

		p.Reset()
		assertDone(t, p, false)
		assertView(t, p, "_ ")
	})

	t.Run("parallel", func(t *testing.T) {
		p := tarang.New("ab", tarang.Parallel(plainTypewriter(100*time.Millisecond), nil),
			tarang.WithColorProfile(tarang.ProfileNone), tarang.WithMaxStep(time.Second))
		assertView(t, p, "_ ")
		p.Advance(100 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "ab")

		p.Reset()
		assertDone(t, p, false)
		assertView(t, p, "_ ")
	})
}

func TestBlackboxEnvDegradation(t *testing.T) {
	lookup := func(env map[string]string) func(string) (string, bool) {
		return func(key string) (string, bool) {
			v, ok := env[key]
			return v, ok
		}
	}
	newPlayer := func(env map[string]string, extra ...tarang.Option) *tarang.Player {
		opts := append(tarang.EnvOptions(lookup(env)), extra...)
		opts = append(opts, tarang.WithMaxStep(time.Second))
		return tarang.New("amit", coloredTypewriter(), opts...)
	}

	t.Run("no env animates with color", func(t *testing.T) {
		p := newPlayer(nil)
		assertDone(t, p, false)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatalf("View() = %q, want truecolor escapes", p.View())
		}
	})

	t.Run("NO_COLOR strips escapes without stopping", func(t *testing.T) {
		p := newPlayer(map[string]string{"NO_COLOR": "1"})
		assertDone(t, p, false)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("NO_COLOR View() = %q, want no escape sequences", p.View())
		}
		p.Advance(800 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "amit")
	})

	t.Run("empty NO_COLOR is ignored", func(t *testing.T) {
		p := newPlayer(map[string]string{"NO_COLOR": ""})
		assertDone(t, p, false)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatalf("View() = %q, want truecolor escapes for empty NO_COLOR", p.View())
		}
	})

	t.Run("REDUCED_MOTION finishes immediately", func(t *testing.T) {
		for _, value := range []string{"1", "true", "yes"} {
			p := newPlayer(map[string]string{"REDUCED_MOTION": value})
			if !p.Done() {
				t.Fatalf("REDUCED_MOTION=%q: Done() = false, want true", value)
			}
			assertView(t, p, "amit")
		}
	})

	t.Run("REDUCED_MOTION disabled values animate", func(t *testing.T) {
		for _, value := range []string{"0", "false", "FALSE", " false "} {
			p := newPlayer(map[string]string{"REDUCED_MOTION": value})
			if p.Done() {
				t.Fatalf("REDUCED_MOTION=%q: Done() = true, want animation", value)
			}
		}
	})

	t.Run("TERM dumb disables color and motion", func(t *testing.T) {
		p := newPlayer(map[string]string{"TERM": "dumb"})
		assertDone(t, p, true)
		assertView(t, p, "amit")
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("TERM=dumb View() = %q, want no escape sequences", p.View())
		}
	})

	t.Run("other TERM keeps animation", func(t *testing.T) {
		p := newPlayer(map[string]string{"TERM": "xterm-256color"})
		assertDone(t, p, false)
	})

	t.Run("options after EnvOptions win", func(t *testing.T) {
		p := newPlayer(
			map[string]string{"NO_COLOR": "1", "REDUCED_MOTION": "1", "TERM": "dumb"},
			tarang.WithColorProfile(tarang.ProfileTrueColor),
			tarang.WithReducedMotion(false),
		)
		assertDone(t, p, false)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatalf("View() = %q, want explicit truecolor to override the environment", p.View())
		}
	})

	t.Run("EnvOptions after explicit options win", func(t *testing.T) {
		env := map[string]string{"NO_COLOR": "1", "REDUCED_MOTION": "1", "TERM": "dumb"}
		opts := append([]tarang.Option{
			tarang.WithReducedMotion(false),
			tarang.WithColorProfile(tarang.ProfileTrueColor),
		}, tarang.EnvOptions(lookup(env))...)
		p := tarang.New("amit", coloredTypewriter(), append(opts, tarang.WithMaxStep(time.Second))...)
		assertDone(t, p, true)
		assertView(t, p, "amit")
	})

	t.Run("FromEnv reads the process environment", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		t.Setenv("REDUCED_MOTION", "")
		t.Setenv("TERM", "xterm-256color")

		p := tarang.New("amit", coloredTypewriter(), tarang.FromEnv(), tarang.WithMaxStep(time.Second))
		assertDone(t, p, false)
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("FromEnv View() = %q, want no escape sequences", p.View())
		}
		p.Advance(800 * time.Millisecond)
		assertDone(t, p, true)
		assertView(t, p, "amit")
	})

	t.Run("FromEnv handles reduced motion and dumb terminals", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		t.Setenv("REDUCED_MOTION", "1")
		t.Setenv("TERM", "dumb")

		p := tarang.New("amit", coloredTypewriter(), tarang.FromEnv())
		assertDone(t, p, true)
		assertView(t, p, "amit")
		if strings.Contains(p.View(), "\x1b") {
			t.Fatalf("FromEnv View() = %q, want no escape sequences", p.View())
		}
	})

	t.Run("explicit options override FromEnv", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		t.Setenv("REDUCED_MOTION", "1")
		t.Setenv("TERM", "dumb")

		p := tarang.New("amit", coloredTypewriter(), tarang.FromEnv(),
			tarang.WithColorProfile(tarang.ProfileTrueColor), tarang.WithReducedMotion(false))
		assertDone(t, p, false)
		if !strings.Contains(p.View(), "\x1b[38;2;") {
			t.Fatalf("View() = %q, want options after FromEnv to win", p.View())
		}
	})
}

func TestBlackboxTypewriterGolden(t *testing.T) {
	p := tarang.New("amit", effects.Typewriter(), tarang.WithMaxStep(time.Second))
	steps := []struct {
		name    string
		advance time.Duration
	}{
		{"t=0", 0},
		{"t=400ms", 400 * time.Millisecond},
		{"t=800ms", 400 * time.Millisecond},
	}

	lines := make([]string, 0, len(steps))
	for i, step := range steps {
		if i > 0 {
			p.Advance(step.advance)
		}
		lines = append(lines, fmt.Sprintf("%s %q", step.name, p.View()))
	}
	got := strings.Join(lines, "\n") + "\n"

	path := filepath.Join("testdata", "typewriter_amit.golden")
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
		t.Fatalf("read golden %s: %v (run go test -run TestBlackboxTypewriterGolden -update)", path, err)
	}
	if string(want) != got {
		t.Fatalf("golden mismatch for %s\n got:\n%s\nwant:\n%s", path, got, want)
	}
	if !p.Done() {
		t.Fatal("Done() = false at the end of the golden timeline")
	}
}
