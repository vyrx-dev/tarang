package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/tarang/effects"
)

func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	if err := generate(dir, 30, 500*time.Millisecond); err != nil {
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
	}
	for name := range catalog {
		if _, ok := known[name]; !ok {
			t.Errorf("metadata for unknown effect %q", name)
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
