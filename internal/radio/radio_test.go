package radio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

// directory answers as Radio Browser would, and records what it was asked.
func directory(t *testing.T, answer string) *url.URL {
	t.Helper()
	var asked url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = *r.URL
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	old := servers
	servers = []string{"http://127.0.0.1:1", srv.URL} // the first one is down
	t.Cleanup(func() { servers = old })
	return &asked
}

func TestStations(t *testing.T) {
	asked := directory(t, `[
		{"stationuuid": "a", "name": " Radio\tOne \u001b[31m", "url_resolved": "http://one.example/live", "country": "The United States Of America", "tags": "jazz,, smooth jazz ", "codec": "MP3", "bitrate": 128},
		{"stationuuid": "b", "name": "Same stream", "url_resolved": "http://one.example/live"},
		{"stationuuid": "c", "name": "A file", "url_resolved": "file:///etc/passwd"},
		{"stationuuid": "d", "name": "", "url_resolved": "http://two.example/live"}
	]`)
	got, err := Stations(context.Background(), Query{Tag: "Smooth Jazz", Country: "US"})
	if err != nil {
		t.Fatal(err)
	}
	// Without the escape, the second one with the same stream, what is not
	// on the web, and the one with no name.
	want := []Station{{ID: "a", Name: "Radio One [31m", URL: "http://one.example/live", Country: "United States", Tags: "jazz, smooth jazz", Codec: "MP3", Bitrate: 128}}
	if !slices.Equal(got, want) {
		t.Fatalf("stations = %+v", got)
	}
	q := asked.Query()
	if q.Get("tag") != "smooth jazz" || q.Get("tagExact") != "true" || q.Get("countrycode") != "US" || q.Get("order") != "votes" || q.Has("name") {
		t.Fatalf("asked %v", q)
	}
}

func TestCountries(t *testing.T) {
	directory(t, `[
		{"name": "The United Kingdom Of Great Britain And Northern Ireland", "iso_3166_1": "GB", "stationcount": 3},
		{"name": "Peru", "iso_3166_1": "PE", "stationcount": 9},
		{"name": "Nowhere", "iso_3166_1": "XX", "stationcount": 0}
	]`)
	got, err := Countries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []Country{{"Peru", "PE", 9}, {"United Kingdom", "GB", 3}}; !slices.Equal(got, want) {
		t.Fatalf("countries = %+v", got)
	}
}

func TestDirectoryErrors(t *testing.T) {
	directory(t, `<html>`)
	if _, err := Stations(context.Background(), Query{}); err == nil {
		t.Fatal("no error for an answer that is not JSON")
	}
}
