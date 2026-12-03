// Command showcase browses every built-in effect in an interactive gallery.
package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang"
	bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

const banner = `█████  ▄███▄  ▄███▄  ▄███▄  ▄███▄  ████▄
   █▀  █   █  █   █  █   █  █   █  █   █
 ▄█▀   █   █  █   █  █   █  █   █  ████▀
▄█     █   █  █   █  █   █  █   █  █
█████  ▀███▀  ▀███▀  ▀███▀  ▀███▀  █`

const (
	dim   = "\x1b[38;5;245m"
	green = "\x1b[38;2;130;242;155m"
	reset = "\x1b[0m"

	gridRows  = 13
	gridCols  = 3
	nameWidth = 14

	footer = "r replay  •  q quit"
)

var (
	mint = tarang.NewGradient(
		tarang.MustHex("#E8FFE8"),
		tarang.MustHex("#82F29B"),
		tarang.MustHex("#3E8E52"),
	)

	bannerWidth = tarang.ParseTarget(banner, 0, 0).Width

	allEffects = []struct {
		name string
		make func() tarang.Effect
	}{
		{"waves", func() tarang.Effect {
			return effects.Waves(effects.WithWavesGradient(mint), effects.WithWavesWaveGradient(mint))
		}},
		{"beams", func() tarang.Effect { return effects.Beams(effects.WithBeamsGradient(mint)) }},
		{"binarypath", func() tarang.Effect { return effects.BinaryPath(effects.WithBinaryPathGradient(mint)) }},
		{"blackhole", func() tarang.Effect { return effects.Blackhole(effects.WithBlackholeGradient(mint)) }},
		{"bouncyballs", func() tarang.Effect { return effects.BouncyBalls(effects.WithBouncyBallsGradient(mint)) }},
		{"bubbles", func() tarang.Effect { return effects.Bubbles(effects.WithBubblesGradient(mint)) }},
		{"burn", func() tarang.Effect { return effects.Burn(effects.WithBurnGradient(mint)) }},
		{"colorshift", func() tarang.Effect { return effects.ColorShift(effects.WithColorShiftGradient(mint)) }},
		{"crumble", func() tarang.Effect { return effects.Crumble(effects.WithCrumbleGradient(mint)) }},
		{"decrypt", func() tarang.Effect { return effects.Decrypt(effects.WithDecryptGradient(mint)) }},
		{"errorcorrect", func() tarang.Effect { return effects.ErrorCorrect(effects.WithErrorCorrectGradient(mint)) }},
		{"expand", func() tarang.Effect { return effects.Expand(effects.WithExpandGradient(mint)) }},
		{"fireworks", func() tarang.Effect { return effects.Fireworks(effects.WithFireworksGradient(mint)) }},
		{"highlight", func() tarang.Effect { return effects.Highlight(effects.WithHighlightGradient(mint)) }},
		{"laseretch", func() tarang.Effect { return effects.LaserEtch(effects.WithLaserEtchGradient(mint)) }},
		{"matrix", func() tarang.Effect { return effects.Matrix(effects.WithMatrixGradient(mint)) }},
		{"middleout", func() tarang.Effect { return effects.MiddleOut(effects.WithMiddleOutGradient(mint)) }},
		{"orbitingvolley", func() tarang.Effect { return effects.OrbitingVolley(effects.WithOrbitingVolleyGradient(mint)) }},
		{"overflow", func() tarang.Effect { return effects.Overflow(effects.WithOverflowGradient(mint)) }},
		{"pour", func() tarang.Effect { return effects.Pour(effects.WithPourGradient(mint)) }},
		{"print", func() tarang.Effect { return effects.Print(effects.WithPrintGradient(mint)) }},
		{"rain", func() tarang.Effect {
			return effects.Rain(effects.WithRainGradient(mint), effects.WithRainDropColor(mint.At(0.3)))
		}},
		{"randomsequence", func() tarang.Effect { return effects.RandomSequence(effects.WithRandomSequenceGradient(mint)) }},
		{"rings", func() tarang.Effect { return effects.Rings(effects.WithRingsGradient(mint)) }},
		{"scattered", func() tarang.Effect { return effects.Scattered(effects.WithScatteredGradient(mint)) }},
		{"slice", func() tarang.Effect { return effects.Slice(effects.WithSliceGradient(mint)) }},
		{"slide", func() tarang.Effect { return effects.Slide(effects.WithSlideGradient(mint)) }},
		{"smoke", func() tarang.Effect { return effects.Smoke(effects.WithSmokeGradient(mint)) }},
		{"spotlights", func() tarang.Effect { return effects.Spotlights(effects.WithSpotlightsGradient(mint)) }},
		{"spray", func() tarang.Effect { return effects.Spray(effects.WithSprayGradient(mint)) }},
		{"swarm", func() tarang.Effect { return effects.Swarm(effects.WithSwarmGradient(mint)) }},
		{"sweep", func() tarang.Effect { return effects.Sweep(effects.WithSweepGradient(mint)) }},
		{"synthgrid", func() tarang.Effect { return effects.SynthGrid(effects.WithSynthGridGradient(mint)) }},
		{"thunderstorm", func() tarang.Effect { return effects.Thunderstorm(effects.WithThunderstormGradient(mint)) }},
		{"typewriter", func() tarang.Effect { return effects.Typewriter(effects.WithTypewriterGradient(mint)) }},
		{"unstable", func() tarang.Effect { return effects.Unstable(effects.WithUnstableGradient(mint)) }},
		{"vhstape", func() tarang.Effect { return effects.VHSTape(effects.WithVHSTapeGradient(mint)) }},
		{"wipe", func() tarang.Effect { return effects.Wipe(effects.WithWipeGradient(mint)) }},
	}
)

type model struct {
	banner        bttarang.Model
	index         int
	width, height int
}

func newBanner(index int) bttarang.Model {
	return bttarang.New(banner, allEffects[index].make(), bttarang.WithFPS(60), bttarang.WithAutoEnv())
}

func initialModel() model {
	return model{banner: newBanner(0), index: 0, width: 80, height: 24}
}

func (m model) Init() tea.Cmd { return m.banner.Init() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case bttarang.DoneMsg:
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab", "space", "down", "j":
			return m.play((m.index + 1) % len(allEffects))
		case "shift+tab", "up", "k":
			return m.play((m.index - 1 + len(allEffects)) % len(allEffects))
		case "right", "l":
			return m.play(jumpColumn(m.index, 1))
		case "left", "h":
			return m.play(jumpColumn(m.index, -1))
		case "r":
			return m, m.banner.Reset()
		}
	}

	var cmd tea.Cmd
	m.banner, cmd = m.banner.Update(msg)
	return m, cmd
}

// play swaps in a fresh effect instance and starts it from the first frame.
func (m model) play(index int) (tea.Model, tea.Cmd) {
	m.index = index
	m.banner = newBanner(index)
	return m, m.banner.Init()
}

// jumpColumn moves one grid column, clamping the partial last column.
func jumpColumn(index, delta int) int {
	row, col := index%gridRows, index/gridRows
	col = (col + delta + gridCols) % gridCols
	if next := col*gridRows + row; next < len(allEffects) {
		return next
	}
	return len(allEffects) - 1
}

func (m model) View() tea.View {
	width, height := max(m.width, 1), max(m.height, 1)
	padFor := func(w int) string { return strings.Repeat(" ", max(0, (width-w)/2)) }

	body := make([]string, 0, 24)
	logoPad := padFor(bannerWidth)
	for _, line := range strings.Split(m.banner.View(), "\n") {
		body = append(body, logoPad+line)
	}

	body = append(body, "")

	gridPad := padFor(gridCols*(2+nameWidth) + (gridCols-1)*2)
	for r := 0; r < gridRows; r++ {
		var line strings.Builder
		for c := 0; c < gridCols; c++ {
			if c > 0 {
				line.WriteString("  ")
			}
			i := c*gridRows + r
			name, marker, color := "", "  ", dim
			if i < len(allEffects) {
				name = allEffects[i].name
			}
			if i == m.index {
				marker, color = "› ", green
			}
			fmt.Fprintf(&line, "%s%s%-*s%s", color, marker, nameWidth, name, reset)
		}
		body = append(body, gridPad+line.String())
	}

	body = append(body, "")
	body = append(body, dim+padFor(utf8.RuneCountInString(footer))+footer+reset)

	top := strings.Repeat("\n", max(0, (height-len(body))/2))
	view := tea.NewView(top + strings.Join(body, "\n"))
	view.AltScreen = true
	return view
}

func main() {
	if _, err := tea.NewProgram(initialModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
