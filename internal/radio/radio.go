// Package radio finds internet radio stations and plays them.
//
// The stations come from Radio Browser (radio-browser.info), a free directory
// kept by its community: no account or API key is involved. ffmpeg plays them.
package radio

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// StationLimit is the most stations of a list, the most voted ones.
	StationLimit = 200

	userAgent   = "mixtui (https://github.com/sebasreateguib/mixtui)"
	maxResponse = 16 << 20
)

// servers are tried in order. The second name is all the servers there are,
// for when the first one is down or gone.
var servers = []string{
	"https://de1.api.radio-browser.info",
	"https://all.api.radio-browser.info",
}

var client = &http.Client{Timeout: 12 * time.Second}

// Station is a radio station of the directory.
type Station struct {
	ID      string // of the directory, which keeps it when the URL changes
	Name    string
	URL     string // of the stream, or of a playlist with it
	Country string
	Tags    string // separated by ", "
	Codec   string
	Bitrate int // kbps, 0 if unknown
}

// Country is a country with stations.
type Country struct {
	Name, Code string
	Stations   int
}

// Query selects stations: those of a country, with a tag, or with a name that
// has some text. An empty one selects them all.
type Query struct {
	Name    string
	Country string // two letter code
	Tag     string // the whole tag, not a part of it
}

func (q Query) values() url.Values {
	v := url.Values{
		"limit":      {strconv.Itoa(StationLimit)},
		"order":      {"votes"},
		"reverse":    {"true"},
		"hidebroken": {"true"},
	}
	if q.Name != "" {
		v.Set("name", q.Name)
	}
	if q.Country != "" {
		v.Set("countrycode", q.Country)
	}
	if q.Tag != "" {
		v.Set("tag", strings.ToLower(q.Tag))
		v.Set("tagExact", "true")
	}
	return v
}

// Stations returns the stations of q, the most voted first.
func Stations(ctx context.Context, q Query) ([]Station, error) {
	var found []struct {
		ID      string `json:"stationuuid"`
		Name    string `json:"name"`
		URL     string `json:"url_resolved"`
		Country string `json:"country"`
		Tags    string `json:"tags"`
		Codec   string `json:"codec"`
		Bitrate int    `json:"bitrate"`
	}
	if err := get(ctx, "/json/stations/search", q.values(), &found); err != nil {
		return nil, err
	}
	stations := make([]Station, 0, len(found))
	seen := map[string]bool{}
	for _, f := range found {
		s := Station{
			ID: f.ID, Name: clean(f.Name), URL: strings.TrimSpace(f.URL),
			Country: countryName(f.Country), Tags: tags(f.Tags), Codec: clean(f.Codec), Bitrate: max(0, f.Bitrate),
		}
		if s.Name == "" || !playable(s.URL) || seen[s.URL] {
			continue
		}
		seen[s.URL] = true
		stations = append(stations, s)
	}
	return stations, nil
}

// Countries returns the countries with stations, by name.
func Countries(ctx context.Context) ([]Country, error) {
	var found []struct {
		Name  string `json:"name"`
		Code  string `json:"iso_3166_1"`
		Count int    `json:"stationcount"`
	}
	if err := get(ctx, "/json/countries", url.Values{"hidebroken": {"true"}}, &found); err != nil {
		return nil, err
	}
	var countries []Country
	for _, f := range found {
		if name := countryName(f.Name); name != "" && len(f.Code) == 2 && f.Count > 0 {
			countries = append(countries, Country{Name: name, Code: f.Code, Stations: f.Count})
		}
	}
	slices.SortFunc(countries, func(a, b Country) int { return cmp.Compare(a.Name, b.Name) })
	return countries, nil
}

// get asks the directory, at the first server that answers.
func get(ctx context.Context, path string, values url.Values, v any) error {
	var err error
	for _, server := range servers {
		if err = getFrom(ctx, server+path+"?"+values.Encode(), v); err == nil || ctx.Err() != nil {
			return err
		}
	}
	return err
}

func getFrom(ctx context.Context, address string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("the radio directory did not answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the radio directory answered %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(v); err != nil {
		return errors.New("the radio directory sent something else than stations")
	}
	return nil
}

// playable reports whether address is one to open. Anyone can add a station
// to the directory: nothing but the web is opened for one.
func playable(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// clean makes text from a station safe to draw: without the control
// characters that would move the cursor or change the colors, in one line.
func clean(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

// countryName shortens the names that the directory writes with an article.
func countryName(name string) string {
	name = strings.TrimPrefix(clean(name), "The ")
	switch name {
	case "United States Of America":
		return "United States"
	case "United Kingdom Of Great Britain And Northern Ireland":
		return "United Kingdom"
	}
	return name
}

func tags(list string) string {
	var out []string
	for _, t := range strings.Split(list, ",") {
		if t = clean(t); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, ", ")
}

// Genres are the genres offered, each the tag of its stations. The tags of the
// directory are written by anyone, and the most used ones include countries,
// languages and words such as "fm", so they are not listed as they come.
var Genres = []string{
	"60s", "70s", "80s", "90s", "00s",
	"Alternative", "Ambient", "Anime", "Bachata", "Blues", "Bollywood", "Chillout", "Christian", "Christmas",
	"Classic Hits", "Classic Rock", "Classical", "Comedy", "Country", "Cumbia", "Dance", "Deep House", "Disco",
	"Drum and Bass", "Dubstep", "Easy Listening", "Electronic", "Eurodance", "Folk", "Funk", "Gospel", "Hard Rock",
	"Hip Hop", "Hits", "House", "Indie", "Italo Disco", "J-Pop", "Jazz", "K-Pop", "Latin", "Lo-Fi", "Lounge", "Merengue",
	"Metal", "New Age", "New Wave", "News", "Oldies", "Opera", "Piano", "Pop", "Progressive Rock", "Public Radio",
	"Punk", "R&B", "Rap", "Reggae", "Reggaeton", "Rock", "Romantic", "Salsa", "Smooth Jazz", "Soul", "Soundtrack",
	"Sports", "Synthwave", "Talk", "Tango", "Techno", "Trance", "Trap", "Tropical", "World Music",
}
