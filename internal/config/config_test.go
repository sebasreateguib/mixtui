package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadsPreferencesOfTheFormerName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old, err := path(oldDirName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(`{"photo_artwork": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Load().PhotoArtwork {
		t.Fatal("the former preferences were lost")
	}
	if err := Save(Config{}); err != nil {
		t.Fatal(err)
	}
	if Load().PhotoArtwork {
		t.Fatal("the former preferences replaced the new ones")
	}
}

func TestVisualizerStylePersists(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	want := Config{VisualizerStyle: "Outrun"}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got.VisualizerStyle != want.VisualizerStyle {
		t.Fatalf("visualizer style = %q, want %q", got.VisualizerStyle, want.VisualizerStyle)
	}
}

// The directory of the app's former name is moved, with the history in it.
func TestMovesTheFormerDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	former, err := path(formerDirName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(former), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(former, []byte(`{"visualizer_style": "Outrun"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	history := filepath.Join(filepath.Dir(former), historyFile)
	if err := os.WriteFile(history, []byte(`{"searches": ["lofi"]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := Load().VisualizerStyle; got != "Outrun" {
		t.Fatalf("visualizer style %q after the move", got)
	}
	if got := LoadHistory().Searches; len(got) != 1 || got[0] != "lofi" {
		t.Fatalf("searches %v after the move", got)
	}
	if _, err := os.Stat(filepath.Dir(former)); !os.IsNotExist(err) {
		t.Fatalf("the former directory is still there: %v", err)
	}

	// Once moved, a directory of the former name is left alone.
	if err := Save(Config{VisualizerStyle: "Cava"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(former), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Load().VisualizerStyle; got != "Cava" {
		t.Fatalf("visualizer style %q, want the new one", got)
	}
}
