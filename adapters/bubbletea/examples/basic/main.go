// Command basic animates a short banner inside a Bubble Tea v2 program.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

type app struct {
	banner bttarang.Model
}

func newApp() app {
	return app{banner: bttarang.New("amit", effects.Typewriter(), bttarang.WithAutoEnv())}
}

func (a app) Init() tea.Cmd {
	return a.banner.Init()
}

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	a.banner, cmd = a.banner.Update(msg)

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
	case bttarang.DoneMsg:
		return a, tea.Quit
	}
	return a, cmd
}

func (a app) View() tea.View {
	return tea.NewView(a.banner.View())
}

func main() {
	if _, err := tea.NewProgram(newApp()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
