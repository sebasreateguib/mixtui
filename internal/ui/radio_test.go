package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/cava"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/radio"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

var testStations = []radio.Station{
	{ID: "a", Name: "Radio Uno", URL: "http://one.example/live", Country: "Peru", Tags: "cumbia, salsa", Codec: "MP3", Bitrate: 128},
	{ID: "b", Name: "Радио Два", URL: "http://two.example/live", Country: "Russia", Tags: "rock"},
	{ID: "c", Name: "ラジオ 3 with a very long name that has to be cut somewhere", URL: "http://three.example/live", Country: "Japan", Tags: strings.Repeat("jazz, ", 30), Bitrate: 1411},
}

// radioApp shows the radio with its lists loaded. Its favorites are saved to a
// directory of the test.
func radioApp(t *testing.T) App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return send(t, filledApp(t), press("b"),
		radioCountriesMsg{countries: []radio.Country{{Name: "Japan", Code: "JP", Stations: 1}, {Name: "Peru", Code: "PE", Stations: 12}}},
		radioStationsMsg{stations: testStations},
	)
}

// onAir makes the app believe a station sounds. The tests have no ffmpeg.
func onAir(a App, title string) App {
	a.radio.status.State, a.radio.status.Title, a.radio.status.Elapsed = radio.Playing, title, 65*time.Second
	a.syncNowPlayingPanel()
	return a
}

func wantOn(t *testing.T, a App, texts ...string) {
	t.Helper()
	screen := checkScreen(t, a)
	for _, want := range texts {
		if !strings.Contains(screen, want) {
			t.Fatalf("the screen lacks %q:\n%s", want, screen)
		}
	}
}

func TestRadioShowsStations(t *testing.T) {
	a := radioApp(t)
	if !a.radio.on || a.focus != panelTracks {
		t.Fatal("b did not show the radio")
	}
	wantOn(t, a, "Radio - Top stations", "Favorites", "Countries", "Genres", "Radio Uno", "Peru", "cumbia", "kbps", "1411", "Visualizer")
	if got := a.source().brand(); got != radioBrand {
		t.Fatalf("brand = %q", got)
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 60, Height: 16}, {Width: 80, Height: 24}, {Width: 220, Height: 60}} {
		wantOn(t, send(t, a, size), "Radio")
	}
	if a = send(t, a, press("b")); a.radio.on || !strings.Contains(checkScreen(t, a), "Tracks") {
		t.Fatal("b did not go back to Apple Music")
	}
}

func TestRadioAndYouTubeTakeTurns(t *testing.T) {
	a := send(t, radioApp(t), press("y"))
	if a.radio.on || !a.yt.on {
		t.Fatal("y did not go from the radio to YouTube")
	}
	if a = send(t, a, press("b")); !a.radio.on || a.yt.on {
		t.Fatal("b did not go from YouTube to the radio")
	}
}

func TestRadioPlays(t *testing.T) {
	a := send(t, radioApp(t), press("enter"))
	if st := a.radio.status; !st.Active() || st.Station != testStations[0] {
		t.Fatalf("status = %+v", st)
	}
	a = onAir(a, "")
	wantOn(t, a, "▶ Playing", "● LIVE", "1:05", "◉ Radio", "ON AIR", "Up Next")
	if np := a.displayedNowPlaying(); np.Track.Name != "Radio Uno" || np.Track.Artist != "Peru" {
		t.Fatalf("%+v", np.Track)
	}

	// The song, when the station says it.
	a = onAir(a, "Los Mirlos - La Danza de los Mirlos")
	if tr := a.displayedNowPlaying().Track; tr.Name != "La Danza de los Mirlos" || tr.Artist != "Los Mirlos" || tr.Album != "Radio Uno" {
		t.Fatalf("%+v", tr)
	}
	a = onAir(a, "The news")
	if tr := a.displayedNowPlaying().Track; tr.Name != "The news" || tr.Artist != "Radio Uno" || tr.Album != "Peru" {
		t.Fatalf("%+v", tr)
	}

	// n and p go through the list it was started from, whatever is shown.
	a = send(t, a, press("b"), press("n"))
	if a.radio.status.Station != testStations[1] {
		t.Fatalf("n: %+v", a.radio.status)
	}
	a = send(t, a, press("p"), press("p"))
	if a.radio.status.Station != testStations[0] || a.notice != "End of the list" {
		t.Fatalf("p: %+v, %q", a.radio.status, a.notice)
	}
	if a = send(t, a, press("+")); a.radio.status.Volume != 85 || a.nowPlaying.Volume != 70 {
		t.Fatalf("volume %d, of Music %d", a.radio.status.Volume, a.nowPlaying.Volume)
	}
	if a = send(t, a, press("x")); a.radioActive() || a.displayedNowPlaying().Track.Name != a.nowPlaying.Track.Name {
		t.Fatal("x did not stop the radio")
	}
}

// A station that fails stays loaded: n goes on to the next one, instead of
// skipping a song of Apple Music.
func TestRadioFailure(t *testing.T) {
	a := send(t, radioApp(t), press("enter"))
	deadline := time.Now().Add(5 * time.Second)
	for a.radio.player.Status().State != radio.Failed && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	a = send(t, a, radioFailedMsg{Station: testStations[0], Err: errors.New("off the air")})
	if !a.radioActive() || a.notice != "Radio Uno: off the air" {
		t.Fatalf("%+v, %q", a.radio.status, a.notice)
	}
	wantOn(t, a, "■ Stopped")
	if a = send(t, a, press("n")); a.radio.status.Station != testStations[1] {
		t.Fatalf("n after a failure: %+v", a.radio.status)
	}
	// The failure of a station that is not there anymore says nothing.
	a.notice = ""
	if a = send(t, a, radioFailedMsg{Station: testStations[0], Err: errors.New("late")}); a.notice != "" {
		t.Fatalf("notice = %q", a.notice)
	}
}

// Only one thing sounds at a time.
func TestRadioMakesWay(t *testing.T) {
	// Music started from somewhere else.
	a := onAir(send(t, radioApp(t), press("enter")), "")
	track := a.nowPlaying.Track
	a = send(t, a, nowPlayingMsg{Track: track, State: models.StatePaused}, nowPlayingMsg{Track: track, State: models.StatePlaying})
	if a.radio.status.State == radio.Playing {
		t.Fatal("the radio goes on over Music")
	}

	// A track of the library.
	a = send(t, onAir(send(t, radioApp(t), press("enter")), ""), press("b"), press("4"), press("enter"))
	if a.radioActive() {
		t.Fatal("the radio goes on over a track")
	}

	// A video.
	a = send(t, filledApp(t), press("y"), ytSearchMsg{seq: 0, query: "q", videos: []youtube.Video{{ID: "iAzFA9-1tuw", Title: "Video", Channel: "Chan", Duration: 60}}}, press("enter"), press("b"), radioStationsMsg{stations: testStations}, press("enter"))
	if !a.radioActive() || a.ytActive() {
		t.Fatal("the station did not start")
	}
	a = send(t, a, press("y"), press("enter"))
	if a.radioActive() || !a.ytActive() {
		t.Fatal("the radio goes on over a video")
	}
	a = send(t, a, press("b"), press("enter"))
	if !a.radioActive() || a.ytActive() {
		t.Fatal("the video goes on over the radio")
	}
}

func TestRadioLists(t *testing.T) {
	a := send(t, radioApp(t), press("2"), press("j"), press("j"))
	// Peru is shown once the cursor rests on it.
	a = send(t, a, radioPreviewMsg{a.radio.previewSeq - 1})
	if a.radio.query != (radio.Query{}) {
		t.Fatal("a country passed over was asked for")
	}
	a = send(t, a, radioPreviewMsg{a.radio.previewSeq})
	if a.radio.query != (radio.Query{Country: "PE"}) || a.radio.loaded {
		t.Fatalf("query = %+v", a.radio.query)
	}
	a = send(t, a, radioStationsMsg{query: radio.Query{Country: "PE"}, stations: testStations[:1]})
	wantOn(t, a, "Radio - Peru", "Radio Uno")

	// A late answer does not replace what is shown.
	a = send(t, a, radioStationsMsg{query: radio.Query{Country: "JP"}, stations: testStations[2:]})
	if len(a.radio.shown) != 1 || a.radio.shown[0] != testStations[0] {
		t.Fatalf("shown = %v", a.radio.shown)
	}
	// But it is kept: no need to wait for Japan.
	if a = send(t, a, press("k")); a.radio.query.Country != "JP" || !a.radio.loaded {
		t.Fatalf("query = %+v, loaded %v", a.radio.query, a.radio.loaded)
	}
}

func TestRadioFilters(t *testing.T) {
	typed := func(a App, text string) App {
		for _, r := range text {
			a = send(t, a, press(string(r)))
		}
		return a
	}
	// The keys go to the filter while it is typed.
	a := typed(send(t, radioApp(t), press("2"), press("f")), "per")
	if !a.radio.on || a.radio.sides[radioCountries].Len() != 1 {
		t.Fatalf("%d countries match", a.radio.sides[radioCountries].Len())
	}
	a = send(t, a, press("enter"))
	if a.radio.query != (radio.Query{Country: "PE"}) || a.focus != panelTracks {
		t.Fatalf("query = %+v", a.radio.query)
	}
	a = send(t, a, press("esc"), press("esc"))
	if a.focus != radioCountries || a.radio.sides[radioCountries].Filtered() {
		t.Fatal("esc did not clear the filter")
	}

	// Any tag of the directory, not only the genres listed.
	a = send(t, typed(send(t, a, press("3"), press("f")), "shoegaze"), press("enter"))
	if a.radio.query != (radio.Query{Tag: "shoegaze"}) || a.radio.sides[radioGenres].Filtered() {
		t.Fatalf("query = %+v", a.radio.query)
	}
}

func TestRadioSearch(t *testing.T) {
	a := send(t, radioApp(t), press("/"))
	wantOn(t, a, "Search stations")
	for _, r := range "uno" {
		a = send(t, a, press(string(r)))
	}
	a = send(t, a, press("enter"))
	if a.radio.query != (radio.Query{Name: "uno"}) {
		t.Fatalf("query = %+v", a.radio.query)
	}
	a = send(t, a, radioStationsMsg{query: a.radio.query, err: errors.New("the radio directory did not answer")})
	wantOn(t, a, "Radio - Search: uno", "Press R to retry")
	if a.radio.loaded {
		t.Fatal("a failed search counts as loaded")
	}
}

func TestRadioFavorites(t *testing.T) {
	a := radioApp(t)
	m, cmd := send(t, a, press("j")).Update(press("f"))
	a = m.(App)
	runAll(cmd)
	wantOn(t, a, "♥ Радио Два", "Added to favorites")
	if a.radio.list.SelectedIndex() != 2 {
		t.Fatal("the selection moved")
	}
	saved := config.LoadFavorites()
	if len(saved) != 1 || radio.Station(saved[0]) != testStations[1] {
		t.Fatalf("saved = %+v", saved)
	}

	// Played and removed from its own list.
	a = send(t, a, press("1"), press("enter"))
	if a.radio.status.Station != testStations[1] || len(a.radio.queue) != 1 {
		t.Fatalf("status = %+v", a.radio.status)
	}
	m, cmd = a.Update(press("f"))
	a = m.(App)
	runAll(cmd)
	if len(a.radio.favorites) != 0 || len(config.LoadFavorites()) != 0 || strings.Contains(checkScreen(t, a), "♥") {
		t.Fatal("still a favorite")
	}
	send(t, a, press("f"), press("enter")) // nothing selected
}

// runAll runs the commands that write the favorites.
func runAll(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			runAll(c)
		}
	}
}

func TestRadioHasNoLyrics(t *testing.T) {
	a := onAir(send(t, radioApp(t), press("enter")), "Toto - Africa")
	a = send(t, a, press("L"))
	if a.lyrics.loading || a.lyrics.key != "" {
		t.Fatal("lyrics were looked for")
	}
	wantOn(t, a, "No lyrics for the radio")
}

// The radio of Now Playing moves with the sound, and with the ticks when there
// is no cava.
func TestRadioSetMoves(t *testing.T) {
	a := send(t, radioApp(t), press("enter"))
	a = onAir(a, "")
	before := a.nowPlayingPanel.ViewKey(a.tick, false)
	a.radio.movedAt = time.Now().Add(-time.Second)
	a = send(t, a, tickMsg{})
	a = onAir(a, "")
	if a.nowPlayingPanel.ViewKey(a.tick, false) == before {
		t.Fatal("the needle does not move without cava")
	}
	// With YouTube on screen there is no visualizer, but the radio needs it.
	a = onAir(send(t, a, press("y")), "")
	if a.visualizerVisible() || !a.radioSetVisible() {
		t.Fatal("the radio is not moved over YouTube")
	}
}

func TestVisualizerFollowsTheRadio(t *testing.T) {
	a := send(t, radioApp(t), nowPlayingMsg{State: models.StatePaused}, press("enter"))
	loud := func() visualizerMsg { return visualizerMsg(cava.Event{Levels: []byte{200, 200}}) }
	a.visLevels = nil
	if a = send(t, a, loud()); a.visLevels[0] != 0 {
		t.Fatal("the bars move while nothing sounds")
	}
	if a = send(t, onAir(a, ""), loud()); a.visLevels[0] != 200 || !a.visualizerVisible() {
		t.Fatal("the bars do not follow the radio")
	}
	if a = send(t, a, press("z")); !a.fullVisualizer() {
		t.Fatal("z did not show the visualizer full screen")
	}
}
