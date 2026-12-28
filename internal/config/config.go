// Package config stores the user's preferences between runs.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type Config struct {
	// PhotoArtwork shows the real album art instead of the pixelated one.
	PhotoArtwork bool `json:"photo_artwork"`

	// AnimatedArtwork shows the animated cover of the albums that have one, in
	// place of the photo. It only counts with PhotoArtwork.
	AnimatedArtwork bool `json:"animated_artwork,omitempty"`

	// VisualizerStyle is the selected audio visualizer renderer.
	VisualizerStyle string `json:"visualizer_style,omitempty"`

	// StartMode is what the player shows when it opens, one of the Start
	// constants, or empty if it was never chosen.
	StartMode string `json:"start_mode,omitempty"`

	// Theme is the name of the color theme, or empty for the default one.
	Theme string `json:"theme,omitempty"`

	// VideoQuality is the quality YouTube videos play at, such as "720p",
	// or empty to choose it from the size of the picture.
	VideoQuality string `json:"video_quality,omitempty"`

	// VideoCacheMB is the most room, in megabytes, that the YouTube videos
	// played lately take on disk. 0 saves none, and without it there is a
	// default (see youtube.Store).
	VideoCacheMB *int `json:"video_cache_mb,omitempty"`

	// VideoLoad is how long YouTube videos take to start, in seconds from each
	// stage (see youtube.Estimates).
	VideoLoad []float64 `json:"video_load,omitempty"`

	// Playing is the last track the player started, and the list it is from.
	// Music does not go on with that list by itself, so after a restart the
	// player takes over again if the track is still playing.
	Playing *Playing `json:"playing,omitempty"`

	// DJ is how the Super DJ works.
	DJ DJ `json:"dj,omitzero"`
}

// Values of StartMode.
const (
	StartMusic   = "music"
	StartYouTube = "youtube"
	StartRadio   = "radio"
)

// Playing is a track of a list: Kind is "playlist", "artist", "album", "library"
// or "set", and Value the name of the playlist, artist or album, or the ID of
// the set of the Super DJ.
type Playing struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
}

const (
	dirName = "mixtui"
	// formerDirName is the directory of the app while it was called
	// applemusictui: it is moved to dirName (see moveFormerDir).
	formerDirName = "applemusictui"
	oldDirName    = "sr-player" // an earlier name, whose preferences are read
)

// moveFormerDir renames the directory of the app's former name, so that the
// preferences and the history go on. It does nothing once dirName exists.
func moveFormerDir() {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	to := filepath.Join(dir, dirName)
	if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	_ = os.Rename(filepath.Join(dir, formerDirName), to)
}

// configFile and historyFile are the files in the app's directory.
const (
	configFile  = "config.json"
	historyFile = "history.json"
)

func path(dirName string) (string, error) {
	return filePath(dirName, configFile)
}

func filePath(dirName, file string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, dirName, file), nil
}

func read(name string) ([]byte, error) {
	p, err := path(name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// Load returns the saved preferences, or the defaults if there are none.
func Load() Config {
	moveFormerDir()
	var c Config
	data, err := read(dirName)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = read(oldDirName)
	}
	if err != nil {
		return c
	}
	if json.Unmarshal(data, &c) != nil {
		return Config{}
	}
	return c
}

// Save writes the preferences now. See SaveLater.
func Save(c Config) error { return SaveLater(c)() }

// SaveLater takes the preferences as they are now and returns the function
// that writes them, to call off the UI. See Pending.
func SaveLater(c Config) Pending {
	return configWriter.later(configFile, c)
}
