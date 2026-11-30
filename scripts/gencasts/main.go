// Command gencasts renders asciinema v2 previews for every built-in effect.
//
// It writes one .cast file per effect plus manifest.json into the output
// directory. The output is deterministic: the same seed and frame rate always
// produce the same bytes.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

const (
	castWidth  = 62
	castHeight = 9
	// contentTop and contentLeft place the 59x7 sample text inside the 62x9
	// terminal with one row and one column of breathing room.
	contentTop  = 2
	contentLeft = 2
	// maxFrames guards against effects that never report done.
	maxFrames = 300
)

// sampleText is the shared 59x7 banner used by every preview. It exercises
// block art, sentences, and Unicode line drawing in one target.
const sampleText = ` ▀█▀ ▄▀█ █▀█ ▄▀█ █▄░█ █▀▀
 ░█░ █▀█ █▀▄ █▀█ █░▀█ █▄█   v0.1 · zero-alloc Go TUI text

 Smooth terminal animations driven by your own render loop.
 Works in Bubble Tea v2, Lip Gloss, tcell, and plain stdio.
 ──────────────────────────────────────────────────────────
 ◈ 38 effects   ◈ 0 allocs/op   ◈ NO_COLOR & REDUCED_MOTION`

// catalog describes an effect's published metadata and default runtime.
type catalogEntry struct {
	Title    string
	Category string
	Summary  string
	Snippet  string
	Duration time.Duration
}

// catalog is the single source of truth for manifest metadata. Every effect in
// effects.Names must have an entry; generate reports an error otherwise.
var catalog = map[string]catalogEntry{
	"beams": {
		Title:    "Beams",
		Category: "Light & Sweeps",
		Summary:  "Sweeps staggered horizontal and vertical light beams across the text",
		Snippet:  "tarang.New(text, effects.Beams())",
		Duration: 1400 * time.Millisecond,
	},
	"binarypath": {
		Title:    "BinaryPath",
		Category: "Retro & Text",
		Summary:  "Sends 0/1 bit streams along Manhattan paths into each glyph",
		Snippet:  "tarang.New(text, effects.BinaryPath())",
		Duration: 1600 * time.Millisecond,
	},
	"blackhole": {
		Title:    "Blackhole",
		Category: "Sci-Fi & Cosmic",
		Summary:  "Scatters text into stars, forms an event horizon, then explodes glyphs home",
		Snippet:  "tarang.New(text, effects.Blackhole())",
		Duration: 1900 * time.Millisecond,
	},
	"bouncyballs": {
		Title:    "BouncyBalls",
		Category: "Particles & Physics",
		Summary:  "Drops glyphs as bouncing balls that morph back on landing",
		Snippet:  "tarang.New(text, effects.BouncyBalls())",
		Duration: 1400 * time.Millisecond,
	},
	"bubbles": {
		Title:    "Bubbles",
		Category: "Particles & Physics",
		Summary:  "Floats text in drifting bubble rings and pops them in turn",
		Snippet:  "tarang.New(text, effects.Bubbles())",
		Duration: 1700 * time.Millisecond,
	},
	"burn": {
		Title:    "Burn",
		Category: "Organic & Weather",
		Summary:  "Ignites text from the bottom and cools glyphs back into place",
		Snippet:  "tarang.New(text, effects.Burn())",
		Duration: 1600 * time.Millisecond,
	},
	"colorshift": {
		Title:    "ColorShift",
		Category: "Light & Sweeps",
		Summary:  "Moves a gradient wave across static glyphs",
		Snippet:  "tarang.New(text, effects.ColorShift())",
		Duration: 1500 * time.Millisecond,
	},
	"crumble": {
		Title:    "Crumble",
		Category: "Particles & Physics",
		Summary:  "Dissolves text into dust, vacuums it upward, and streams it back",
		Snippet:  "tarang.New(text, effects.Crumble())",
		Duration: 1800 * time.Millisecond,
	},
	"decrypt": {
		Title:    "Decrypt",
		Category: "Retro & Text",
		Summary:  "Scrambles glyphs randomly before locking the text",
		Snippet:  "tarang.New(text, effects.Decrypt())",
		Duration: 1200 * time.Millisecond,
	},
	"errorcorrect": {
		Title:    "ErrorCorrect",
		Category: "Retro & Text",
		Summary:  "Starts with glyph pairs swapped, then slides and flashes them home",
		Snippet:  "tarang.New(text, effects.ErrorCorrect())",
		Duration: 1600 * time.Millisecond,
	},
	"expand": {
		Title:    "Expand",
		Category: "Motion & Geometry",
		Summary:  "Grows glyphs outward from the canvas center",
		Snippet:  "tarang.New(text, effects.Expand())",
		Duration: 1100 * time.Millisecond,
	},
	"fireworks": {
		Title:    "Fireworks",
		Category: "Particles & Physics",
		Summary:  "Launches shells that burst near glyph clusters and settle them",
		Snippet:  "tarang.New(text, effects.Fireworks())",
		Duration: 1800 * time.Millisecond,
	},
	"highlight": {
		Title:    "Highlight",
		Category: "Light & Sweeps",
		Summary:  "Sweeps a specular band across text drawn in its final gradient",
		Snippet:  "tarang.New(text, effects.Highlight())",
		Duration: 1200 * time.Millisecond,
	},
	"laseretch": {
		Title:    "LaserEtch",
		Category: "Light & Sweeps",
		Summary:  "Etches glyphs row by row with a laser beam",
		Snippet:  "tarang.New(text, effects.LaserEtch())",
		Duration: 1600 * time.Millisecond,
	},
	"matrix": {
		Title:    "Matrix",
		Category: "Sci-Fi & Cosmic",
		Summary:  "Falling digital rain resolves into the target text",
		Snippet:  "tarang.New(text, effects.Matrix())",
		Duration: 1800 * time.Millisecond,
	},
	"middleout": {
		Title:    "MiddleOut",
		Category: "Motion & Geometry",
		Summary:  "Expands glyphs from the canvas center in two phases",
		Snippet:  "tarang.New(text, effects.MiddleOut())",
		Duration: 1300 * time.Millisecond,
	},
	"orbitingvolley": {
		Title:    "OrbitingVolley",
		Category: "Motion & Geometry",
		Summary:  "Fires glyphs inward from four perimeter launchers",
		Snippet:  "tarang.New(text, effects.OrbitingVolley())",
		Duration: 1800 * time.Millisecond,
	},
	"overflow": {
		Title:    "Overflow",
		Category: "Motion & Geometry",
		Summary:  "Scrolls shuffled rows upward before settling the real rows",
		Snippet:  "tarang.New(text, effects.Overflow())",
		Duration: 1500 * time.Millisecond,
	},
	"pour": {
		Title:    "Pour",
		Category: "Motion & Geometry",
		Summary:  "Slides glyphs in from outside the canvas in a serpentine sweep",
		Snippet:  "tarang.New(text, effects.Pour())",
		Duration: 1400 * time.Millisecond,
	},
	"print": {
		Title:    "Print",
		Category: "Retro & Text",
		Summary:  "Types text line by line like a dot-matrix printer",
		Snippet:  "tarang.New(text, effects.Print())",
		Duration: 1400 * time.Millisecond,
	},
	"rain": {
		Title:    "Rain",
		Category: "Organic & Weather",
		Summary:  "Drops glyphs from the top edge into target cells",
		Snippet:  "tarang.New(text, effects.Rain())",
		Duration: 1200 * time.Millisecond,
	},
	"randomsequence": {
		Title:    "RandomSequence",
		Category: "Retro & Text",
		Summary:  "Reveals glyphs in a seeded random order",
		Snippet:  "tarang.New(text, effects.RandomSequence())",
		Duration: 1100 * time.Millisecond,
	},
	"rings": {
		Title:    "Rings",
		Category: "Motion & Geometry",
		Summary:  "Disperses glyphs into concentric rings that spin and release",
		Snippet:  "tarang.New(text, effects.Rings())",
		Duration: 1800 * time.Millisecond,
	},
	"scattered": {
		Title:    "Scattered",
		Category: "Particles & Physics",
		Summary:  "Starts glyphs at seeded random cells and converges them home",
		Snippet:  "tarang.New(text, effects.Scattered())",
		Duration: 1300 * time.Millisecond,
	},
	"slice": {
		Title:    "Slice",
		Category: "Motion & Geometry",
		Summary:  "Splits text in two halves and slides them together from opposite edges",
		Snippet:  "tarang.New(text, effects.Slice())",
		Duration: 1100 * time.Millisecond,
	},
	"slide": {
		Title:    "Slide",
		Category: "Motion & Geometry",
		Summary:  "Slides rows or columns from an edge into place",
		Snippet:  "tarang.New(text, effects.Slide())",
		Duration: 900 * time.Millisecond,
	},
	"smoke": {
		Title:    "Smoke",
		Category: "Organic & Weather",
		Summary:  "Expands a smoke front from a seeded origin, revealing glyphs",
		Snippet:  "tarang.New(text, effects.Smoke())",
		Duration: 1600 * time.Millisecond,
	},
	"spotlights": {
		Title:    "Spotlights",
		Category: "Light & Sweeps",
		Summary:  "Roams soft circular lights over dimmed text",
		Snippet:  "tarang.New(text, effects.Spotlights())",
		Duration: 1800 * time.Millisecond,
	},
	"spray": {
		Title:    "Spray",
		Category: "Motion & Geometry",
		Summary:  "Fires glyphs from a single edge nozzle along curved arcs",
		Snippet:  "tarang.New(text, effects.Spray())",
		Duration: 1300 * time.Millisecond,
	},
	"swarm": {
		Title:    "Swarm",
		Category: "Particles & Physics",
		Summary:  "Flies text in as small swarms that peel glyphs off",
		Snippet:  "tarang.New(text, effects.Swarm())",
		Duration: 1600 * time.Millisecond,
	},
	"sweep": {
		Title:    "Sweep",
		Category: "Light & Sweeps",
		Summary:  "Reveals text in two passes with a directional sweep",
		Snippet:  "tarang.New(text, effects.Sweep())",
		Duration: 1400 * time.Millisecond,
	},
	"synthgrid": {
		Title:    "SynthGrid",
		Category: "Sci-Fi & Cosmic",
		Summary:  "Expands a synthwave wireframe grid that dissolves into text",
		Snippet:  "tarang.New(text, effects.SynthGrid())",
		Duration: 1700 * time.Millisecond,
	},
	"thunderstorm": {
		Title:    "Thunderstorm",
		Category: "Organic & Weather",
		Summary:  "Dims text under rain, then strikes it with lightning",
		Snippet:  "tarang.New(text, effects.Thunderstorm())",
		Duration: 1800 * time.Millisecond,
	},
	"typewriter": {
		Title:    "Typewriter",
		Category: "Retro & Text",
		Summary:  "Reveals glyphs sequentially with an optional cursor",
		Snippet:  "tarang.New(text, effects.Typewriter())",
		Duration: 800 * time.Millisecond,
	},
	"unstable": {
		Title:    "Unstable",
		Category: "Particles & Physics",
		Summary:  "Jitters glyphs, explodes them outward, then pulls them home",
		Snippet:  "tarang.New(text, effects.Unstable())",
		Duration: 1700 * time.Millisecond,
	},
	"vhstape": {
		Title:    "VHSTape",
		Category: "Retro & Text",
		Summary:  "Plays text back like an old tape with tracking glitches and snow",
		Snippet:  "tarang.New(text, effects.VHSTape())",
		Duration: 1600 * time.Millisecond,
	},
	"waves": {
		Title:    "Waves",
		Category: "Organic & Weather",
		Summary:  "Sinusoidal block-wave crest sweeps across the text",
		Snippet:  "tarang.New(text, effects.Waves())",
		Duration: 1200 * time.Millisecond,
	},
	"wipe": {
		Title:    "Wipe",
		Category: "Light & Sweeps",
		Summary:  "Directional reveal with a gradient edge",
		Snippet:  "tarang.New(text, effects.Wipe())",
		Duration: 800 * time.Millisecond,
	},
}

// castHeader is the first JSONL line of an asciinema v2 recording.
type castHeader struct {
	Version int               `json:"version"`
	Width   int               `json:"width"`
	Height  int               `json:"height"`
	Title   string            `json:"title"`
	Env     map[string]string `json:"env"`
}

// manifestEntry is one record in manifest.json. Cast paths are relative to the
// site root so a browser can request casts/<name>.cast directly.
type manifestEntry struct {
	Name       string `json:"name"`
	Title      string `json:"title"`
	Category   string `json:"category"`
	Summary    string `json:"summary"`
	Snippet    string `json:"snippet"`
	Cast       string `json:"cast"`
	DurationMs int64  `json:"durationMs"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}

func main() {
	out := flag.String("out", "site/casts", "output directory for .cast files and manifest.json")
	fps := flag.Int("fps", 30, "frames per second, clamped to [10, 60]")
	hold := flag.Duration("hold", 1500*time.Millisecond, "time to hold the final frame")
	flag.Parse()

	start := time.Now()
	if err := generate(*out, *fps, *hold); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("generated %d casts in %s\n", len(effects.Names()), time.Since(start).Round(time.Millisecond))
}

// generate writes every cast and the manifest into outDir. fps is clamped to
// [10, 60] and negative holds become zero.
func generate(outDir string, fps int, hold time.Duration) error {
	fps = clampFPS(fps)
	if hold < 0 {
		hold = 0
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	dt := time.Second / time.Duration(fps)
	names := effects.Names()
	entries := make([]manifestEntry, 0, len(names))
	for _, name := range names {
		meta, ok := catalog[name]
		if !ok {
			return fmt.Errorf("missing metadata for effect %q", name)
		}
		fx, ok := effects.ByName(name)
		if !ok {
			return fmt.Errorf("unknown effect %q", name)
		}

		path := filepath.Join(outDir, name+".cast")
		if err := writeCast(path, name, fx, dt, hold); err != nil {
			return err
		}
		entries = append(entries, manifestEntry{
			Name:       name,
			Title:      meta.Title,
			Category:   meta.Category,
			Summary:    meta.Summary,
			Snippet:    meta.Snippet,
			Cast:       "casts/" + name + ".cast",
			DurationMs: meta.Duration.Milliseconds(),
			Width:      castWidth,
			Height:     castHeight,
		})
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(entries); err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "manifest.json"), buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	return nil
}

func clampFPS(fps int) int {
	if fps < 10 {
		return 10
	}
	if fps > 60 {
		return 60
	}
	return fps
}

// writeCast records one effect to path and returns any write error.
func writeCast(path, name string, fx tarang.Effect, dt, hold time.Duration) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create cast %s: %w", name, err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close cast %s: %w", name, closeErr)
		}
	}()

	w := bufio.NewWriter(f)
	if err := writeCastStream(w, name, fx, dt, hold); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("flush cast %s: %w", name, err)
	}
	return nil
}

// writeCastStream emits the header, the initial clear-and-draw event, one event
// per changed frame, and a final empty event that holds the finished text.
func writeCastStream(w io.Writer, name string, fx tarang.Effect, dt, hold time.Duration) error {
	header := castHeader{
		Version: 2,
		Width:   castWidth,
		Height:  castHeight,
		Title:   "tarang / " + name,
		Env:     map[string]string{"TERM": "xterm-256color"},
	}
	if err := writeJSONLine(w, header); err != nil {
		return fmt.Errorf("write header %s: %w", name, err)
	}

	p := tarang.New(sampleText, fx,
		tarang.WithSeed(1),
		tarang.WithColorProfile(tarang.ProfileTrueColor),
	)
	initial := "\x1b[?25l\x1b[2J" + renderFrame(p.View())
	if err := writeEvent(w, 0, initial); err != nil {
		return fmt.Errorf("write initial frame %s: %w", name, err)
	}

	last := p.View()
	for frames := 0; frames < maxFrames && !p.Done(); frames++ {
		changed := p.Advance(dt)
		view := p.View()
		if !changed && view == last {
			continue
		}
		if err := writeEvent(w, p.Elapsed(), renderFrame(view)); err != nil {
			return fmt.Errorf("write frame %s: %w", name, err)
		}
		last = view
	}

	if err := writeEvent(w, p.Elapsed()+hold, ""); err != nil {
		return fmt.Errorf("write hold event %s: %w", name, err)
	}
	return nil
}

// writeEvent emits one asciinema output event as a JSON array.
func writeEvent(w io.Writer, at time.Duration, data string) error {
	return writeJSONLine(w, []any{roundSeconds(at), "o", data})
}

func writeJSONLine(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// roundSeconds converts d to seconds rounded to microsecond precision so event
// timestamps stay stable across architectures.
func roundSeconds(d time.Duration) float64 {
	return math.Round(d.Seconds()*1e6) / 1e6
}

// renderFrame positions every rendered row at column contentLeft and clears the
// rest of that row, so the preview never scrolls or shifts between frames.
func renderFrame(view string) string {
	lines := strings.Split(view, "\n")
	var b strings.Builder
	b.Grow(len(view) + len(lines)*12)
	for i, line := range lines {
		fmt.Fprintf(&b, "\x1b[%d;%dH", contentTop+i, contentLeft)
		b.WriteString(line)
		b.WriteString("\x1b[K")
	}
	return b.String()
}
