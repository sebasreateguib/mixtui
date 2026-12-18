package config

import (
	"os"
	"slices"
	"testing"
)

func TestFavorites(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got := LoadFavorites(); got != nil {
		t.Fatalf("favorites before saving any: %v", got)
	}
	want := []Station{{ID: "a", Name: "One", URL: "http://one.example", Country: "Peru", Tags: "jazz", Codec: "MP3", Bitrate: 128}, {Name: "Two", URL: "http://two.example"}}
	if err := SaveFavoritesLater(want)(); err != nil {
		t.Fatal(err)
	}
	if got := LoadFavorites(); !slices.Equal(got, want) {
		t.Fatalf("favorites = %v", got)
	}

	// A broken file is kept aside.
	p, err := filePath(dirName, favoritesFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("[{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadFavorites(); got != nil {
		t.Fatalf("favorites of a broken file: %v", got)
	}
	if data, err := os.ReadFile(p + ".bad"); err != nil || string(data) != "[{" {
		t.Fatalf("the broken file was lost: %q, %v", data, err)
	}
}
