package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
)

// History is what the app keeps of YouTube between runs, newest first. It is
// app data rather than preferences, so it has a file of its own: a problem
// with it never costs the preferences, and it can be deleted alone.
type History struct {
	Searches []string `json:"searches,omitempty"`
	Videos   []Video  `json:"videos,omitempty"`
}

// Video is a video of the history: what it takes to list it and play it again.
type Video struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Duration float64 `json:"duration,omitempty"`
	Verified bool    `json:"verified,omitempty"`
}

// LoadHistory returns the saved history, or an empty one.
//
// The history used to be in the preferences. When there is no history file
// yet it is taken from there, and written to its own file at once: the
// preferences no longer keep it, so their next save would lose it.
func LoadHistory() History {
	moveFormerDir()
	var h History
	p, err := filePath(dirName, historyFile)
	if err != nil {
		return h
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		if h = legacyHistory(); len(h.Searches) > 0 || len(h.Videos) > 0 {
			_ = SaveHistory(h)
		}
		return h
	}
	if err != nil || json.Unmarshal(data, &h) != nil {
		return History{}
	}
	return h
}

// legacyHistory reads the history from the preferences, where it was first.
func legacyHistory() History {
	var old struct {
		Searches []string `json:"youtube_searches"`
		Videos   []Video  `json:"youtube_history"`
	}
	if data, err := read(dirName); err == nil {
		_ = json.Unmarshal(data, &old)
	}
	return History{Searches: old.Searches, Videos: old.Videos}
}

// SaveHistory writes the history now. See SaveHistoryLater.
func SaveHistory(h History) error { return SaveHistoryLater(h)() }

// SaveHistoryLater takes the history as it is now and returns the function
// that writes it, to call off the UI. See Pending.
func SaveHistoryLater(h History) Pending {
	return historyWriter.later(historyFile, h)
}
