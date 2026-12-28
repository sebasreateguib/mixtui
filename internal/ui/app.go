package ui

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/applescript"
	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/cava"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/lyrics"
	"github.com/sebasreateguib/mixtui/internal/mediakeys"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/motion"
	"github.com/sebasreateguib/mixtui/internal/radio"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

type tickMsg time.Time
type nowPlayingMsg models.NowPlaying
type artworkMsg string

// imageMsg reports that the artwork at path was uploaded to the terminal.
type imageMsg struct {
	path string
	id   uint32
	err  error
}

type configSavedMsg struct{ err error }

type playlistsMsg []models.Playlist

type tracksMsg struct {
	ctx    trackContext
	tracks []models.Track
	err    error
}

// previewMsg loads the selection of a list, unless it moved meanwhile.
type previewMsg struct{ seq int }

type uniqueStringsMsg struct {
	kind  string // "artists" or "albums"
	items []string
}

// currentContextMsg is the playlist Music is playing, to shuffle it or not, or
// to play one of its tracks. It has no tracks when there is none.
type currentContextMsg struct {
	ctx     trackContext
	tracks  []models.Track
	shuffle bool
	play    *models.QueueTrack // set to play it instead of setting shuffle
}

type queueMsg struct {
	seq    int
	tracks []models.QueueTrack
}

type visualizerMsg cava.Event
type seekedMsg models.NowPlaying

// polledMsg is the answer to the periodic question.
type polledMsg models.NowPlaying

const (
	// silenceNoticeAfter is how long a playing track may yield no audio before
	// the visualizer explains why it is empty.
	silenceNoticeAfter = 5 * time.Second

	// noticeTicks is how long a notice stays in the bottom line (~3 s).
	noticeTicks = 20

	// searchAbove is the fraction of the free rows above the search popup: it
	// looks too low in the exact middle.
	searchAbove = 0.28

	// previewDelay avoids asking Music for every row the cursor passes over.
	previewDelay = 120 * time.Millisecond
)

// panel is a part of the screen that can be focused.
type panel int

const (
	panelPlaylists panel = iota
	panelArtists
	panelAlbums
	panelTracks
	panelQueue
	panelCount
)

type popup int

const (
	popupNone popup = iota
	popupSearch
	popupHelp
	popupQuit
	popupTheme
	popupDJ
	popupDeleteSet
	popupStart
)

const (
	kindLibrary  = "library"
	kindPlaylist = "playlist"
	kindArtist   = "artist"
	kindAlbum    = "album"
	kindSearch   = "search"
)

// trackContext identifies the contents of the tracks panel.
type trackContext struct{ kind, value string }

func (c trackContext) title() string {
	switch c.kind {
	case kindLibrary:
		return "All Songs"
	case kindSearch:
		return "Search: " + c.value
	default:
		return strings.TrimSpace(c.value)
	}
}

type App struct {
	sides           [sideLists]panels.SideList
	tracks          panels.TrackList
	queue           panels.QueuePanel
	nowPlayingPanel panels.NowPlayingPanel
	search          panels.SearchPrompt
	help            panels.Help
	themes          panels.ThemePicker
	start           panels.StartPicker
	layout          Layout
	cache           *viewCache

	width, height int
	tick          int
	focus         panel
	activeSide    panel // last focused list on the left
	popup         popup
	notice        string
	noticeUntil   int // tick that hides the notice

	nowPlaying models.NowPlaying
	polling    bool // waiting for a polledMsg
	pollAgain  bool // Music changed meanwhile
	lastTrack  models.Track
	seek       seek
	volume     volume

	context    trackContext // shown in the tracks panel
	loaded     bool         // the tracks of context have arrived
	trackCache map[trackContext][]models.Track
	previewSeq int

	playback           trackContext // list being played, empty if unknown
	playbackTrackIndex int          // 1-based position in it, 0 if unknown
	playbackShuffleOn  bool
	playbackOrder      []int // indexes in playing order, when shuffled
	playbackOrderPos   int
	expected           models.Track // started by the app
	nowPlayingAt       time.Time    // when nowPlaying.Position was true
	advancedAt         time.Time    // when the app last moved on to the next track
	jumpedAt           time.Time    // when the app last changed the track or the position
	ownAt              time.Time    // the last time Music was on the expected track
	queueSeq           int
	ownListAt          time.Time // last time a list of the app was playing

	visualizer *cava.Visualizer
	visLevels  []byte
	visErr     error
	visHeardAt time.Time      // last time audio was heard, or none was expected
	visFull    bool           // the visualizer takes the whole body
	visMotion  *panels.Motion // where the animated styles are
	visFrameAt time.Time      // last frame from cava, to move them by real time
	visAnim    visTransition

	config          config.Config
	imagesSupported bool
	imageID         uint32  // image in the terminal, 0 if none
	imagePath       string  // artwork uploaded, or being uploaded
	cellRatio       float64 // height / width of a cell, for the video

	yt     ytState
	radio  radioState
	dj     djState
	lyrics lyricsState
	cover  coverState

	music   musicState
	opening tea.Cmd // what the mode it opens with needs
}

// NewApp creates the app. imagesSupported tells whether the terminal can show
// real images (see artwork.Supported), and frameFiles whether it reads them
// from files (see artwork.FilesSupported), which is lighter for video.
func NewApp(width, height int, cfg config.Config, history config.History, favorites []config.Station, sets []config.DJSet, imagesSupported, frameFiles bool) App {
	if !panels.IsVisualizerStyle(cfg.VisualizerStyle) {
		cfg.VisualizerStyle = string(panels.VisualizerCava)
	}
	if _, ok := youtube.ParseQuality(cfg.VideoQuality); !ok {
		cfg.VideoQuality = "" // automatic
	}
	colors := theme.Find(cfg.Theme)
	cfg.Theme = colors.Name
	theme.Apply(colors)
	app := App{
		sides: [sideLists]panels.SideList{
			panels.NewSideList("1", "Playlists"),
			panels.NewSideList("2", "Artists"),
			panels.NewSideList("3", "Albums"),
		},
		tracks:          panels.NewTrackList(),
		queue:           panels.NewQueuePanel(),
		nowPlayingPanel: panels.NewNowPlayingPanel(),
		search:          panels.NewSearchPrompt(),
		help:            panels.NewHelp(helpBindings),
		start:           panels.NewStartPicker(startOptions),
		cache:           &viewCache{},
		width:           width,
		height:          height,
		trackCache:      map[trackContext][]models.Track{},
		visualizer:      cava.New(),
		visHeardAt:      time.Now(),
		visMotion:       panels.NewMotion(),
		config:          cfg,
		imagesSupported: imagesSupported,
		cellRatio:       cellRatio(),
		yt:              newYTState(imagesSupported, frameFiles, history),
		radio:           newRadioState(favorites),
		dj:              newDJState(sets),
		lyrics:          lyricsState{client: lyrics.NewClient()},
		cover:           newCoverState(imagesSupported, frameFiles),
	}
	app.yt.estimates = youtube.ParseEstimates(cfg.VideoLoad)
	app.context = trackContext{kind: kindLibrary}
	app.tracks.SetLoading(kindLibrary, app.context.title())
	app.setPlaylists(nil)
	app.relayout()
	switch cfg.StartMode {
	case config.StartYouTube:
		app.music = musicClosed
		app.opening = app.toggleYouTube()
	case config.StartRadio:
		app.music = musicClosed
		app.opening = app.toggleRadio()
	}
	return app
}

// Close releases the resources held by the app (its child processes).
func (a App) Close() {
	a.visualizer.Close()
	a.yt.player.Stop()
	a.radio.player.Close()
	a.stopAsking()
	if a.yt.video != nil {
		a.yt.video.Close()
	}
	if a.cover.video != nil {
		a.cover.player.Stop()
		a.cover.video.Close()
	}
	youtube.RemoveThumbnail(a.yt.thumbPath)
	applescript.Close()
}

// cellRatio is the height of a terminal cell divided by its width.
func cellRatio() float64 {
	if w, h := artwork.CellSize(); w > 0 && h > 0 {
		return float64(h) / float64(w)
	}
	return 2
}

func (a App) isPlaying() bool {
	return a.nowPlaying.State == models.StatePlaying
}

// updateVisualizer applies an event coming from cava.
func (a *App) updateVisualizer(e cava.Event) {
	a.visErr = e.Err
	if e.Err != nil {
		a.visLevels = nil
		return
	}
	now := time.Now()
	defer func() { a.moveRadioSet(now) }()
	if !cava.IsSilent(e.Levels) {
		a.visHeardAt = now
	}
	if !a.sounding() {
		// cava hears the whole system: while nothing plays let the bars
		// fall instead of following other apps.
		for i := range e.Levels {
			prev := 0
			if i < len(a.visLevels) {
				prev = int(a.visLevels[i]) * 7 / 10
			}
			e.Levels[i] = byte(min(int(e.Levels[i]), prev))
		}
	}
	a.visLevels = e.Levels

	// Moved by the time between frames, so it goes smoothly at cava's rate;
	// a long gap (the visualizer was hidden) does not make it jump.
	if !a.visFrameAt.IsZero() {
		dt := min(now.Sub(a.visFrameAt).Seconds(), 0.1)
		a.visMotion.Step(panels.VisualizerStyle(a.config.VisualizerStyle), a.visLevels, dt, a.sounding())
	}
	a.visFrameAt = now
}

// visualizerNotice explains an empty visualizer, or returns "".
func (a App) visualizerNotice() string {
	if a.visErr != nil {
		return a.visErr.Error()
	}
	if a.sounding() && time.Since(a.visHeardAt) > silenceNoticeAfter {
		return "No audio captured - allow your terminal in Privacy > System Audio Recording"
	}
	return ""
}

// syncImage makes the terminal hold the image the UI has to show, if any, and
// returns the upload command when one is needed.
func (a *App) syncImage() tea.Cmd {
	path := ""
	if a.config.PhotoArtwork && a.imagesSupported {
		path = a.displayedNowPlaying().ArtworkPath
	}
	if path == a.imagePath {
		return nil
	}

	a.imagePath = path
	old := a.imageID
	a.imageID = 0
	a.setPanelImage()
	artwork.Delete(old)

	if path == "" {
		return nil
	}
	return func() tea.Msg {
		id, err := artwork.Upload(path)
		return imageMsg{path: path, id: id, err: err}
	}
}

// showImage handles a finished upload. The pixelated artwork stays on screen
// when it failed.
func (a *App) showImage(msg imageMsg) {
	if msg.err != nil {
		return
	}
	if msg.path != a.imagePath || a.imageID != 0 {
		artwork.Delete(msg.id) // the track or the mode changed meanwhile
		return
	}
	a.imageID = msg.id
	a.setPanelImage()
}

func (a *App) toggleArtwork() tea.Cmd {
	if !a.imagesSupported {
		a.setNotice("Photo artwork needs Ghostty or Kitty (outside a multiplexer)")
		return nil
	}

	// Pixelated, photo, animated. A photo is what an album without animated
	// cover shows.
	switch {
	case !a.config.PhotoArtwork:
		a.config.PhotoArtwork, a.config.AnimatedArtwork = true, false
		a.setNotice("Artwork: photo")
	case !a.config.AnimatedArtwork && motion.Check() == nil:
		a.config.AnimatedArtwork = true
		a.setNotice("Artwork: animated, for the albums that have it")
	default:
		if !a.config.AnimatedArtwork {
			a.setNotice("Artwork: pixelated - " + motion.Check().Error())
		} else {
			a.setNotice("Artwork: pixelated")
		}
		a.config.PhotoArtwork, a.config.AnimatedArtwork = false, false
	}

	cmds := []tea.Cmd{a.syncImage()}
	if path := a.nowPlaying.ArtworkPath; a.config.PhotoArtwork && path != "" {
		// Another instance deletes the file when it starts: export it again.
		if _, err := os.Stat(path); err != nil {
			cmds = append(cmds, fetchArtwork())
		}
	}

	return tea.Batch(append(cmds, a.saveConfig())...)
}

func (a *App) cycleVisualizer() tea.Cmd {
	a.config.VisualizerStyle = string(panels.NextVisualizerStyle(a.config.VisualizerStyle))
	a.setNotice("Visualizer: " + a.config.VisualizerStyle)
	return a.saveConfig()
}

// applyTheme draws the screen with the colors of t from now on.
func (a *App) applyTheme(t theme.Theme) {
	theme.Apply(t)
	*a.cache = viewCache{} // it holds lines in the previous colors
}

func (a *App) setNotice(text string) {
	a.notice = text
	a.noticeUntil = a.tick + noticeTicks
}

func (a App) visualizerVisible() bool {
	return a.fullVisualizer() || a.layout.visH > 0 && !a.queueInMain() && !a.layout.tooSmall() && !a.yt.on && !a.dj.on
}

// fullVisualizer reports whether the visualizer takes the whole body.
func (a App) fullVisualizer() bool {
	return a.visFull && !a.yt.on && !a.layout.tooSmall()
}

// toggleFullVisualizer shows the visualizer in place of the panels, or back.
// With animate, it grows from its panel to the whole body, or shrinks back.
func (a *App) toggleFullVisualizer(animate bool) tea.Cmd {
	if a.yt.on && !a.visFull {
		a.setNotice("The visualizer is not shown with YouTube")
		return nil
	}
	from, running := a.visRect(), a.visAnim.active
	a.visFull = !a.visFull
	if !animate || a.layout.tooSmall() || a.yt.on {
		a.visAnim = visTransition{}
		return nil
	}
	// Turned around halfway: it goes back from where it is.
	a.visAnim = visTransition{active: true, from: from, start: time.Now()}
	if running {
		return nil // its frames are already coming
	}
	return visAnimCmd()
}

// visTransition is the visualizer growing to the whole body, or shrinking
// back to its panel.
type visTransition struct {
	active bool
	from   rect
	start  time.Time
	p      float64 // progress, 0 to 1
}

// rect is an area of the body, in cells.
type rect struct{ x, y, w, h int }

// clip cuts r to the area of w x h cells from the top left corner.
func (r rect) clip(w, h int) rect {
	x, y := clamp(r.x, 0, w), clamp(r.y, 0, h)
	return rect{x, y, clamp(r.w, 0, w-x), clamp(r.h, 0, h-y)}
}

type visAnimMsg time.Time

const visAnimDuration = 280 * time.Millisecond

func visAnimCmd() tea.Cmd {
	return tea.Tick(time.Second/60, func(t time.Time) tea.Msg { return visAnimMsg(t) })
}

// stepVisAnim moves the transition to the current time.
func (a *App) stepVisAnim() tea.Cmd {
	if !a.visAnim.active {
		return nil
	}
	a.visAnim.p = min(1, float64(time.Since(a.visAnim.start))/float64(visAnimDuration))
	if a.visAnim.p >= 1 {
		a.visAnim = visTransition{}
		return nil
	}
	return visAnimCmd()
}

// visTarget is where the visualizer goes: the body, or its panel. Without a
// panel, it shrinks into the bottom of the main column.
func (a App) visTarget() rect {
	l := a.layout
	switch {
	case a.visFull:
		return rect{0, 0, a.width, l.bodyH}
	case l.visH > 0 && !a.queueInMain() && !a.dj.on:
		return rect{l.leftW, l.tracksH, l.mainW, l.visH}
	default:
		return rect{l.leftW, l.colsH, l.mainW, 0}
	}
}

// visRect is where the visualizer is drawn now.
func (a App) visRect() rect {
	to := a.visTarget()
	if !a.visAnim.active {
		return to
	}
	// Cut to the body: it never goes past the edges of the terminal.
	return mixRect(a.visAnim.from, to, easeOut(a.visAnim.p)).clip(a.width, a.layout.bodyH)
}

// easeOut turns the progress of a transition into how far it has gone: fast
// at first, settling at the end.
func easeOut(p float64) float64 {
	t := 1 - p
	return 1 - t*t*t
}

// mixRect returns the rect e of the way from from to to.
func mixRect(from, to rect, e float64) rect {
	mix := func(from, to int) int { return from + int(math.Round(float64(to-from)*e)) }
	return rect{mix(from.x, to.x), mix(from.y, to.y), mix(from.w, to.w), mix(from.h, to.h)}
}

// visualizerBars is how many bars cava is asked for: as many as the
// visualizer shows full screen. Its panel picks from them, so going full
// screen and back never restarts cava, which would freeze the bars while it
// starts again and then reset its sensitivity.
func (a App) visualizerBars() int {
	return panels.VisualizerBars(a.width)
}

// resizeVisualizer asks cava for the bars of the terminal's width.
func (a *App) resizeVisualizer() {
	a.visualizer.Resize(a.visualizerBars())
}

// queueInMain reports whether Up Next replaces the tracks panel.
func (a App) queueInMain() bool {
	return !a.layout.complete() && a.focus == panelQueue
}

// relayout recomputes the size and state of every panel.
func (a *App) relayout() {
	firstRows := a.leftLists()[0].Len()
	if a.yt.on {
		// The searches scroll past a few rows: the channels need the room.
		// The filter does not change the size, and has a line of its own.
		searches := &a.yt.sides[ytSearches]
		firstRows = min(searches.Total(), maxVisibleSearches)
		if searches.Filtered() {
			firstRows++
		}
	}
	a.layout = newLayout(a.width, a.height, int(a.activeSide), firstRows)
	for i := range a.yt.sides {
		a.yt.sides[i].SetSize(a.layout.leftW, a.layout.sideH[i])
		a.yt.sides[i].SetState(a.focus == panel(i), a.activeSide == panel(i))
	}
	for i := range a.radio.sides {
		a.radio.sides[i].SetSize(a.layout.leftW, a.layout.sideH[i])
		a.radio.sides[i].SetState(a.focus == panel(i), a.activeSide == panel(i) && a.radio.query.Name == "")
	}
	for i := range a.dj.sides {
		a.dj.sides[i].SetSize(a.layout.leftW, a.layout.sideH[i])
		a.dj.sides[i].SetState(a.focus == panel(i), false)
	}
	for i := range a.sides {
		a.sides[i].SetSize(a.layout.leftW, a.layout.sideH[i])
		a.sides[i].SetState(a.focus == panel(i), a.activeSide == panel(i) && a.context.kind != kindSearch)
	}
	for _, list := range []*panels.TrackList{&a.tracks, &a.radio.list} {
		list.SetSize(a.layout.mainW, a.layout.tracksH)
		list.SetFocused(a.focus == panelTracks)
	}
	a.yt.list.SetSize(a.ytListSize())
	a.yt.list.SetFocused(a.focus == panelTracks)
	a.placeVideo()
	for _, q := range []*panels.QueuePanel{&a.queue, &a.yt.upNext, &a.radio.upNext} {
		q.SetSize(a.layout.queueSize())
		q.SetFocused(a.focus == panelQueue)
	}
	if a.layout.complete() {
		a.nowPlayingPanel.SetSize(a.layout.nowPlayingW, a.layout.nowPlayingH, a.layout.nowPlayingBeside)
	}
}

// focusPanel moves the focus; focusing a list shows its selection.
func (a *App) focusPanel(p panel) tea.Cmd {
	a.focus = p
	var cmd tea.Cmd
	if p < sideLists {
		a.activeSide = p
		switch a.source() {
		case srcYouTube:
			cmd = a.ytPreview()
		case srcRadio:
			cmd = a.radioPreview()
		case srcDJ: // enter asks for what is selected
		default:
			cmd = a.preview()
		}
	}
	if a.dj.on && p == panelTracks {
		cmd = a.writeToDJ()
	}
	a.relayout()
	return cmd
}

// setPlaylists fills the first list, which starts with the whole library.
func (a *App) setPlaylists(playlists []models.Playlist) {
	songs := panels.SideItem{Label: "All Songs"}
	if tracks, ok := a.trackCache[trackContext{kind: kindLibrary}]; ok {
		songs.Count = len(tracks)
	}
	items := []panels.SideItem{songs}
	for _, pl := range playlists {
		if pl.Name != "" {
			items = append(items, panels.SideItem{Label: strings.TrimSpace(pl.Name), Value: pl.Name, Count: pl.Count})
		}
	}
	a.sides[panelPlaylists].SetItems(items)
}

func sideItems(values []string) []panels.SideItem {
	items := make([]panels.SideItem, len(values))
	for i, v := range values {
		items[i] = panels.SideItem{Label: strings.TrimSpace(v), Value: v}
	}
	slices.SortStableFunc(items, func(a, b panels.SideItem) int {
		return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
	return items
}

// selectedContext returns the context of the active list's selection.
func (a *App) selectedContext() (trackContext, bool) {
	it := a.sides[a.activeSide].Selected()
	if it == nil {
		return trackContext{}, false
	}
	switch a.activeSide {
	case panelArtists:
		return trackContext{kindArtist, it.Value}, true
	case panelAlbums:
		return trackContext{kindAlbum, it.Value}, true
	default:
		if it.Value == "" {
			return trackContext{kind: kindLibrary}, true
		}
		return trackContext{kindPlaylist, it.Value}, true
	}
}

// preview shows the active list's selection, after a short delay when its
// tracks have to be fetched.
func (a *App) preview() tea.Cmd {
	a.previewSeq++
	ctx, ok := a.selectedContext()
	if !ok || ctx == a.context {
		return nil
	}
	if _, cached := a.trackCache[ctx]; cached {
		return a.showContext(ctx)
	}
	seq := a.previewSeq
	return tea.Tick(previewDelay, func(time.Time) tea.Msg { return previewMsg{seq} })
}

// showContext shows ctx in the tracks panel, fetching its tracks if needed.
func (a *App) showContext(ctx trackContext) tea.Cmd {
	a.previewSeq++ // whatever was waiting is superseded
	if ctx == a.context && a.loaded {
		return nil
	}
	a.context = ctx
	if tracks, ok := a.trackCache[ctx]; ok {
		a.loaded = true
		a.tracks.SetTracks(ctx.kind, ctx.title(), tracks, "No tracks")
		a.relayout()
		return nil
	}
	a.loaded = false
	a.tracks.SetLoading(ctx.kind, ctx.title())
	a.relayout()
	if ctx.kind == kindSearch {
		return searchLibrary(ctx.value)
	}
	return fetchTracks(ctx)
}

func (a *App) receiveTracks(msg tracksMsg) tea.Cmd {
	if msg.err == nil && msg.ctx.kind != kindSearch {
		a.trackCache[msg.ctx] = msg.tracks
		if msg.ctx.kind == kindLibrary {
			a.setLibraryCount(len(msg.tracks))
		}
	}
	var cmd tea.Cmd
	if msg.err == nil && a.hasContext() && msg.ctx == a.playback {
		if len(a.playbackOrder) != len(msg.tracks) {
			a.playbackOrder = nil // the list changed: shuffle it again
		}
		cmd = a.locatePlaying()
	}
	if msg.ctx != a.context || a.loaded {
		return cmd
	}
	if msg.err != nil && a.music == musicOpening {
		return cmd // asked again once it is open
	}
	empty := "No tracks"
	switch {
	case msg.err != nil:
		empty = "Music did not answer - press R to retry"
	case msg.ctx.kind == kindSearch:
		empty = fmt.Sprintf("Nothing found for %q", msg.ctx.value)
	case msg.ctx.kind == kindLibrary:
		empty = "Your library is empty\n" + otherModes
	}
	a.loaded = true
	a.tracks.SetTracks(msg.ctx.kind, msg.ctx.title(), msg.tracks, empty)
	return cmd
}

func (a *App) setLibraryCount(count int) {
	a.sides[panelPlaylists].SetCount("", count)
}

// refresh forgets what is known about the library and asks for it again.
func (a *App) refresh() tea.Cmd {
	a.setNotice("Refreshing library…")
	playing, ok := a.trackCache[a.playback]
	clear(a.trackCache)
	var fetchPlaying tea.Cmd
	if ok { // needed until the new one arrives
		a.trackCache[a.playback] = playing
		if k := a.playback.kind; a.playback != a.context && k != kindSet && k != kindMix {
			fetchPlaying = fetchTracks(a.playback)
		}
	}
	a.loaded = false
	a.tracks.SetLoading(a.context.kind, a.context.title())
	return tea.Batch(a.fetchContext(), fetchPlaying, fetchPlaylists(), fetchUniqueStrings("artists"), fetchUniqueStrings("albums"))
}

func (a App) Init() tea.Cmd {
	var music tea.Cmd
	if a.music == musicOpen {
		music = a.fetchMusic()
	}
	return tea.Batch(
		a.opening,
		music,
		tickCmd(),
		a.waitVisualizer(),
		a.waitYouTube(),
		a.waitYTStage(),
		a.waitRadio(),
		a.waitCover(),
		waitMediaKeys(),
		waitMusic(),
	)
}

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		a.cellRatio = cellRatio()
		// A transition began at the old size: it ends where it was going.
		a.visAnim = visTransition{}
		videoMoved := a.yt.anim.active
		a.yt.anim = videoTransition{}
		a.relayout()
		a.resizeVisualizer()
		if videoMoved {
			cmds = append(cmds, a.raiseVideoQuality())
		}

	case visualizerMsg:
		a.updateVisualizer(cava.Event(msg))
		cmds = append(cmds, a.waitVisualizer())

	case visAnimMsg:
		cmds = append(cmds, a.stepVisAnim())

	case videoAnimMsg:
		cmds = append(cmds, a.stepVideoAnim())

	case tickMsg:
		a.tick++
		if a.tick >= a.noticeUntil {
			a.notice = ""
		}
		cmds = append(cmds, tickCmd())

		a.visualizer.SetActive(a.visualizerVisible() || a.radioSetVisible())
		if !a.visualizerVisible() || !a.sounding() || a.displayedNowPlaying().Volume == 0 {
			a.visHeardAt = time.Now()
		}

		// Not while Music is slow to answer: the questions would pile up.
		if a.tick%6 == 0 && !a.polling {
			a.polling = true
			cmds = append(cmds, pollNowPlaying())
		}
		// Also refreshed when the track changes.
		if a.tick%40 == 0 {
			cmds = append(cmds, a.refreshQueue())
		}
		cmds = append(cmds, a.advanceCmd(time.Now()))
		if a.ytActive() {
			cmds = append(cmds, a.refreshYouTube())
		}
		if a.radioActive() {
			cmds = append(cmds, a.refreshRadio())
			if now := time.Now(); now.Sub(a.radio.movedAt) > radioSetIdle {
				a.moveRadioSet(now) // cava sends nothing
			}
		}

	case nowPlayingMsg:
		cmds = append(cmds, a.receiveNowPlaying(models.NowPlaying(msg))...)

	case polledMsg:
		a.polling = false
		cmds = append(cmds, a.receiveNowPlaying(models.NowPlaying(msg))...)
		if a.pollAgain {
			cmds = append(cmds, a.pollNow())
		}

	case musicChangedMsg:
		cmds = append(cmds, a.pollNow(), waitMusic())

	case musicOpenedMsg:
		cmds = append(cmds, a.receiveMusicOpened(msg))

	case seekedMsg:
		a.seek.pending--
		cmds = append(cmds, a.receiveNowPlaying(models.NowPlaying(msg))...)

	case volumeMsg:
		cmds = append(cmds, a.receiveVolume(msg)...)

	case artworkMsg:
		a.nowPlaying.ArtworkPath = string(msg)
		a.syncNowPlayingPanel()
		cmds = append(cmds, a.syncImage())

	case imageMsg:
		a.showImage(msg)

	case coverWantedMsg:
		cmds = append(cmds, a.fetchCover(msg))

	case coverFoundMsg:
		a.receiveCover(msg)

	case coverEventMsg:
		cmds = append(cmds, a.receiveCoverEvent(msg))

	case configSavedMsg:
		if msg.err != nil {
			a.setNotice("Could not save preferences: " + msg.err.Error())
		}

	case playlistsMsg:
		a.setPlaylists(msg)
		a.relayout()

	case uniqueStringsMsg:
		side := panelArtists
		if msg.kind == "albums" {
			side = panelAlbums
		}
		a.sides[side].SetItems(sideItems(msg.items))
		if a.focus == side && a.source() == srcMusic {
			cmds = append(cmds, a.preview())
		}

	case previewMsg:
		if ctx, ok := a.selectedContext(); ok && msg.seq == a.previewSeq {
			cmds = append(cmds, a.showContext(ctx))
		}

	case tracksMsg:
		cmds = append(cmds, a.receiveTracks(msg))

	case currentContextMsg:
		cmds = append(cmds, a.receiveCurrentContext(msg))

	case queueMsg:
		a.receiveQueue(msg)

	case ytSearchMsg:
		a.receiveYTSearch(msg)

	case ytStageMsg:
		a.receiveYTStage(msg)
		cmds = append(cmds, a.waitYTStage())

	case ytLoadAnimMsg:
		cmds = append(cmds, a.stepLoad())

	case ytThumbMsg:
		cmds = append(cmds, a.receiveYTThumb(msg))

	case ytResolvedMsg:
		cmds = append(cmds, a.receiveYTResolved(msg))

	case ytRenewedMsg:
		cmds = append(cmds, a.receiveYTRenewed(msg))

	case ytEventMsg:
		cmds = append(cmds, a.receiveYTEvent(youtube.Event(msg)))

	case radioStationsMsg:
		a.receiveStations(msg)

	case radioCountriesMsg:
		a.receiveCountries(msg)

	case radioPreviewMsg:
		cmds = append(cmds, a.receiveRadioPreview(msg))

	case radioFailedMsg:
		cmds = append(cmds, a.receiveRadioFailure(msg))

	case mediaKeyMsg:
		cmds = append(cmds, a.receiveMediaKey(msg), waitMediaKeys())

	case djLibraryMsg:
		cmds = append(cmds, a.receiveDJLibrary(msg))

	case djAnswerMsg:
		cmds = append(cmds, a.receiveDJAnswer(msg))

	case djSavedMsg:
		cmds = append(cmds, a.receiveDJSaved(msg))

	case djAnimMsg:
		cmds = append(cmds, a.stepDJ())

	case lyricsMsg:
		a.receiveLyrics(msg)

	case tea.KeyMsg:
		// Not in the return statement: it would copy a before the key changes it.
		cmds = append(cmds, a.handleKey(msg))

	case tea.MouseMsg:
		cmds = append(cmds, a.handleMouse(msg))

	default:
		if a.popup == popupSearch { // cursor blink
			cmds = append(cmds, a.search.Update(msg))
		} else if a.djWriting() {
			var cmd tea.Cmd
			a.dj.input, cmd = a.dj.input.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	a.placeVideo() // a popup may have opened or closed
	mediakeys.Take(a.takesMediaKeys(time.Now()))

	// The track may have changed.
	cmds = append(cmds, a.syncLyrics(), a.syncCover())
	a.placeCover()
	a.nowPlayingPanel.SetMode(a.artworkMode())
	return a, tea.Batch(cmds...)
}

func (a *App) receiveNowPlaying(fresh models.NowPlaying) []tea.Cmd {
	if a.hasContextualPlayback() {
		fresh.ShuffleEnabled = a.playbackShuffleOn
	}
	fresh.ArtworkPath = a.nowPlaying.ArtworkPath
	if a.volume.sending {
		fresh.Volume = a.volume.target
	}

	prev := a.lastTrack
	track := fresh.Track
	changed := track.Name != prev.Name || track.Artist != prev.Artist || track.Album != prev.Album
	if changed {
		fresh.ArtworkPath = ""
		a.seek.dragging = false
	} else if a.seek.pending > 0 {
		fresh.Position = a.seek.sent // reported before the seek
	}
	// Music was started from somewhere else: the video or the radio makes way.
	if fresh.State == models.StatePlaying && a.nowPlaying.State != models.StatePlaying && a.nowPlaying.State != "" {
		if a.yt.status.State == youtube.Playing {
			_ = a.yt.player.TogglePause()
			a.yt.status = a.yt.player.Status()
		}
		if a.radio.status.State == radio.Playing {
			a.radio.player.Pause()
			a.radio.status = a.radio.player.Status()
		}
	}
	now := time.Now()
	var takeBack tea.Cmd
	if changed { // before forgetting where the previous track was
		takeBack = a.takeBackCmd(fresh, now)
	} else if a.restarted(fresh, now) {
		takeBack = a.playPreviousCmd()
	}
	a.lastTrack = track
	a.nowPlaying = fresh
	a.nowPlayingAt = now
	if !fresh.PositionAt.IsZero() && a.seek.pending == 0 {
		a.nowPlayingAt = fresh.PositionAt
	}
	if track.Name != "" && track.Same(a.expected) {
		a.ownAt = now
	}
	a.syncNowPlayingPanel()
	a.tracks.SetCurrent(track)
	if !changed {
		return []tea.Cmd{takeBack}
	}

	if takeBack != nil {
		return []tea.Cmd{a.syncImage(), takeBack}
	}
	cmds := []tea.Cmd{a.syncImage(), fetchArtwork()}
	if !a.hasContext() && track.Name != "" {
		a.resumePlayback(track)
	}
	if a.hasContext() && track.Name != "" {
		cmds = append(cmds, a.locatePlaying())
		if a.expected.Name != "" && track.Same(a.expected) {
			cmds = append(cmds, a.rememberPlayback(track))
		}
		return cmds
	}
	return append(cmds, a.refreshQueue())
}

func (a App) View() string { return panels.Canvas(a.render()) }

// render draws the screen, without the theme's background.
func (a App) render() string {
	if a.width == 0 || a.height == 0 {
		return "Loading..."
	}
	if a.layout.tooSmall() {
		text := theme.Dim.Render(fmt.Sprintf("Terminal too small (needs %dx%d)", minWidth, minHeight))
		lines := fitLines("", a.width, a.height)
		lines[a.height/2] = panels.Center(text, a.width)
		return strings.Join(lines, "\n")
	}

	var lines []string
	switch {
	case a.fullVisualizer() && !a.visAnim.active:
		vis := panels.RenderVisualizerPanel(a.width, a.layout.bodyH, a.visLevels, a.visualizerNotice(),
			panels.VisualizerStyle(a.config.VisualizerStyle), a.visMotion, true, 0)
		lines = a.fade(strings.Split(vis, "\n"))
	case a.fullVideo() && !a.yt.anim.active:
		box, pic := a.videoTarget()
		lines = a.fade(a.videoBoxLines(box, pic))
	default:
		lines = a.body()
	}
	if box, pic := a.videoRect(); a.yt.anim.active && box.w > 0 && box.h > 0 {
		lines = panels.Place(lines, a.fade(a.videoBoxLines(box, pic)), box.x, box.y, a.width)
	}
	if r := a.visRect(); a.visAnim.active && r.w >= 4 && r.h >= 2 {
		// As many bars as where it goes: they stretch with the box, instead
		// of being laid out again, and shaking, at every frame.
		bars := panels.WideBars(a.visTarget().w)
		vis := panels.RenderVisualizerPanel(r.w, r.h, a.visLevels, a.visualizerNotice(),
			panels.VisualizerStyle(a.config.VisualizerStyle), a.visMotion, a.visFull, bars)
		lines = panels.Place(lines, a.fade(strings.Split(vis, "\n")), r.x, r.y, a.width)
	}
	withTrack := a.playerHasTrack()
	np := a.shownNowPlaying()
	quality := a.fullVideoQuality()
	lines = append(lines, a.fade(a.cache.player.get(playerKey{a.width, np, withTrack, quality}, func() []string {
		return fitLines(renderPlayer(np, a.width, withTrack, quality), a.width, playerHeight)
	}))...)
	brandText := encryptedLabel(a.source().brand(), a.tick)
	filtering := a.filteringSide() || a.filteringTracks() || a.djWriting()
	lyricsFocused := a.lyricsShown() && a.focus == panelQueue
	lines = append(lines, a.fade(a.cache.bottom.get(bottomKey{a.width, a.focus, a.notice, brandText, a.source(), filtering, lyricsFocused}, func() []string {
		return fitLines(renderBottom(a.width, a.focus, a.notice, brandText, a.source(), filtering, lyricsFocused), a.width, bottomHeight)
	}))...)

	switch a.popup {
	case popupSearch:
		return panels.Overlay(strings.Join(lines, "\n"), a.search.View(a.width), a.width, a.height, searchAbove)
	case popupHelp:
		return panels.Overlay(strings.Join(lines, "\n"), a.help.View(a.width, a.height), a.width, a.height, 0.5)
	case popupQuit:
		return panels.Overlay(strings.Join(lines, "\n"), panels.ConfirmQuit{}.View(a.width), a.width, a.height, 0.5)
	case popupDJ:
		return panels.Overlay(strings.Join(lines, "\n"), a.dj.picker.View(a.width), a.width, a.height, 0.45)
	case popupDeleteSet:
		return panels.Overlay(strings.Join(lines, "\n"), a.deleteSetPopup().View(a.width), a.width, a.height, 0.5)
	case popupStart:
		return panels.Overlay(strings.Join(lines, "\n"), a.start.View(), a.width, a.height, 0.45)
	case popupTheme:
		return panels.Overlay(strings.Join(lines, "\n"), a.themes.View(), a.width, a.height, 0.5)
	default:
		return strings.Join(lines, "\n")
	}
}

// faded reports whether the screen loses its colors, behind a popup. It keeps
// them behind the list of themes, which previews the selected one.
func (a App) faded() bool { return a.popup != popupNone && a.popup != popupTheme }

// fade takes the colors off lines while a popup is open.
func (a App) fade(lines []string) []string {
	if !a.faded() {
		return lines
	}
	return panels.Fade(lines)
}

// body renders the panels: the columns, and on narrow terminals that are tall
// enough, Now Playing and Up Next in a strip below them.
func (a App) body() []string {
	left, main := a.fade(a.leftColumn()), a.fade(a.mainColumn())
	switch {
	case a.layout.wide():
		return joinColumns(left, main, append(a.nowPlayingLines(), a.fade(a.queueLines())...))
	case a.layout.complete():
		return append(joinColumns(left, main), joinColumns(a.nowPlayingLines(), a.fade(a.queueLines()))...)
	default:
		return joinColumns(left, main)
	}
}

// leftColumn renders the lists.
func (a App) leftColumn() []string {
	l := a.layout

	var left []string
	sides, cache := a.leftLists(), &a.cache.sides
	switch a.source() {
	case srcYouTube:
		cache = &a.cache.ytSides
	case srcRadio:
		cache = &a.cache.radioSides
	case srcDJ:
		cache = &a.cache.djSides
	}
	for i := range sides {
		key := listKey{l.leftW, l.sideH[i], sides[i].Revision()}
		left = append(left, cache[i].get(key, func() []string {
			return fitLines(sides[i].View(), l.leftW, l.sideH[i])
		})...)
	}
	return left
}

// queueLines renders Up Next, or the lyrics in its place.
func (a App) queueLines() []string {
	w, h := a.layout.queueSize()
	if a.lyrics.on {
		return a.lyricsLines(w, h)
	}
	cache, panel := &a.cache.queue, &a.queue
	switch {
	case a.radioActive():
		cache, panel = &a.cache.radioQueue, &a.radio.upNext
	case a.ytActive():
		cache, panel = &a.cache.ytQueue, &a.yt.upNext
	}
	return cache.get(listKey{w, h, panel.Revision()}, func() []string {
		return fitLines(panel.View(), w, h)
	})
}

// mainColumn renders the tracks and the visualizer, or what is in their place.
func (a App) mainColumn() []string {
	l := a.layout
	if a.queueInMain() {
		return a.queueLines()
	}

	if a.yt.on {
		space := a.videoSpace()
		video := a.videoPanel(space)
		listW, listH := a.ytListSize()
		list := a.cache.ytList.get(listKey{listW, listH, a.yt.list.Revision()}, func() []string {
			return fitLines(a.yt.list.View(), listW, listH)
		})
		if space.beside {
			return joinColumns(video, list)
		}
		return append(video, list...)
	}
	if a.dj.on {
		return a.djLines()
	}

	tracksCache, tracks := &a.cache.tracks, &a.tracks
	if a.radio.on {
		tracksCache, tracks = &a.cache.radioList, &a.radio.list
	}
	main := slices.Clone(tracksCache.get(listKey{l.mainW, l.tracksH, tracks.Revision()}, func() []string {
		return fitLines(tracks.View(), l.mainW, l.tracksH)
	}))
	if l.visH > 0 {
		vis := panels.RenderVisualizerPanel(
			l.mainW,
			l.visH,
			a.visLevels,
			a.visualizerNotice(),
			panels.VisualizerStyle(a.config.VisualizerStyle),
			a.visMotion,
			false,
			0,
		)
		main = append(main, strings.Split(vis, "\n")...)
	}
	return main
}

// nowPlayingLines renders Now Playing.
func (a App) nowPlayingLines() []string {
	l := a.layout
	faded := a.faded()
	return slices.Clone(a.cache.nowPlaying.get(a.nowPlayingPanel.ViewKey(a.tick, faded), func() []string {
		return fitLines(a.nowPlayingPanel.View(a.tick, faded), l.nowPlayingW, l.nowPlayingH)
	}))
}
