// Command standalone animates a multi-line banner in the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

const defaultText = `+----------------------------------+
|  T A R A N G  -  text animation  |
+----------------------------------+`

func main() {
	effectName := flag.String("effect", "waves", "effect name (see effects.Names)")
	text := flag.String("text", defaultText, "text to animate")
	flag.Parse()

	fx, ok := effects.ByName(*effectName)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown effect %q\navailable: %s\n", *effectName, strings.Join(effects.Names(), ", "))
		os.Exit(1)
	}

	// FromEnv maps NO_COLOR, REDUCED_MOTION, and TERM=dumb to options so the
	// example behaves correctly in CI logs, screen readers, and plain terminals.
	p := tarang.New(*text, fx, tarang.FromEnv())
	_, height := p.Size()
	if height < 1 {
		height = 1
	}

	// Hide the cursor while animating and restore it on exit, including panics.
	fmt.Print("\x1b[?25l")
	defer fmt.Print("\x1b[?25h")

	for first := true; ; first = false {
		// Rewind to the top of the previous frame; multi-line redraw needs the
		// cursor to start where draw left it, not below the banner.
		if !first {
			fmt.Printf("\x1b[%dA", height)
		}
		draw(p.View(), height)
		if p.Done() {
			break
		}
		time.Sleep(33 * time.Millisecond)
		p.Advance(33 * time.Millisecond)
	}
}

// draw writes one frame, clearing each line before redrawing it.
func draw(view string, height int) {
	rows := strings.Split(view, "\n")
	for y := range height {
		line := ""
		if y < len(rows) {
			line = rows[y]
		}
		fmt.Printf("\x1b[K%s\n", line)
	}
}
