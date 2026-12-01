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
	"unicode/utf8"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

const (
	castWidth  = 76
	castHeight = 24
	// maxFrames guards against effects that never report done. At 60fps this
	// is a full minute, which is comfortably longer than any built-in effect.
	maxFrames = 3600
)

// sampleText is the shared banner used by every preview. It mixes block art
// with multiple prose and code lines so each effect demonstrates its motion,
// gradients, and choreography clearly at card size.
const sampleText = ` ████████╗ █████╗ ██████╗  █████╗ ███╗   ██╗ ██████╗
 ╚══██╔══╝██╔══██╗██╔══██╗██╔══██╗████╗  ██║██╔════╝
    ██║   ███████║██████╔╝███████║██╔██╗ ██║██║  ███╗
    ██║   ██╔══██║██╔══██╗██╔══██║██║╚██╗██║██║   ██║
    ██║   ██║  ██║██║  ██║██║  ██║██║ ╚████║╚██████╔╝
    ╚═╝   ╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═══╝ ╚═════╝

 Terminal text animations for Go. Zero allocations.
 Your loop owns the clock; Tarang renders every frame.

 tarang.New(text, effects.Beams(), tarang.FromEnv())
 38 effects · 60 FPS · ANSI truecolor · Bubble Tea v2
 Deterministic seeds, wide Unicode, graceful NO_COLOR.`

// catalog describes an effect's published metadata and default runtime.
type catalogEntry struct {
	Title    string
	Category string
	Summary  string
	Snippet  string
	Duration time.Duration
	// Ready reports whether the recording has passed side-by-side fidelity
	// verification against the reference effect.
	Ready bool
	// Colors are the effect's authentic default hex color stops.
	Colors []string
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
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"binarypath": {
		Title:    "BinaryPath",
		Category: "Retro & Text",
		Summary:  "Sends 0/1 bit streams along Manhattan paths into each glyph",
		Snippet:  "tarang.New(text, effects.BinaryPath())",
		Duration: 1600 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#00d500", "#007500", "#45bf55", "#95ed87"},
	},
	"blackhole": {
		Title:    "Blackhole",
		Category: "Sci-Fi & Cosmic",
		Summary:  "Scatters text into stars, forms an event horizon, then explodes glyphs home",
		Snippet:  "tarang.New(text, effects.Blackhole())",
		Duration: 1900 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff", "#ffcc0d", "#ff194d"},
	},
	"bouncyballs": {
		Title:    "BouncyBalls",
		Category: "Particles & Physics",
		Summary:  "Drops glyphs as bouncing balls that morph back on landing",
		Snippet:  "tarang.New(text, effects.BouncyBalls())",
		Duration: 1400 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#f8ffae", "#43c6ac", "#d1f4a5", "#96e2a4"},
	},
	"bubbles": {
		Title:    "Bubbles",
		Category: "Particles & Physics",
		Summary:  "Floats text in drifting bubble rings and pops them in turn",
		Snippet:  "tarang.New(text, effects.Bubbles())",
		Duration: 1700 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#d33aff", "#7395c4", "#43c2a7", "#02ff7f"},
	},
	"burn": {
		Title:    "Burn",
		Category: "Organic & Weather",
		Summary:  "Ignites text from the bottom and cools glyphs back into place",
		Snippet:  "tarang.New(text, effects.Burn())",
		Duration: 1600 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#00c3ff", "#ffff1c", "#fe650d", "#8a003c"},
	},
	"colorshift": {
		Title:    "ColorShift",
		Category: "Light & Sweeps",
		Summary:  "Moves a gradient wave across static glyphs",
		Snippet:  "tarang.New(text, effects.ColorShift())",
		Duration: 1500 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#e81416", "#ffa500", "#faeb36", "#79c314", "#487de7"},
	},
	"crumble": {
		Title:    "Crumble",
		Category: "Particles & Physics",
		Summary:  "Dissolves text into dust, vacuums it upward, and streams it back",
		Snippet:  "tarang.New(text, effects.Crumble())",
		Duration: 1800 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#5ce1ff", "#ff8c00", "#ffffff"},
	},
	"decrypt": {
		Title:    "Decrypt",
		Category: "Retro & Text",
		Summary:  "Scrambles glyphs randomly before locking the text",
		Snippet:  "tarang.New(text, effects.Decrypt())",
		Duration: 1200 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#008000", "#00cb00", "#00ff00", "#eda000"},
	},
	"errorcorrect": {
		Title:    "ErrorCorrect",
		Category: "Retro & Text",
		Summary:  "Starts with glyph pairs swapped, then slides and flashes them home",
		Snippet:  "tarang.New(text, effects.ErrorCorrect())",
		Duration: 1600 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#e74c3c", "#45bf55", "#8a008a", "#00d1ff"},
	},
	"expand": {
		Title:    "Expand",
		Category: "Motion & Geometry",
		Summary:  "Grows glyphs outward from the canvas center",
		Snippet:  "tarang.New(text, effects.Expand())",
		Duration: 1100 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"fireworks": {
		Title:    "Fireworks",
		Category: "Particles & Physics",
		Summary:  "Launches shells that burst near glyph clusters and settle them",
		Snippet:  "tarang.New(text, effects.Fireworks())",
		Duration: 1800 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#88f7e2", "#44d492", "#f5eb67", "#ffa15c", "#fa233e"},
	},
	"highlight": {
		Title:    "Highlight",
		Category: "Light & Sweeps",
		Summary:  "Sweeps a specular band across text drawn in its final gradient",
		Snippet:  "tarang.New(text, effects.Highlight())",
		Duration: 1200 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"laseretch": {
		Title:    "LaserEtch",
		Category: "Light & Sweeps",
		Summary:  "Etches glyphs row by row with a laser beam",
		Snippet:  "tarang.New(text, effects.LaserEtch())",
		Duration: 1600 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#ffffff", "#376cff", "#ffe680", "#ff7b00"},
	},
	"matrix": {
		Title:    "Matrix",
		Category: "Sci-Fi & Cosmic",
		Summary:  "Falling digital rain resolves into the target text",
		Snippet:  "tarang.New(text, effects.Matrix())",
		Duration: 1800 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#92be92", "#185318", "#dbffdb", "#336b33"},
	},
	"middleout": {
		Title:    "MiddleOut",
		Category: "Motion & Geometry",
		Summary:  "Expands glyphs from the canvas center in two phases",
		Snippet:  "tarang.New(text, effects.MiddleOut())",
		Duration: 1300 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#ffffff", "#8a008a", "#00d1ff"},
	},
	"orbitingvolley": {
		Title:    "OrbitingVolley",
		Category: "Motion & Geometry",
		Summary:  "Fires glyphs inward from four perimeter launchers",
		Snippet:  "tarang.New(text, effects.OrbitingVolley())",
		Duration: 1800 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#ffa15c", "#44d492", "#ffffff"},
	},
	"overflow": {
		Title:    "Overflow",
		Category: "Motion & Geometry",
		Summary:  "Scrolls shuffled rows upward before settling the real rows",
		Snippet:  "tarang.New(text, effects.Overflow())",
		Duration: 1500 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#f2ebc0", "#8dbfb3", "#8a008a", "#00d1ff"},
	},
	"pour": {
		Title:    "Pour",
		Category: "Motion & Geometry",
		Summary:  "Slides glyphs in from outside the canvas in a serpentine sweep",
		Snippet:  "tarang.New(text, effects.Pour())",
		Duration: 1400 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#ffffff", "#8a008a", "#00d1ff"},
	},
	"print": {
		Title:    "Print",
		Category: "Retro & Text",
		Summary:  "Types text line by line like a dot-matrix printer",
		Snippet:  "tarang.New(text, effects.Print())",
		Duration: 1400 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#02b8bd", "#c1f0e3", "#00ffa0"},
	},
	"rain": {
		Title:    "Rain",
		Category: "Organic & Weather",
		Summary:  "Drops glyphs from the top edge into target cells",
		Snippet:  "tarang.New(text, effects.Rain())",
		Duration: 1200 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#488bff", "#b2e7de", "#57eaf7"},
	},
	"randomsequence": {
		Title:    "RandomSequence",
		Category: "Retro & Text",
		Summary:  "Reveals glyphs in a seeded random order",
		Snippet:  "tarang.New(text, effects.RandomSequence())",
		Duration: 1100 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"rings": {
		Title:    "Rings",
		Category: "Motion & Geometry",
		Summary:  "Disperses glyphs into concentric rings that spin and release",
		Snippet:  "tarang.New(text, effects.Rings())",
		Duration: 1800 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#ab48ff", "#e7b2b2", "#fffebd"},
	},
	"scattered": {
		Title:    "Scattered",
		Category: "Particles & Physics",
		Summary:  "Starts glyphs at seeded random cells and converges them home",
		Snippet:  "tarang.New(text, effects.Scattered())",
		Duration: 1300 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#ff9048", "#ab9dff", "#bdffea"},
	},
	"slice": {
		Title:    "Slice",
		Category: "Motion & Geometry",
		Summary:  "Splits text in two halves and slides them together from opposite edges",
		Snippet:  "tarang.New(text, effects.Slice())",
		Duration: 1100 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"slide": {
		Title:    "Slide",
		Category: "Motion & Geometry",
		Summary:  "Slides rows or columns from an edge into place",
		Snippet:  "tarang.New(text, effects.Slide())",
		Duration: 900 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#833ab4", "#fd1d1d", "#fcb045"},
	},
	"smoke": {
		Title:    "Smoke",
		Category: "Organic & Weather",
		Summary:  "Expands a smoke front from a seeded origin, revealing glyphs",
		Snippet:  "tarang.New(text, effects.Smoke())",
		Duration: 1600 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#7a7a7a", "#242424", "#ffffff", "#8a008a"},
	},
	"spotlights": {
		Title:    "Spotlights",
		Category: "Light & Sweeps",
		Summary:  "Roams soft circular lights over dimmed text",
		Snippet:  "tarang.New(text, effects.Spotlights())",
		Duration: 1800 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#ab48ff", "#e7b2b2", "#fffebd"},
	},
	"spray": {
		Title:    "Spray",
		Category: "Motion & Geometry",
		Summary:  "Fires glyphs from a single edge nozzle along curved arcs",
		Snippet:  "tarang.New(text, effects.Spray())",
		Duration: 1300 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"swarm": {
		Title:    "Swarm",
		Category: "Particles & Physics",
		Summary:  "Flies text in as small swarms that peel glyphs off",
		Snippet:  "tarang.New(text, effects.Swarm())",
		Duration: 1600 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#31a0d4", "#f2ea79", "#31b900", "#f0ff65"},
	},
	"sweep": {
		Title:    "Sweep",
		Category: "Light & Sweeps",
		Summary:  "Reveals text in two passes with a directional sweep",
		Snippet:  "tarang.New(text, effects.Sweep())",
		Duration: 1400 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#8a008a", "#00d1ff", "#ffffff"},
	},
	"synthgrid": {
		Title:    "SynthGrid",
		Category: "Sci-Fi & Cosmic",
		Summary:  "Expands a synthwave wireframe grid that dissolves into text",
		Snippet:  "tarang.New(text, effects.SynthGrid())",
		Duration: 1700 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#cc00cc", "#8a008a", "#00d1ff", "#ffffff"},
	},
	"thunderstorm": {
		Title:    "Thunderstorm",
		Category: "Organic & Weather",
		Summary:  "Dims text under rain, then strikes it with lightning",
		Snippet:  "tarang.New(text, effects.Thunderstorm())",
		Duration: 1800 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#68a3e8", "#ef5411", "#8a008a", "#00d1ff"},
	},
	"typewriter": {
		Title:    "Typewriter",
		Category: "Retro & Text",
		Summary:  "Reveals glyphs sequentially with an optional cursor",
		Snippet:  "tarang.New(text, effects.Typewriter())",
		Duration: 800 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#38bdf8", "#818cf8", "#f472b6"},
	},
	"unstable": {
		Title:    "Unstable",
		Category: "Particles & Physics",
		Summary:  "Jitters glyphs, explodes them outward, then pulls them home",
		Snippet:  "tarang.New(text, effects.Unstable())",
		Duration: 1700 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#ff9200", "#8a008a", "#00d1ff"},
	},
	"vhstape": {
		Title:    "VHSTape",
		Category: "Retro & Text",
		Summary:  "Plays text back like an old tape with tracking glitches and snow",
		Snippet:  "tarang.New(text, effects.VHSTape())",
		Duration: 1600 * time.Millisecond,
		Ready:    false,
		Colors:   []string{"#ab48ff", "#e7b2b2", "#ff0000", "#00ff00"},
	},
	"waves": {
		Title:    "Waves",
		Category: "Organic & Weather",
		Summary:  "Sinusoidal block-wave crest sweeps across the text",
		Snippet:  "tarang.New(text, effects.Waves())",
		Duration: 1200 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#f0ff65", "#ffb102", "#31a0d4"},
	},
	"wipe": {
		Title:    "Wipe",
		Category: "Light & Sweeps",
		Summary:  "Directional reveal with a gradient edge",
		Snippet:  "tarang.New(text, effects.Wipe())",
		Duration: 800 * time.Millisecond,
		Ready:    true,
		Colors:   []string{"#833ab4", "#fd1d1d", "#fcb045"},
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
	Name       string   `json:"name"`
	Title      string   `json:"title"`
	Category   string   `json:"category"`
	Summary    string   `json:"summary"`
	Snippet    string   `json:"snippet"`
	Cast       string   `json:"cast"`
	DurationMs int64    `json:"durationMs"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Ready      bool     `json:"ready"`
	Colors     []string `json:"colors"`
}

func main() {
	out := flag.String("out", "site/casts", "output directory for .cast files and manifest.json")
	fps := flag.Int("fps", 60, "frames per second, clamped to [10, 60]")
	hold := flag.Duration("hold", 1800*time.Millisecond, "time to hold the final frame")
	only := flag.String("only", "", "optional comma-separated effect names to regenerate (all when empty)")
	flag.Parse()

	start := time.Now()
	if err := generate(*out, *fps, *hold, splitFilter(*only)); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("generated casts in %s\n", time.Since(start).Round(time.Millisecond))
}

// splitFilter parses a comma-separated effect filter. Blank entries are
// ignored and names are lowercased.
func splitFilter(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.ToLower(strings.TrimSpace(part))
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// generate writes casts and the manifest into outDir. fps is clamped to
// [10, 60] and negative holds become zero. When only is non-empty, just those
// effects are re-recorded but the manifest still lists every effect.
func generate(outDir string, fps int, hold time.Duration, only []string) error {
	fps = clampFPS(fps)
	if hold < 0 {
		hold = 0
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	filter := make(map[string]struct{}, len(only))
	for _, name := range only {
		filter[name] = struct{}{}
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
		var elapsed time.Duration
		_, wanted := filter[name]
		if len(filter) == 0 || wanted {
			var err error
			elapsed, err = writeCast(path, name, fx, dt, hold)
			if err != nil {
				return err
			}
		} else {
			// Keep the existing recording; recover its real duration when possible.
			elapsed = castDuration(path)
		}

		durationMs := elapsed.Milliseconds()
		if durationMs == 0 {
			durationMs = meta.Duration.Milliseconds()
		}

		entries = append(entries, manifestEntry{
			Name:       name,
			Title:      meta.Title,
			Category:   meta.Category,
			Summary:    meta.Summary,
			Snippet:    meta.Snippet,
			Cast:       "casts/" + name + ".cast",
			DurationMs: durationMs,
			Width:      castWidth,
			Height:     castHeight,
			Ready:      meta.Ready,
			Colors:     meta.Colors,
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

// writeCast records one effect to path and returns the animation duration.
func writeCast(path, name string, fx tarang.Effect, dt, hold time.Duration) (elapsed time.Duration, err error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, fmt.Errorf("create cast %s: %w", name, err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close cast %s: %w", name, closeErr)
		}
	}()

	w := bufio.NewWriter(f)
	if elapsed, err = writeCastStream(w, name, fx, dt, hold); err != nil {
		return 0, err
	}
	if err := w.Flush(); err != nil {
		return 0, fmt.Errorf("flush cast %s: %w", name, err)
	}
	return elapsed, nil
}

// castDuration returns the timestamp of the last drawn frame in an existing
// cast so a partial regeneration keeps accurate metadata. The final hold event
// carries empty data and is skipped. Missing or malformed files return zero,
// which callers replace with the catalog default.
func castDuration(path string) time.Duration {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	for i := len(lines) - 1; i >= 1; i-- {
		var event []any
		if err := json.Unmarshal([]byte(lines[i]), &event); err != nil {
			return 0
		}
		if len(event) != 3 {
			return 0
		}
		data, ok := event[2].(string)
		if !ok || data == "" {
			continue
		}
		at, ok := event[0].(float64)
		if !ok {
			return 0
		}
		return time.Duration(at * float64(time.Second))
	}
	return 0
}

// writeCastStream emits the header, the initial clear-and-draw event, one
// cell-diffed event per changed frame, and a final empty event that holds the
// finished text. It returns the animation duration before the hold.
func writeCastStream(w io.Writer, name string, fx tarang.Effect, dt, hold time.Duration) (time.Duration, error) {
	header := castHeader{
		Version: 2,
		Width:   castWidth,
		Height:  castHeight,
		Title:   "tarang / " + name,
		Env:     map[string]string{"TERM": "xterm-256color"},
	}
	if err := writeJSONLine(w, header); err != nil {
		return 0, fmt.Errorf("write header %s: %w", name, err)
	}

	p := tarang.New(centerText(sampleText, castWidth, castHeight), fx,
		tarang.WithSeed(1),
		tarang.WithSize(castWidth, castHeight),
		tarang.WithColorProfile(tarang.ProfileTrueColor),
	)
	prev := tarang.NewFrame(castWidth, castHeight)
	var diffBuf strings.Builder

	initial := "\x1b[?25l\x1b[2J" + diffFrame(&diffBuf, nil, p.Frame())
	if err := writeEvent(w, 0, initial); err != nil {
		return 0, fmt.Errorf("write initial frame %s: %w", name, err)
	}
	copyFrame(prev, p.Frame())

	for frames := 0; frames < maxFrames && !p.Done(); frames++ {
		p.Advance(dt)
		cur := p.Frame()
		patch := diffFrame(&diffBuf, prev, cur)
		if patch == "" {
			continue
		}
		if err := writeEvent(w, p.Elapsed(), patch); err != nil {
			return 0, fmt.Errorf("write frame %s: %w", name, err)
		}
		copyFrame(prev, cur)
	}

	if err := writeEvent(w, p.Elapsed()+hold, ""); err != nil {
		return 0, fmt.Errorf("write hold event %s: %w", name, err)
	}
	return p.Elapsed(), nil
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

// centerText centers text both vertically and horizontally inside a
// width x height canvas. Every non-empty line receives the same left padding so
// block art keeps its internal alignment.
func centerText(text string, width, height int) string {
	lines := strings.Split(text, "\n")
	maxWidth := 0
	for _, line := range lines {
		if w := utf8.RuneCountInString(line); w > maxWidth {
			maxWidth = w
		}
	}

	leftPad := 0
	if width > maxWidth {
		leftPad = (width - maxWidth) / 2
	}
	topPad := 0
	if height > len(lines) {
		topPad = (height - len(lines)) / 2
	}

	pad := strings.Repeat(" ", leftPad)
	out := make([]string, 0, topPad+len(lines))
	for i := 0; i < topPad; i++ {
		out = append(out, "")
	}
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, pad+line)
	}
	return strings.Join(out, "\n")
}

func copyFrame(dst, src *tarang.Frame) {
	w, h := src.Width(), src.Height()
	for y := range h {
		for x := range w {
			c := src.At(x, y)
			if c.Width == 0 {
				continue
			}
			dst.Set(x, y, c)
		}
	}
}

func isBlankCell(c tarang.Cell) bool {
	return (c.Rune == 0 || c.Rune == ' ') && c.Extra == "" && c.Style.IsZero()
}

// diffFrame emits minimal ANSI cursor-positioned updates transforming prev into
// cur. When prev is nil, the screen is assumed freshly cleared so blank cells
// are skipped.
func diffFrame(b *strings.Builder, prev, cur *tarang.Frame) string {
	b.Reset()
	w, h := cur.Width(), cur.Height()
	var active tarang.Style
	lastY, lastX := -1, -1

	for y := range h {
		for x := range w {
			c := cur.At(x, y)
			if c.Width == 0 {
				continue
			}
			if prev == nil {
				if isBlankCell(c) {
					continue
				}
			} else if prev.At(x, y) == c {
				continue
			}

			if y != lastY || x != lastX {
				fmt.Fprintf(b, "\x1b[%d;%dH", y+1, x+1)
			}
			if c.Style != active {
				writeStyleTransition(b, active, c.Style)
				active = c.Style
			}
			switch {
			case c.Extra != "":
				b.WriteString(c.Extra)
			case c.Rune != 0:
				b.WriteRune(c.Rune)
			default:
				b.WriteByte(' ')
			}
			lastY = y
			lastX = x + max(1, int(c.Width))
		}
	}
	if !active.IsZero() {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

// writeStyleTransition emits a single SGR sequence changing cur into next.
func writeStyleTransition(b *strings.Builder, cur, next tarang.Style) {
	if next.IsZero() {
		b.WriteString("\x1b[0m")
		return
	}
	if cur.Attr&^next.Attr != 0 {
		b.WriteString("\x1b[0m")
		cur = tarang.Style{}
	}
	b.WriteString("\x1b[")
	first := true
	writeParam := func(code int) {
		if !first {
			b.WriteByte(';')
		}
		fmt.Fprintf(b, "%d", code)
		first = false
	}
	added := next.Attr &^ cur.Attr
	if added&tarang.AttrBold != 0 {
		writeParam(1)
	}
	if added&tarang.AttrDim != 0 {
		writeParam(2)
	}
	if added&tarang.AttrItalic != 0 {
		writeParam(3)
	}
	if added&tarang.AttrUnderline != 0 {
		writeParam(4)
	}
	if added&tarang.AttrReverse != 0 {
		writeParam(7)
	}
	if next.FG != cur.FG {
		if !first {
			b.WriteByte(';')
		}
		if next.FG.Set {
			fmt.Fprintf(b, "38;2;%d;%d;%d", next.FG.R, next.FG.G, next.FG.B)
		} else {
			b.WriteString("39")
		}
		first = false
	}
	if next.BG != cur.BG {
		if !first {
			b.WriteByte(';')
		}
		if next.BG.Set {
			fmt.Fprintf(b, "48;2;%d;%d;%d", next.BG.R, next.BG.G, next.BG.B)
		} else {
			b.WriteString("49")
		}
	}
	b.WriteByte('m')
}
