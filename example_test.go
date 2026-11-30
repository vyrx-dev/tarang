package tarang_test

import (
	"fmt"
	"os"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

// advance runs a player to completion with a fixed step.
func advance(p *tarang.Player) {
	for !p.Done() {
		p.Advance(100 * time.Millisecond)
	}
}

func ExampleNew() {
	p := tarang.New("tarang", effects.Typewriter(),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithSeed(42),
	)
	advance(p)
	fmt.Println(p.View())
	// Output:
	// tarang
}

func ExampleSequence() {
	p := tarang.New("go",
		tarang.Sequence(
			effects.Wipe(effects.WithWipeDirection(effects.LeftToRight)),
			effects.Slide(effects.WithSlideDirection(effects.TopToBottom)),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithSeed(42),
	)
	advance(p)
	fmt.Println(p.View())
	// Output:
	// go
}

func ExampleParallel() {
	p := tarang.New("go",
		tarang.Parallel(
			effects.Waves(),
			effects.ColorShift(),
		),
		tarang.WithColorProfile(tarang.ProfileNone),
		tarang.WithSeed(42),
	)
	advance(p)
	fmt.Println(p.View())
	// Output:
	// go
}

// setEnv applies key/value pairs and returns a restore function.
func setEnv(kv ...string) func() {
	type oldEnv struct {
		value string
		set   bool
	}
	old := make([]oldEnv, len(kv)/2)
	for i := range old {
		old[i].value, old[i].set = os.LookupEnv(kv[i*2])
		_ = os.Setenv(kv[i*2], kv[i*2+1])
	}
	return func() {
		for i, o := range old {
			if o.set {
				_ = os.Setenv(kv[i*2], o.value)
				continue
			}
			_ = os.Unsetenv(kv[i*2])
		}
	}
}

func ExampleFromEnv() {
	defer setEnv("NO_COLOR", "1", "TERM", "dumb")()

	p := tarang.New("ok", effects.Typewriter(), tarang.FromEnv())
	fmt.Println(p.Done())
	fmt.Println(p.View())
	// Output:
	// true
	// ok
}
