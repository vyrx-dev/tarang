package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"
)

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	if err := generate(dir, 60, 500*time.Millisecond, nil); err != nil {
		t.Fatalf("generate: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var entries []manifestEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	names := effects.Names()
	if len(names) != 38 {
		t.Fatalf("expected 38 effects, got %d", len(names))
	}
	if len(entries) != len(names) {
		t.Fatalf("manifest has %d entries, want %d", len(entries), len(names))
	}

	for i, name := range names {
		if entries[i].Name != name {
			t.Errorf("manifest[%d].Name = %q, want %q", i, entries[i].Name, name)
		}
	}

	casts, err := filepath.Glob(filepath.Join(dir, "*.cast"))
	if err != nil {
		t.Fatalf("glob casts: %v", err)
	}
	if len(casts) != len(names) {
		t.Fatalf("found %d cast files, want %d", len(casts), len(names))
	}

	for _, entry := range entries {
		if entry.Width != castWidth || entry.Height != castHeight {
			t.Errorf("%s: size = %dx%d, want %dx%d", entry.Name, entry.Width, entry.Height, castWidth, castHeight)
		}
		if entry.Cast != "casts/"+entry.Name+".cast" {
			t.Errorf("%s: cast path = %q", entry.Name, entry.Cast)
		}
		if entry.DurationMs <= 0 {
			t.Errorf("%s: durationMs = %d, want positive", entry.Name, entry.DurationMs)
		}
		if wantReady := catalog[entry.Name].Ready; entry.Ready != wantReady {
			t.Errorf("%s: ready = %v, want %v", entry.Name, entry.Ready, wantReady)
		}
		if len(entry.Colors) < 3 || len(entry.Colors) > 5 {
			t.Errorf("%s: got %d colors, want 3-5", entry.Name, len(entry.Colors))
		}
		for _, color := range entry.Colors {
			if !hexColor.MatchString(color) {
				t.Errorf("%s: invalid color %q, want #rrggbb", entry.Name, color)
			}
		}
		for label, value := range map[string]string{
			"title":    entry.Title,
			"category": entry.Category,
			"summary":  entry.Summary,
			"snippet":  entry.Snippet,
		} {
			if value == "" {
				t.Errorf("%s: empty %s", entry.Name, label)
			}
		}
		parseCast(t, filepath.Join(dir, entry.Name+".cast"))
	}
}

func TestCatalogCoversEffects(t *testing.T) {
	names := effects.Names()
	known := make(map[string]struct{}, len(names))
	readyCount := 0
	for _, name := range names {
		known[name] = struct{}{}
		meta, ok := catalog[name]
		if !ok {
			t.Errorf("missing metadata for effect %q", name)
			continue
		}
		if meta.Title == "" {
			t.Errorf("%s: empty title", name)
		}
		if meta.Category == "" {
			t.Errorf("%s: empty category", name)
		}
		if meta.Summary == "" {
			t.Errorf("%s: empty summary", name)
		}
		if meta.Snippet == "" {
			t.Errorf("%s: empty snippet", name)
		}
		if meta.Duration <= 0 {
			t.Errorf("%s: non-positive duration", name)
		}
		if len(meta.Colors) < 3 || len(meta.Colors) > 5 {
			t.Errorf("%s: got %d colors, want 3-5", name, len(meta.Colors))
		}
		for _, color := range meta.Colors {
			if !hexColor.MatchString(color) {
				t.Errorf("%s: invalid color %q, want #rrggbb", name, color)
			}
		}
		if meta.Ready {
			readyCount++
		}
	}
	if readyCount == 0 {
		t.Error("expected at least one ready effect in catalog")
	}
	for name := range catalog {
		if _, ok := known[name]; !ok {
			t.Errorf("metadata for unknown effect %q", name)
		}
	}
}

func TestCenterText(t *testing.T) {
	out := centerText(sampleText, castWidth, castHeight)
	lines := strings.Split(out, "\n")

	first := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatal("centerText produced no content")
	}

	wantTop := (castHeight - strings.Count(sampleText, "\n") - 1) / 2
	if first != wantTop {
		t.Errorf("first content row = %d, want %d", first, wantTop)
	}

	maxWidth := 0
	for line := range strings.SplitSeq(sampleText, "\n") {
		if w := len([]rune(line)); w > maxWidth {
			maxWidth = w
		}
	}
	wantLeft := (castWidth - maxWidth) / 2
	// The first sample line carries its own leading space; the block padding is
	// added in front of it.
	sampleFirst, _, _ := strings.Cut(sampleText, "\n")
	wantLeft += len(sampleFirst) - len(strings.TrimLeft(sampleFirst, " "))
	content := lines[first]
	if got := len(content) - len(strings.TrimLeft(content, " ")); got != wantLeft {
		t.Errorf("left padding = %d, want %d", got, wantLeft)
	}
	if len([]rune(content)) > castWidth {
		t.Errorf("line width %d exceeds canvas width %d", len([]rune(content)), castWidth)
	}
}

func TestDiffFrame(t *testing.T) {
	a := tarang.NewFrame(4, 2)
	red := tarang.Style{FG: tarang.RGB(255, 0, 0)}
	a.SetRune(0, 0, 'a', red)
	a.SetRune(1, 0, 'b', red)

	var buf strings.Builder
	initial := diffFrame(&buf, nil, a)
	wantInit := "\x1b[1;1H\x1b[38;2;255;0;0mab\x1b[0m"
	if initial != wantInit {
		t.Fatalf("initial diff = %q, want %q", initial, wantInit)
	}

	// Identical frame emits empty patch.
	if same := diffFrame(&buf, a, a); same != "" {
		t.Fatalf("identical diff = %q, want empty", same)
	}

	// Mutate only cell (1,0) and (3,1); untouched cells stay omitted.
	b := tarang.NewFrame(4, 2)
	copyFrame(b, a)
	b.SetRune(1, 0, 'x', red)
	b.SetRune(3, 1, 'z', tarang.Style{})
	patch := diffFrame(&buf, a, b)
	wantPatch := "\x1b[1;2H\x1b[38;2;255;0;0mx\x1b[2;4H\x1b[0mz"
	if patch != wantPatch {
		t.Fatalf("incremental diff = %q, want %q", patch, wantPatch)
	}
}

func TestSplitFilter(t *testing.T) {
	got := splitFilter(" blackhole , ,Waves,")
	want := []string{"blackhole", "waves"}
	if len(got) != len(want) {
		t.Fatalf("splitFilter = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("splitFilter[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestGenerateOnly(t *testing.T) {
	dir := t.TempDir()
	if err := generate(dir, 60, 100*time.Millisecond, []string{"blackhole"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "blackhole.cast")); err != nil {
		t.Fatalf("blackhole cast missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "beams.cast")); !os.IsNotExist(err) {
		t.Errorf("beams cast written despite -only filter: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var entries []manifestEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if len(entries) != len(effects.Names()) {
		t.Fatalf("manifest has %d entries, want %d", len(entries), len(effects.Names()))
	}
	for _, entry := range entries {
		if entry.Name != "blackhole" && entry.DurationMs <= 0 {
			t.Errorf("%s: durationMs = %d, want positive fallback", entry.Name, entry.DurationMs)
		}
	}
}

// parseCast validates one asciinema v2 recording line by line.
func parseCast(t *testing.T, path string) {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) < 4 {
		t.Fatalf("%s: got %d lines, want a header and at least 3 events", filepath.Base(path), len(lines))
	}

	var header castHeader
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatalf("%s: parse header: %v", filepath.Base(path), err)
	}
	if header.Version != 2 {
		t.Errorf("%s: version = %d, want 2", filepath.Base(path), header.Version)
	}
	if header.Width != castWidth || header.Height != castHeight {
		t.Errorf("%s: size = %dx%d, want %dx%d", filepath.Base(path), header.Width, header.Height, castWidth, castHeight)
	}
	if !strings.HasPrefix(header.Title, "tarang / ") {
		t.Errorf("%s: title = %q", filepath.Base(path), header.Title)
	}
	if header.Env["TERM"] != "xterm-256color" {
		t.Errorf("%s: TERM = %q", filepath.Base(path), header.Env["TERM"])
	}

	previous := -1.0
	events := 0
	for i, line := range lines[1:] {
		var event []any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("%s: parse event %d: %v", filepath.Base(path), i, err)
		}
		if len(event) != 3 {
			t.Fatalf("%s: event %d has %d fields, want 3", filepath.Base(path), i, len(event))
		}
		at, ok := event[0].(float64)
		if !ok {
			t.Fatalf("%s: event %d timestamp is %T, want float64", filepath.Base(path), i, event[0])
		}
		kind, ok := event[1].(string)
		if !ok || kind != "o" {
			t.Fatalf("%s: event %d kind = %v, want \"o\"", filepath.Base(path), i, event[1])
		}
		if _, ok := event[2].(string); !ok {
			t.Fatalf("%s: event %d data is %T, want string", filepath.Base(path), i, event[2])
		}
		if at < previous {
			t.Errorf("%s: event %d timestamp %.6f decreased from %.6f", filepath.Base(path), i, at, previous)
		}
		previous = at
		events++
	}
	if events < 3 {
		t.Errorf("%s: got %d events, want at least 3", filepath.Base(path), events)
	}
}
