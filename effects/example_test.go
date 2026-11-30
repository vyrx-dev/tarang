package effects_test

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func ExampleTypewriter() {
	p := tarang.New("tarang", effects.Typewriter(),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithSeed(7),
	)
	for !p.Done() {
		p.Advance(50 * time.Millisecond)
	}
	fmt.Println(p.View())
	// Output:
	// tarang
}

func ExampleWipe() {
	p := tarang.New("hi",
		effects.Wipe(
			effects.WithWipeDirection(effects.RightToLeft),
			effects.WithWipeDuration(400*time.Millisecond),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
	)
	for !p.Done() {
		p.Advance(50 * time.Millisecond)
	}
	fmt.Println(p.View())
	// Output:
	// hi
}
