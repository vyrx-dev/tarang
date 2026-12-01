# Getting started

Start with a one-line typewriter animation. You need Go 1.24 or newer and an interactive terminal that understands ANSI control sequences. Color is optional. The separate [Bubble Tea v2 adapter](INTEGRATION.md#bubble-tea-v2) requires Go 1.26 or newer.

## Run your first animation

In a new directory, create a Go module and add Tarang.

```sh
mkdir tarang-demo
cd tarang-demo
go mod init example.com/tarang-demo
go get github.com/vyrx-dev/tarang
```

`go mod init` creates the project's `go.mod`. `go get` records Tarang as a dependency. Copy the [quick start program](../README.md#quick-start) into `main.go`, then build and run the current directory with:

```sh
go run .
```

You should see `Hello, Tarang!` appear one glyph at a time on a single line. The program leaves the finished text on screen and exits.

## Follow the frame loop

1. `tarang.New` lays out the text, initializes the effect, and produces its first frame. A frame is a grid of terminal cells.
2. The loop waits for a small interval and calls `Advance(step)`. The argument is a duration, often called `dt`, that tells the effect how much time to simulate.
3. `View()` returns the current frame as a string. ANSI style codes can set colors or attributes. The separate `\r` in the program moves the terminal cursor to the start of the line so the next frame overwrites the previous one.
4. When `Done()` becomes true, the last frame is already ready to draw. The loop prints that frame before exiting.

This demo advances by a fixed step of about 33 ms. An interactive app usually measures elapsed time between updates. See [frame pacing](CONFIGURATION.md#pace-the-frame-loop) when adding animation to an existing loop.

## Change the effect

Replace `effects.Typewriter()` with `effects.Wipe()` for a directional reveal. Use the [effect catalog](EFFECTS.md) to find the options each constructor accepts, then [add a gradient or choose a duration](STYLING-AND-TIMING.md#configure-a-reveal). For multiline output, start with the [banner recipe](EXAMPLES.md#animate-a-cli-banner).
