package config

import (
	"encoding/json"
	"os"
)

const favoritesFile = "radio_favorites.json"

// Station is a favorite radio station: what it takes to list it and play it.
type Station struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Country string `json:"country,omitempty"`
	Tags    string `json:"tags,omitempty"`
	Codec   string `json:"codec,omitempty"`
	Bitrate int    `json:"bitrate,omitempty"`
}

// LoadFavorites returns the favorite stations, in the order they were added.
//
// A file that cannot be understood is set aside rather than written over:
// unlike the history, the user chose what is in it.
func LoadFavorites() []Station {
	moveFormerDir()
	p, err := filePath(dirName, favoritesFile)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var stations []Station
	if json.Unmarshal(data, &stations) != nil {
		_ = os.Rename(p, p+".bad")
		return nil
	}
	return stations
}

// SaveFavoritesLater takes the favorites as they are now and returns the
// function that writes them, to call off the UI. See Pending.
func SaveFavoritesLater(stations []Station) Pending {
	if stations == nil {
		stations = []Station{} // an empty list, not null
	}
	return favoritesWriter.later(favoritesFile, stations)
}
