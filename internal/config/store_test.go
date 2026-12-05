package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A save that finishes after a newer one does not bring back its older state.
func TestSavesKeepTheirOrder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	older := SaveLater(Config{VisualizerStyle: "older"})
	newer := SaveLater(Config{VisualizerStyle: "newer"})
	if err := newer(); err != nil {
		t.Fatal(err)
	}
	if err := older(); err != nil {
		t.Fatal(err)
	}
	if got := Load().VisualizerStyle; got != "newer" {
		t.Fatalf("visualizer style = %q, the older save won", got)
	}

	h1 := SaveHistoryLater(History{Searches: []string{"older"}})
	h2 := SaveHistoryLater(History{Searches: []string{"newer"}})
	_, _ = h2(), h1()
	if got := LoadHistory().Searches; !slices.Equal(got, []string{"newer"}) {
		t.Fatalf("searches = %q, the older save won", got)
	}
}

// Writing replaces the file through a temporary one, which does not stay.
func TestWriteAtomicReplacesTheFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new dir")
	p := filepath.Join(dir, "f.json")
	for _, data := range []string{"first\n", "second\n"} {
		if err := writeAtomic(p, []byte(data)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(p); string(got) != data {
			t.Fatalf("file holds %q, want %q", got, data)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("%d files left in the directory, want only f.json", len(entries))
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o644 {
		t.Fatalf("permissions %v", info.Mode().Perm())
	}
}

// The history first kept in the preferences moves to its own file, and the
// next save of the preferences does not lose it.
func TestHistoryMovesOutOfThePreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p, _ := path(dirName)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	old := `{"photo_artwork": true, "youtube_searches": ["lofi"],
		"youtube_history": [{"id": "aaaaaaaaaaa", "title": "First", "channel": "Chan", "verified": true}]}`
	if err := os.WriteFile(p, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}

	want := History{Searches: []string{"lofi"}, Videos: []Video{{ID: "aaaaaaaaaaa", Title: "First", Channel: "Chan", Verified: true}}}
	check := func(when string) {
		t.Helper()
		h := LoadHistory()
		if !slices.Equal(h.Searches, want.Searches) || !slices.Equal(h.Videos, want.Videos) {
			t.Fatalf("%s: history = %+v", when, h)
		}
	}
	check("first load")
	cfg := Load()
	if !cfg.PhotoArtwork {
		t.Fatal("the preferences were lost")
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	check("after the preferences were saved without it")
}

// A broken history costs the history only.
func TestBrokenHistory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Save(Config{PhotoArtwork: true}); err != nil {
		t.Fatal(err)
	}
	p, _ := filePath(dirName, historyFile)
	if err := os.WriteFile(p, []byte(`{"searches": ["cut`), 0o644); err != nil {
		t.Fatal(err)
	}
	if h := LoadHistory(); len(h.Searches) != 0 || !Load().PhotoArtwork {
		t.Fatalf("history %+v, preferences %+v", h, Load())
	}
}
