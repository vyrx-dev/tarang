// Command showcase browses every built-in effect in an interactive gallery.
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
browse every effect`

const hint = "up/down/left/right or tab browse | r replay | q quit"

type model struct {
	banner bttarang.Model
	names  []string
	cursor int
}

func newModel() model {
	names := effects.Names()
	return model{
		banner: newBanner(names[0]),
		names:  names,
	}
}

func newBanner(name string) bttarang.Model {
	fx, _ := effects.ByName(name)
	return bttarang.New(bannerText, fx,
		bttarang.WithFPS(60),
		bttarang.WithAutoEnv(),
	)
}

func (m model) Init() tea.Cmd {
	return m.banner.Init()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.banner, cmd = m.banner.Update(msg)

	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, cmd
	}

	switch key.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "r":
		return m, m.banner.Reset()
	case "up", "left", "shift+tab":
		return m.move(-1)
	case "down", "right", "tab":
		return m.move(1)
	}
	return m, cmd
}

func (m model) move(delta int) (tea.Model, tea.Cmd) {
	m.cursor = (m.cursor + delta + len(m.names)) % len(m.names)
	// A model is bound to one effect, so switching means building a fresh one.
	// Init starts its tick loop; the old model stops once it stops being updated.
	m.banner = newBanner(m.names[m.cursor])
	return m, m.banner.Init()
}

func (m model) View() tea.View {
	v := tea.NewView(m.banner.View() + "\n\n" + m.status() + "\n\n" + m.grid() + "\n\n" + hint)
	v.AltScreen = true
	return v
}

func (m model) status() string {
	return fmt.Sprintf("%d/%d  %s", m.cursor+1, len(m.names), m.names[m.cursor])
}

func (m model) grid() string {
	const cols = 3
	var b strings.Builder
	rows := (len(m.names) + cols - 1) / cols
	for row := range rows {
		for col := range cols {
			i := row*cols + col
			if i >= len(m.names) {
				break
			}
			marker := "  "
			if i == m.cursor {
				marker = "> "
			}
			fmt.Fprintf(&b, "%s%-16s ", marker, m.names[i])
		}
		if row < rows-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
