package config

import (
	"encoding/json"
	"os"
	"time"
)

// DJ is how the Super DJ works: the AI that chooses, asked for the first time
// it is opened, and how long each one takes to answer, in seconds.
type DJ struct {
	Brain   string             `json:"brain,omitempty"`
	Model   string             `json:"model,omitempty"`
	Seconds map[string]float64 `json:"seconds,omitempty"`
}

// DJSet is a set that the Super DJ made.
type DJSet struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Message string    `json:"message,omitempty"`
	Request string    `json:"request,omitempty"` // in the words of the user, if they wrote it
	Made    time.Time `json:"made"`
	Saved   string    `json:"saved,omitempty"` // name of its playlist in Music
	Songs   []DJSong  `json:"songs"`
}

// DJSong is a song of a set. ID is the one Music gives it.
type DJSong struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration,omitempty"`
}

const djFile = "dj_sets.json"

// LoadDJSets returns the sets, newest first. Like the favorites, a file that
// cannot be understood is set aside rather than written over.
func LoadDJSets() []DJSet {
	moveFormerDir()
	p, err := filePath(dirName, djFile)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var sets []DJSet
	if json.Unmarshal(data, &sets) != nil {
		_ = os.Rename(p, p+".bad")
		return nil
	}
	return sets
}

// SaveDJSetsLater takes the sets as they are now and returns the function that
// writes them, to call off the UI. See Pending.
func SaveDJSetsLater(sets []DJSet) Pending {
	return djWriter.later(djFile, sets)
}
