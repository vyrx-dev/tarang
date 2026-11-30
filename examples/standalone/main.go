// Command standalone animates a short banner in the terminal.
package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func main() {
	p := tarang.New("amit", effects.Typewriter(), tarang.FromEnv())
	for !p.Done() {
		p.Advance(33 * time.Millisecond)
		fmt.Printf("\r%s", p.View())
		time.Sleep(33 * time.Millisecond)
	}
	fmt.Println()
}
