package bubbletea_test

import (
	"fmt"

	"github.com/vyrx-dev/tarang"
	bubbletea "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

func ExampleNew() {
	m := bubbletea.New("tarang", effects.Typewriter(),
		bubbletea.WithPlayerOptions(
			tarang.WithReducedMotion(true),
			tarang.WithColorProfile(tarang.ProfileNone),
		),
	)
	fmt.Println(m.Done())
	fmt.Println(m.View())
	// Output:
	// true
	// tarang
}
