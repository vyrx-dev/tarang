<p align="center" class="readme-logo">
  <img src="docs/banner.svg" alt="Tarang" width="272">
</p>

<p align="center">
  Tarang is a Go library for animating text in terminals.<br>
  Give it a string and an effect, then draw each frame from your own loop or a Bubble Tea v2 app.
</p>

## Install

Use Go 1.24 or later. Run this in your Go module.

```sh
go get github.com/vyrx-dev/tarang
```

## Quick start

Save this as `main.go` and run `go run .` in an ANSI-capable terminal.

```go
package main

import (
	"fmt"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

func main() {
	const step = time.Second / 30
	p := tarang.New("Hello, Tarang!", effects.Typewriter(), tarang.FromEnv())
	fmt.Print(p.View())
	for !p.Done() {
		time.Sleep(step)
		p.Advance(step)
		fmt.Printf("\r%s", p.View())
	}
	fmt.Println()
}
```

## Showcase

See every effect in an interactive terminal gallery:

```sh
cd adapters/bubbletea && go run ./examples/showcase
```

## Documentation

- [Getting started](docs/GETTING-STARTED.md) walks through the first animation and the frame loop.
- [Configuration](docs/CONFIGURATION.md) covers sizing, replay, pacing, and terminal preferences.
- [Styling and timing](docs/STYLING-AND-TIMING.md) covers colors, easing, and Unicode.
- [Host integration](docs/INTEGRATION.md) shows how to embed Tarang in Bubble Tea v2 or another renderer.
- [Recipes](docs/EXAMPLES.md) covers banners, status text, splash sequences, and custom effects.
- [Effects](docs/EFFECTS.md) and the [API reference](docs/API.md) list what each package provides.
- [Troubleshooting](docs/TROUBLESHOOTING.md) helps diagnose rendering and timing issues.
- [Architecture](docs/ARCHITECTURE.md) and [performance budgets](docs/PERF-BUDGETS.md) describe rendering and allocation guarantees.

## Credits and licenses

[TerminalTextEffects](https://github.com/ChrisBuilds/terminaltexteffects) inspired many of the visuals. Tarang implements them independently. The easing curves follow Robert Penner's equations.

Tarang is MIT-licensed. See [LICENSE](LICENSE) and the [dependency license notices](LICENSES/).
