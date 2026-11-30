// Command basic animates a banner inside a Bubble Tea v2 program.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

const banner = `T A R A N G
text animation for Go TUIs`

type app struct {
	banner bttarang.Model
}

func newApp() app {
	return app{banner: bttarang.New(banner, effects.Waves(), bttarang.WithAutoEnv())}
}

func (a app) Init() tea.Cmd {
	return a.banner.Init()
}

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Forward every message: the model ignores anything it does not own and is
	// cheap to update once done, so no filtering is needed here.
	var cmd tea.Cmd
	a.banner, cmd = a.banner.Update(msg)

	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "q", "ctrl+c":
			return a, tea.Quit
		case "r":
			// Reset returns the next tick command, restarting the animation.
			return a, a.banner.Reset()
		}
	}
	return a, cmd
}

func (a app) View() tea.View {
	return tea.NewView(a.banner.View() + "\n\nr replay | q quit")
}

func main() {
	if _, err := tea.NewProgram(newApp()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
