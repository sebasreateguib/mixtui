package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/radio"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
)

// source is where what the main panels show comes from.
type source int

const (
	srcMusic source = iota
	srcYouTube
	srcRadio
	srcDJ
)

// source is the mode the app is in. What plays may be from another one.
func (a App) source() source {
	switch {
	case a.yt.on:
		return srcYouTube
	case a.radio.on:
		return srcRadio
	case a.dj.on:
		return srcDJ
	}
	return srcMusic
}

// While the radio is shown, the lists on the left are its own.
const (
	radioFavorites = panelPlaylists
	radioCountries = panelArtists
	radioGenres    = panelAlbums

	radioTimeout = 30 * time.Second

	// radioSetIdle is how long without a frame of cava the radio of Now
	// Playing waits before it moves with the ticks.
	radioSetIdle = 100 * time.Millisecond

	// radioPreviewDelay is longer than that of the library: each country is a
	// request to a directory kept by volunteers.
	radioPreviewDelay = 300 * time.Millisecond
)

// radioState is everything about the radio. With it on, the main column lists
// stations instead of tracks, above the same visualizer.
//
// While a station is loaded the playback keys (space, n, p, + -) act on it, and
// the player bar and Now Playing show it. Only one thing sounds at a time:
// Apple Music is paused when a station starts, and a video stopped.
type radioState struct {
	on    bool
	list  panels.TrackList
	sides [sideLists]panels.SideList

	favorites []radio.Station // in the order they were added, kept between runs
	countries []radio.Country

	query      radio.Query     // of the stations shown
	shown      []radio.Station // the stations in list
	loaded     bool            // the stations of query have arrived
	previewSeq int
	known      map[radio.Query][]radio.Station // the lists of this run

	queue  []radio.Station   // list the current station was started from
	index  int               // of the current station in queue
	upNext panels.QueuePanel // queue, shown in Up Next while a station is loaded

	status radio.Status // refreshed every tick
	player *radio.Player

	movedAt time.Time // when the radio of Now Playing last moved
}

type radioStationsMsg struct {
	query    radio.Query
	stations []radio.Station
	err      error
}

type radioCountriesMsg struct {
	countries []radio.Country
	err       error
}

// radioPreviewMsg loads the selection of a list, unless it moved meanwhile.
type radioPreviewMsg struct{ seq int }

type radioFailedMsg radio.Failure

func newRadioState(favorites []config.Station) radioState {
	r := radioState{
		list: panels.NewTrackList(),
		sides: [sideLists]panels.SideList{
			panels.NewSideList("1", "Favorites"),
			panels.NewSideList("2", "Countries"),
			panels.NewSideList("3", "Genres"),
		},
		upNext: panels.NewQueuePanel(),
		known:  map[radio.Query][]radio.Station{},
		player: radio.NewPlayer(),
	}
	for _, f := range favorites {
		r.favorites = append(r.favorites, radio.Station(f))
	}
	genres := []panels.SideItem{{Label: "All genres"}}
	for _, g := range radio.Genres {
		genres = append(genres, panels.SideItem{Label: g, Value: g})
	}
	r.sides[radioGenres].SetItems(genres)
	r.sides[radioFavorites].SetEmpty("Press f on a station")
	r.sides[radioFavorites].SetItems(favoriteItems(r.favorites))
	r.list.SetLoading(panels.KindRadio, "")
	return r
}

func favoriteItems(stations []radio.Station) []panels.SideItem {
	items := make([]panels.SideItem, len(stations))
	for i, s := range stations {
		items[i] = panels.SideItem{Label: s.Name, Value: s.URL}
	}
	return items
}

func (a App) waitRadio() tea.Cmd {
	failures := a.radio.player.Failures()
	return func() tea.Msg { return radioFailedMsg(<-failures) }
}

// radioActive reports whether a station is loaded.
func (a App) radioActive() bool { return a.radio.status.Active() }

// moveRadioSet moves the radio drawn in Now Playing to the present: with each
// frame of cava, or with the ticks when there are none.
func (a *App) moveRadioSet(now time.Time) {
	if a.radioActive() && !a.radio.movedAt.IsZero() {
		a.nowPlayingPanel.MoveRadio(a.visLevels, min(now.Sub(a.radio.movedAt).Seconds(), 0.2))
	}
	a.radio.movedAt = now
}

// radioSetVisible reports whether the radio is drawn, which needs the levels of
// the sound.
func (a App) radioSetVisible() bool {
	return a.radioActive() && a.layout.complete() && !a.fullVisualizer() && !a.fullVideo() && !a.layout.tooSmall()
}

// sounding reports whether what the visualizer follows is playing.
func (a App) sounding() bool {
	return a.isPlaying() || a.radio.status.State == radio.Playing
}

// radioNowPlaying shows the station the way Apple Music tracks are shown: the
// song in place of the title, when the station says it.
func (a App) radioNowPlaying() models.NowPlaying {
	st := a.radio.status
	np := models.NowPlaying{
		Track:      models.Track{Name: st.Station.Name, Artist: st.Station.Country, Album: st.Station.Tags, Format: "Radio", Bitrate: st.Station.Bitrate},
		State:      models.StateLoading,
		Position:   st.Elapsed.Truncate(time.Second).Seconds(),
		Volume:     st.Volume,
		RepeatMode: models.RepeatOff,
		Live:       true,
		Station:    st.Station.Name,
	}
	switch st.State {
	case radio.Playing:
		np.State = models.StatePlaying
	case radio.Paused:
		np.State = models.StatePaused
	case radio.Failed:
		np.State = models.StateStopped
	}
	if st.Title != "" {
		artist, song := radio.SplitTitle(st.Title)
		np.Track.Name, np.Track.Artist, np.Track.Album = song, artist, st.Station.Name
		if artist == "" {
			np.Track.Artist, np.Track.Album = st.Station.Name, st.Station.Country
		}
	}
	return np
}

// stationTrack shows a station as a row of a list.
func (a *App) stationTrack(s radio.Station) models.Track {
	return models.Track{
		Name: s.Name, Artist: s.Country, Album: s.Tags, Format: "Radio",
		Bitrate: s.Bitrate, Favorite: a.favoriteIndex(s) >= 0,
	}
}

func (a *App) stationTracks(stations []radio.Station) []models.Track {
	tracks := make([]models.Track, len(stations))
	for i, s := range stations {
		tracks[i] = a.stationTrack(s)
	}
	return tracks
}

// toggleRadio shows or hides the radio. Hiding it does not stop the station.
func (a *App) toggleRadio() tea.Cmd {
	a.yt.on, a.yt.full, a.dj.on = false, false, false
	a.yt.anim = videoTransition{}
	a.radio.on = !a.radio.on
	var cmd tea.Cmd
	if a.radio.on {
		a.focus = panelTracks
		cmd = a.loadRadio()
	} else {
		cmd = a.openMusic()
	}
	a.relayout()
	return cmd
}

// loadRadio asks for what the radio shows and does not have yet.
func (a *App) loadRadio() tea.Cmd {
	if err := radio.Check(); err != nil {
		a.setNotice(err.Error())
	}
	var cmds []tea.Cmd
	if len(a.radio.countries) == 0 {
		cmds = append(cmds, fetchCountries())
	}
	if !a.radio.loaded {
		cmds = append(cmds, a.showStations(a.radio.query))
	}
	return tea.Batch(cmds...)
}

// refreshRadioLists forgets the stations and asks for them again.
func (a *App) refreshRadioLists() tea.Cmd {
	a.setNotice("Refreshing the stations…")
	clear(a.radio.known)
	a.radio.countries, a.radio.loaded = nil, false
	return a.loadRadio()
}

func fetchCountries() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), radioTimeout)
		defer cancel()
		countries, err := radio.Countries(ctx)
		return radioCountriesMsg{countries, err}
	}
}

func (a *App) receiveCountries(msg radioCountriesMsg) {
	list := &a.radio.sides[radioCountries]
	if msg.err != nil {
		list.SetEmpty("Press R to retry")
		list.SetItems(nil)
		return
	}
	a.radio.countries = msg.countries
	items := []panels.SideItem{{Label: "All countries"}}
	for _, c := range msg.countries {
		items = append(items, panels.SideItem{Label: c.Name, Value: c.Code, Count: c.Stations})
	}
	list.SetItems(items)
}

// radioTitle names the stations of a query.
func (a *App) radioTitle(q radio.Query) string {
	switch {
	case q.Name != "":
		return "Search: " + q.Name
	case q.Country != "":
		for _, c := range a.radio.countries {
			if c.Code == q.Country {
				return c.Name
			}
		}
		return q.Country
	case q.Tag != "":
		return q.Tag
	}
	return "Top stations"
}

func radioKind(q radio.Query) string {
	if q.Country != "" {
		return panels.KindRadioCountry
	}
	return panels.KindRadio
}

// showStations lists the stations of q, asked for only once in this run.
func (a *App) showStations(q radio.Query) tea.Cmd {
	a.radio.previewSeq++ // whatever was waiting is superseded
	if q == a.radio.query && a.radio.loaded {
		return nil
	}
	a.radio.query, a.radio.loaded = q, false
	if stations, ok := a.radio.known[q]; ok {
		a.receiveStations(radioStationsMsg{query: q, stations: stations})
		a.relayout()
		return nil
	}
	a.radio.shown = nil
	a.radio.list.SetLoading(radioKind(q), a.radioTitle(q))
	a.relayout()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), radioTimeout)
		defer cancel()
		stations, err := radio.Stations(ctx, q)
		return radioStationsMsg{q, stations, err}
	}
}

func (a *App) receiveStations(msg radioStationsMsg) {
	empty := "No stations found"
	if msg.err == nil {
		a.radio.known[msg.query] = msg.stations
	} else {
		empty = "Press R to retry: " + msg.err.Error()
	}
	if msg.query != a.radio.query || a.radio.loaded {
		return // another list was chosen meanwhile
	}
	a.radio.loaded = msg.err == nil
	a.radio.shown = msg.stations
	a.radio.list.SetTracks(radioKind(msg.query), a.radioTitle(msg.query), a.stationTracks(msg.stations), empty)
	a.markCurrentStation()
}

// searchRadio lists the stations with text in their name.
func (a *App) searchRadio(text string) tea.Cmd {
	a.focus = panelTracks
	return a.showStations(radio.Query{Name: text})
}

// selectedQuery returns the stations the active list's selection stands for.
// The favorites are stations already.
func (a *App) selectedQuery() (radio.Query, bool) {
	it := a.radio.sides[a.activeSide].Selected()
	if it == nil {
		return radio.Query{}, false
	}
	switch a.activeSide {
	case radioCountries:
		return radio.Query{Country: it.Value}, true
	case radioGenres:
		return radio.Query{Tag: it.Value}, true
	}
	return radio.Query{}, false
}

// radioPreview lists the stations of the active list's selection, after a
// short delay when they have to be asked for.
func (a *App) radioPreview() tea.Cmd {
	a.radio.previewSeq++
	q, ok := a.selectedQuery()
	if !ok || q == a.radio.query {
		return nil
	}
	if _, known := a.radio.known[q]; known {
		return a.showStations(q)
	}
	seq := a.radio.previewSeq
	return tea.Tick(radioPreviewDelay, func(time.Time) tea.Msg { return radioPreviewMsg{seq} })
}

func (a *App) receiveRadioPreview(msg radioPreviewMsg) tea.Cmd {
	if q, ok := a.selectedQuery(); ok && msg.seq == a.radio.previewSeq {
		return a.showStations(q)
	}
	return nil
}

// radioOpen plays a favorite, and the ones after it with n, or goes to the
// stations of a country or a genre.
func (a *App) radioOpen() tea.Cmd {
	if a.focus == radioFavorites {
		it := a.radio.sides[radioFavorites].Selected()
		if it == nil {
			return nil
		}
		i := slices.IndexFunc(a.radio.favorites, func(s radio.Station) bool { return s.URL == it.Value })
		return a.playStation(a.radio.favorites, i)
	}
	q, ok := a.selectedQuery()
	if !ok {
		return nil
	}
	// Do not wait for the preview: the stations must match the selection.
	cmd := a.showStations(q)
	return tea.Batch(cmd, a.focusPanel(panelTracks))
}

// playSelectedStation plays the selected station, among those listed with it.
func (a *App) playSelectedStation() tea.Cmd {
	return a.playStation(a.radio.shown, a.radio.list.SelectedIndex()-1)
}

// playQueuedStation jumps to the station selected in Up Next.
func (a *App) playQueuedStation() tea.Cmd {
	qt := a.radio.upNext.Selected()
	if qt == nil {
		return nil
	}
	return a.playStation(a.radio.queue, qt.Index-1)
}

// playStation plays a station of queue, which the next and previous keys go
// through.
func (a *App) playStation(queue []radio.Station, index int) tea.Cmd {
	if index < 0 || index >= len(queue) {
		return nil
	}
	cmds := []tea.Cmd{a.stopYouTube()}
	if a.isPlaying() {
		cmds = append(cmds, pauseMusic())
	}
	a.radio.queue, a.radio.index = slices.Clone(queue), index
	a.radio.player.Play(queue[index])
	a.showRadioQueue()
	return tea.Batch(append(cmds, a.refreshRadio())...)
}

// showRadioQueue lists the queue in Up Next, with the current station marked.
func (a *App) showRadioQueue() {
	tracks := make([]models.QueueTrack, len(a.radio.queue))
	for i, s := range a.radio.queue {
		tracks[i] = models.QueueTrack{Index: i + 1, Track: a.stationTrack(s), IsCurrent: i == a.radio.index}
	}
	a.radio.upNext.SetTracks(tracks, "")
}

func (a *App) radioStep(delta int) tea.Cmd {
	index := a.radio.index + delta
	if index < 0 || index >= len(a.radio.queue) {
		a.setNotice("End of the list")
		return nil
	}
	return a.playStation(a.radio.queue, index)
}

func (a *App) radioTogglePause() tea.Cmd {
	a.radio.player.TogglePause()
	return a.refreshRadio()
}

func (a *App) radioChangeVolume(delta int) tea.Cmd {
	a.radio.player.SetVolume(a.radio.status.Volume + delta)
	return a.refreshRadio()
}

// stopRadio ends the station, for when something else takes over.
func (a *App) stopRadio() tea.Cmd {
	if !a.radioActive() {
		return nil
	}
	a.radio.player.Stop()
	return a.refreshRadio()
}

// stopOthers leaves the sound to Apple Music.
func (a *App) stopOthers() tea.Cmd { return tea.Batch(a.stopYouTube(), a.stopRadio()) }

// refreshRadio reads the player's state and shows it.
func (a *App) refreshRadio() tea.Cmd {
	wasActive := a.radioActive()
	a.radio.status = a.radio.player.Status()
	a.markCurrentStation()
	a.syncNowPlayingPanel()
	if wasActive != a.radioActive() {
		return a.syncImage() // the artwork of Apple Music goes, or comes back
	}
	return nil
}

func (a *App) receiveRadioFailure(f radioFailedMsg) tea.Cmd {
	cmd := a.refreshRadio()
	if a.radio.status.State == radio.Failed && a.radio.status.Station == f.Station {
		a.setNotice(f.Station.Name + ": " + f.Err.Error())
	}
	return tea.Batch(cmd, a.waitRadio())
}

func (a *App) markCurrentStation() {
	if a.radioActive() {
		a.radio.list.SetCurrent(a.stationTrack(a.radio.status.Station))
	} else {
		a.radio.list.SetCurrent(models.Track{})
	}
}

// favoriteIndex returns where a station is in the favorites, -1 if it is not.
// The directory may have changed its address since it was added.
func (a *App) favoriteIndex(s radio.Station) int {
	return slices.IndexFunc(a.radio.favorites, func(f radio.Station) bool {
		return f.URL == s.URL || f.ID != "" && f.ID == s.ID
	})
}

// toggleFavorite adds the selected station to the favorites, or takes it out.
func (a *App) toggleFavorite() tea.Cmd {
	s, ok := a.selectedStation()
	if !ok {
		return nil
	}
	if i := a.favoriteIndex(s); i >= 0 {
		a.radio.favorites = slices.Delete(slices.Clone(a.radio.favorites), i, i+1)
		a.setNotice("Removed from favorites: " + s.Name)
	} else {
		a.radio.favorites = append(slices.Clone(a.radio.favorites), s)
		a.setNotice("Added to favorites: " + s.Name)
	}
	a.radio.sides[radioFavorites].SetItems(favoriteItems(a.radio.favorites))
	a.radio.list.Update(a.stationTracks(a.radio.shown))
	a.relayout()

	stations := make([]config.Station, len(a.radio.favorites))
	for i, f := range a.radio.favorites {
		stations[i] = config.Station(f)
	}
	save := config.SaveFavoritesLater(stations)
	return func() tea.Msg { return configSavedMsg{save()} }
}

// selectedStation is the station selected in the focused panel.
func (a *App) selectedStation() (radio.Station, bool) {
	stations, i := a.radio.shown, -1
	switch a.focus {
	case radioFavorites:
		stations = a.radio.favorites
		if it := a.radio.sides[radioFavorites].Selected(); it != nil {
			i = slices.IndexFunc(stations, func(s radio.Station) bool { return s.URL == it.Value })
		}
	case panelTracks:
		i = a.radio.list.SelectedIndex() - 1
	case panelQueue:
		stations = a.radio.queue
		if qt := a.radio.upNext.Selected(); qt != nil && a.radioActive() && !a.lyricsShown() {
			i = qt.Index - 1
		}
	}
	if i < 0 || i >= len(stations) {
		return radio.Station{}, false
	}
	return stations[i], true
}

// openFilteredRadio opens what the filter of the focused list selects. Without
// a match, a genre is looked for as it was typed: the directory has many more
// than those listed.
func (a *App) openFilteredRadio(list *panels.SideList, text string) tea.Cmd {
	if list.Len() > 0 {
		list.SetFilter(text, false)
		a.relayout()
		return a.radioOpen()
	}
	tag := strings.TrimSpace(text)
	if a.focus != radioGenres || tag == "" {
		return nil
	}
	a.clearSideFilter()
	a.focus = panelTracks
	return a.showStations(radio.Query{Tag: tag})
}
