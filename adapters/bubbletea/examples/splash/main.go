// Command splash shows an animated header above a normal interactive menu.
package main

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

const bannerText = `T A R A N G
terminal animation`

var menu = []string{"Overview", "Effects", "Integration", "Quit"}

const hint = "up/down move | enter select | r replay header | q quit"

type model struct {
	header bttarang.Model
	cursor int
	choice string
	idle   bool
}

func newModel() model {
	return model{
		header: bttarang.New(bannerText, effects.Waves(),
			bttarang.WithFPS(60),
			bttarang.WithAutoEnv(),
		),
	}
}

func (m model) Init() tea.Cmd {
	return m.header.Init()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.header, cmd = m.header.Update(msg)

	switch msg := msg.(type) {
	case bttarang.DoneMsg:
		// Check the ID in case the app embeds more than one animation; only the
		// header that finished should flip this menu into idle.
		if msg.ID == m.header.ID() {
			m.idle = true
		}
		// Returning nil stops the header's tick loop: it schedules zero ticks
		// from here, while the menu keeps handling keys normally.
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.cursor = (m.cursor - 1 + len(menu)) % len(menu)
		case "down", "j":
			m.cursor = (m.cursor + 1) % len(menu)
		case "r":
			m.idle = false
			return m, m.header.Reset()
		case "enter":
			if menu[m.cursor] == "Quit" {
				return m, tea.Quit
			}
			m.choice = menu[m.cursor]
		}
	}
	return m, cmd
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString(m.header.View())
	b.WriteString("\n\n")

	for i, item := range menu {
		marker := "  "
		if i == m.cursor {
			marker = "> "
		}
		fmt.Fprintf(&b, "%s%s\n", marker, item)
	}

	if m.choice != "" {
		fmt.Fprintf(&b, "\nselected: %s\n", m.choice)
	}
	if m.idle {
		b.WriteString("\nheader idle: 0 ticks/frame\n")
	} else {
		b.WriteString("\nheader animating\n")
	}
	b.WriteString("\n" + hint)

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
