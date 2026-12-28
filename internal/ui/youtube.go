package ui

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/applescript"
	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

const (
	kindYouTube = "youtube"

	ytSearchTimeout  = 45 * time.Second
	ytResolveTimeout = 45 * time.Second
	ytThumbTimeout   = 20 * time.Second

	// minVideoRows is the smallest video worth showing.
	minVideoRows = 4
	// maxVideoShare is the largest part of the main column the video takes.
	maxVideoShare = 0.6
	// minListWidth is the width kept for the results next to the video.
	minListWidth = 36
)

// ytState is everything about YouTube. With it on, the main column shows the
// video and the search results instead of the tracks and the visualizer.
//
// While a video is loaded the playback keys (space, n, p, + -, the progress
// bar) act on it, and the player bar and Now Playing show it. Apple Music is
// paused when a video starts, and a video is stopped when a track starts.
type ytState struct {
	on    bool
	full  bool             // the video takes the whole body, while one is loaded
	anim  videoTransition  // the video growing to the body, or shrinking back
	list  panels.TrackList // search results
	sides [sideLists]panels.SideList

	// history is kept between runs: the searches and the videos played.
	history config.History

	results   []youtube.Video
	shown     []youtube.Video // results of the channel selected, in list
	empty     string          // shown in list when there are no results
	query     string
	searchSeq int
	cached    map[string][]youtube.Video // results of each search of this run

	queue      []youtube.Video   // list the current video was started from
	index      int               // of the current video in queue
	upNext     panels.QueuePanel // queue, shown in Up Next while a video is loaded
	pending    *youtube.Video    // being resolved, before the player has it
	resolveSeq int
	resolved   *youtube.Cache // streams of the latest videos, while they work
	store      *youtube.Store // the latest videos, on disk; nil to save none
	renewing   string         // video whose stream is asked for while it plays
	starting   string         // video the player has, until its first frame
	fromCache  bool           // it was started from resolved
	renewed    bool           // its stream was refused, and asked for again
	pictured   bool           // a frame of the current video has been shown

	load      youtube.Load // the video on its way to its first frame
	loadMoves bool         // the frames of the loader are coming
	estimates youtube.Estimates
	stages    chan ytStageMsg

	// Thumbnail of the video thumbFor, shown as its artwork. Only the
	// latest one is kept on disk.
	thumbFor  string
	thumbPath string

	status youtube.Status // refreshed every tick
	player *youtube.Player
	video  *artwork.Video // nil without real images
}

type ytSearchMsg struct {
	seq    int
	query  string
	videos []youtube.Video
	err    error
}

type ytResolvedMsg struct {
	seq    int
	video  youtube.Video
	stream youtube.Stream
	stats  models.VideoStats
	cached bool // from ytState.resolved, without asking YouTube
	err    error
}

// ytRenewedMsg is a new stream for a video that plays from the disk.
type ytRenewedMsg struct {
	id     string
	stream youtube.Stream
	err    error
}

type ytEventMsg youtube.Event

type ytThumbMsg struct {
	id   string
	path string
	err  error
}

func newYTState(images, frameFiles bool, history config.History) ytState {
	youtube.RemoveStaleThumbnails()
	yt := ytState{
		list:     panels.NewTrackList(),
		sides:    newYTSides(history),
		history:  history,
		upNext:   panels.NewQueuePanel(),
		cached:   map[string][]youtube.Video{},
		resolved: youtube.NewCache(),
		stages:   make(chan ytStageMsg, 16),
	}
	yt.empty = "Press / to search YouTube"
	yt.list.SetTracks(kindYouTube, "", nil, yt.empty)
	if images {
		yt.video = artwork.NewVideo(frameFiles)
	}
	video := yt.video
	yt.player = youtube.NewPlayer(func(pix []byte, w, h int) {
		if video != nil {
			video.Frame(pix, w, h)
		}
	})
	return yt
}

// KeepVideos saves the videos played lately on disk, within the limit of the
// preferences. If they cannot be saved, they play from YouTube.
func (a *App) KeepVideos() {
	mb := youtube.DefaultStoreMB
	if a.config.VideoCacheMB != nil {
		mb = max(0, *a.config.VideoCacheMB)
	}
	store, err := youtube.OpenStore(int64(mb) << 20)
	if err != nil {
		return
	}
	a.yt.store = store
	a.yt.player.UseStore(store)
}

func (a App) waitYouTube() tea.Cmd {
	events := a.yt.player.Events()
	return func() tea.Msg { return ytEventMsg(<-events) }
}

// ytActive reports whether a video is loaded or about to be.
func (a App) ytActive() bool { return a.yt.pending != nil || a.yt.status.Active() }

// ytNowPlaying shows the video the way Apple Music tracks are shown.
func (a App) ytNowPlaying() models.NowPlaying {
	st := a.yt.status
	v := st.Video
	state := models.StateLoading
	switch {
	case a.yt.pending != nil:
		v = *a.yt.pending
		st.Position = 0
	case st.State == youtube.Playing || a.reopening(time.Now()):
		state = models.StatePlaying
	case st.State == youtube.Paused:
		state = models.StatePaused
	}
	np := models.NowPlaying{
		Track:      videoTrack(v),
		State:      state,
		Position:   st.Position,
		Volume:     st.Volume,
		RepeatMode: models.RepeatOff,
		Video:      v.Stats,
	}
	if st.Loop {
		np.RepeatMode = models.RepeatOne
	}
	if v.ID != "" && v.ID == a.yt.thumbFor {
		np.ArtworkPath = a.yt.thumbPath
	}
	return np
}

// videoTrack shows a video as a track. The check mark of a verified channel is
// part of its name, as on YouTube.
func videoTrack(v youtube.Video) models.Track {
	channel := v.Channel
	if v.Verified && channel != "" {
		channel += " ✓"
	}
	return models.Track{
		Name: v.Title, Artist: channel, Album: "YouTube", Duration: v.Duration,
		Format: "YouTube", Views: v.Stats.Views,
	}
}

// displayedNowPlaying is what the player bar and Now Playing show.
func (a App) displayedNowPlaying() models.NowPlaying {
	if a.radioActive() {
		return a.radioNowPlaying()
	}
	if a.ytActive() {
		return a.ytNowPlaying()
	}
	return a.nowPlaying
}

func (a *App) syncNowPlayingPanel() {
	a.nowPlayingPanel.SetNowPlaying(a.displayedNowPlaying())
}

// toggleYouTube shows or hides YouTube. Hiding it does not stop the video.
func (a *App) toggleYouTube() tea.Cmd {
	a.radio.on, a.dj.on = false, false
	a.yt.on = !a.yt.on
	a.yt.full = false
	a.yt.anim = videoTransition{}
	if a.yt.on {
		if err := youtube.Check(); err != nil && len(a.yt.results) == 0 {
			a.yt.list.SetTracks(kindYouTube, "", nil, err.Error())
		}
		a.focus = panelTracks
	}
	a.relayout()
	if !a.yt.on {
		return a.openMusic()
	}
	return nil
}

// searchYouTube shows the results of a query, searched again only if it was
// not searched before in this run.
func (a *App) searchYouTube(query string) tea.Cmd {
	a.yt.on = true
	a.yt.searchSeq++
	a.yt.query = query
	a.focus = panelTracks
	save := a.rememberSearch(query)
	seq := a.yt.searchSeq
	if videos, ok := a.yt.cached[query]; ok {
		a.receiveYTSearch(ytSearchMsg{seq: seq, query: query, videos: videos})
		a.relayout()
		return save
	}
	a.yt.list.SetLoading(kindYouTube, query)
	a.relayout()
	return tea.Batch(save, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ytSearchTimeout)
		defer cancel()
		videos, err := youtube.Search(ctx, query)
		return ytSearchMsg{seq: seq, query: query, videos: videos, err: err}
	})
}

func (a *App) receiveYTSearch(msg ytSearchMsg) {
	if msg.seq != a.yt.searchSeq {
		return
	}
	a.yt.empty = "Nothing found for \"" + msg.query + "\""
	if msg.err != nil {
		a.yt.empty = msg.err.Error()
	} else {
		a.yt.cached[msg.query] = msg.videos
	}
	a.yt.results = msg.videos
	a.setChannels()
	a.showResults()
}

// playVideo plays a video of queue, which the next and previous keys go
// through. Its stream is resolved first, which takes a few seconds.
func (a *App) playVideo(queue []youtube.Video, index int) tea.Cmd {
	if index < 0 || index >= len(queue) {
		return nil
	}
	wasPlayingMusic := a.isPlaying()
	stopRadio := a.stopRadio()
	a.yt.player.Stop()
	if a.yt.video != nil {
		a.yt.video.Clear()
	}
	a.yt.queue, a.yt.index = queue, index
	a.showVideoQueue()
	v := queue[index]
	a.yt.pending = &v
	a.yt.starting, a.yt.renewed, a.yt.pictured = "", false, false
	a.yt.resolveSeq++
	stage := youtube.StageStart
	if _, ok := a.keptVideo(v); ok {
		stage = youtube.StageReopen
	}
	a.yt.load = youtube.NewLoad(a.yt.estimates, stage, time.Now())
	refresh := a.refreshYouTube()
	thumb := a.fetchThumbnail(v.ID)
	resolve := a.resolveVideo(v, a.yt.resolveSeq)
	if wasPlayingMusic {
		return tea.Batch(resolve, thumb, refresh, stopRadio, pauseMusic())
	}
	return tea.Batch(resolve, thumb, refresh, stopRadio)
}

// keptVideo returns the stream of a video that can play without asking YouTube
// for it: its URLs still work, or it is on the disk.
func (a *App) keptVideo(v youtube.Video) (youtube.Resolved, bool) {
	if r, ok := a.yt.resolved.Get(v.ID, v.Duration, time.Now()); ok {
		return r, true
	}
	q, _ := a.videoQuality()
	return a.yt.store.Kept(v.ID, q)
}

// resolveVideo gets the stream of a video: a kept one, or from YouTube, which
// takes a few seconds. When YouTube does not answer, a video that is on the
// disk at a lower quality plays at that one.
func (a *App) resolveVideo(v youtube.Video, seq int) tea.Cmd {
	if r, ok := a.keptVideo(v); ok {
		return func() tea.Msg {
			return ytResolvedMsg{seq: seq, video: v, stream: r.Stream, stats: r.Stats, cached: true}
		}
	}
	stages, store := a.yt.stages, a.yt.store
	onStage := func(s youtube.Stage) {
		select {
		case stages <- ytStageMsg{seq, s}:
		default: // the loader can do without it
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ytResolveTimeout)
		defer cancel()
		stream, stats, err := youtube.Resolve(ctx, v.ID, onStage)
		if err != nil {
			if r, ok := store.Kept(v.ID, youtube.HD); ok {
				r.Stream.FullHD = ""
				return ytResolvedMsg{seq: seq, video: v, stream: r.Stream, stats: r.Stats, cached: true}
			}
		}
		return ytResolvedMsg{seq: seq, video: v, stream: stream, stats: stats, err: err}
	}
}

// fetchThumbnail downloads the thumbnail of a video, unless it is already
// there. It arrives as a ytThumbMsg.
func (a *App) fetchThumbnail(id string) tea.Cmd {
	if id == a.yt.thumbFor {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ytThumbTimeout)
		defer cancel()
		path, err := youtube.SaveThumbnail(ctx, id)
		return ytThumbMsg{id: id, path: path, err: err}
	}
}

// receiveYTThumb shows a thumbnail if its video is still the one playing.
// Without one, Now Playing says there is no artwork.
func (a *App) receiveYTThumb(msg ytThumbMsg) tea.Cmd {
	if msg.err != nil {
		return nil
	}
	current := a.yt.status.Video.ID
	if a.yt.pending != nil {
		current = a.yt.pending.ID
	}
	if msg.id != current || msg.id == a.yt.thumbFor {
		youtube.RemoveThumbnail(msg.path) // another video was chosen meanwhile
		return nil
	}
	youtube.RemoveThumbnail(a.yt.thumbPath)
	a.yt.thumbFor, a.yt.thumbPath = msg.id, msg.path
	return a.refreshYouTube()
}

func (a *App) receiveYTResolved(msg ytResolvedMsg) tea.Cmd {
	if msg.seq != a.yt.resolveSeq || a.yt.pending == nil {
		return nil // another video was chosen, or it was stopped
	}
	a.yt.pending = nil
	a.yt.load.Enter(youtube.StageOpen, time.Now())
	err := msg.err
	if err == nil {
		v := msg.video
		views := v.Stats.Views
		v.Stats = msg.stats
		if v.Stats.Views == 0 {
			v.Stats.Views = views // from the search
		}
		play := a.yt.player.Play
		a.yt.starting, a.yt.fromCache = v.ID, msg.cached
		if msg.cached {
			play = a.yt.player.PlayKnown
		} else if !v.Live {
			r := youtube.Resolved{Stream: msg.stream, Stats: v.Stats, Expires: msg.stream.Expiry()}
			a.yt.resolved.Put(v.ID, r, time.Now())
		}
		q, _ := a.videoQuality()
		if err = play(v, msg.stream, 0, q); err == nil {
			return tea.Batch(a.rememberVideo(v), a.refreshYouTube())
		}
	}
	a.setNotice("YouTube: " + err.Error())
	return a.refreshYouTube()
}

// renewVideo asks YouTube for the stream of the current video again, because
// the one it gave does not work.
func (a *App) renewVideo() tea.Cmd {
	v := a.yt.queue[a.yt.index]
	a.yt.resolved.Drop(v.ID)
	a.yt.store.Forget(v.ID)
	a.yt.pending = &v
	a.yt.starting, a.yt.renewed, a.yt.pictured = "", true, false
	a.yt.resolveSeq++
	a.yt.load.Restart(time.Now())
	return tea.Batch(a.resolveVideo(v, a.yt.resolveSeq), a.refreshYouTube())
}

// receiveYTEvent moves on to the next video at the end of one. A video that
// fails before its first frame is resolved again, once: the URLs of one from
// the cache may not work from this network anymore, and YouTube sometimes gives
// URLs that never do.
func (a *App) receiveYTEvent(e youtube.Event) tea.Cmd {
	var cmd tea.Cmd
	switch e.Kind {
	case youtube.Started:
		a.yt.starting, a.yt.renewed, a.yt.pictured = "", false, true
	case youtube.Failed:
		if id := a.yt.starting; id != "" && a.yt.index < len(a.yt.queue) && a.yt.queue[a.yt.index].ID == id &&
			(a.yt.fromCache || e.Refused && !a.yt.renewed) {
			return tea.Batch(a.renewVideo(), a.waitYouTube())
		}
		// One that repeats may go on for longer than its URLs work.
		if e.Refused && a.yt.pictured && a.yt.status.Loop && a.yt.index < len(a.yt.queue) {
			return tea.Batch(a.renewVideo(), a.waitYouTube())
		}
		// Its URLs do not have to be tried the next time.
		a.yt.resolved.Drop(a.yt.starting)
		a.yt.starting = ""
	}
	switch e.Kind {
	case youtube.Ended:
		if a.yt.index+1 < len(a.yt.queue) {
			cmd = a.playVideo(a.yt.queue, a.yt.index+1)
		} else if a.yt.video != nil {
			a.yt.video.Clear()
		}
	case youtube.Failed:
		a.setNotice("YouTube: " + e.Err.Error())
		if a.yt.video != nil {
			a.yt.video.Clear()
		}
	}
	return tea.Batch(cmd, a.refreshYouTube(), a.waitYouTube())
}

// stopYouTube ends the video, for when Apple Music takes over.
func (a *App) stopYouTube() tea.Cmd {
	if !a.ytActive() {
		return nil
	}
	a.yt.pending = nil
	a.yt.starting = ""
	a.yt.resolveSeq++
	a.yt.player.Stop()
	if a.yt.video != nil {
		a.yt.video.Clear()
	}
	return a.refreshYouTube()
}

// refreshYouTube reads the player's state and shows it.
func (a *App) refreshYouTube() tea.Cmd {
	wasActive := a.ytActive()
	a.yt.status = a.yt.player.Status()
	load := a.followLoad(time.Now())
	if a.yt.full && !a.ytActive() {
		a.yt.full = false // the video ended: the panels come back
		a.yt.anim = videoTransition{}
		a.relayout()
	}
	a.markCurrentVideo()
	a.syncNowPlayingPanel()
	if wasActive != a.ytActive() || a.ytActive() {
		return tea.Batch(load, a.syncImage()) // the artwork of Apple Music goes, or comes back
	}
	return load
}

func (a *App) markCurrentVideo() {
	if a.ytActive() {
		a.yt.list.SetCurrent(a.ytNowPlaying().Track)
	} else {
		a.yt.list.SetCurrent(models.Track{})
	}
}

func (a *App) ytTogglePause() tea.Cmd {
	if a.yt.pending != nil {
		return nil
	}
	if err := a.yt.player.TogglePause(); err != nil {
		a.setNotice("YouTube: " + err.Error())
	}
	return a.refreshYouTube()
}

func (a *App) ytStep(delta int) tea.Cmd {
	index := a.yt.index + delta
	if delta < 0 && a.yt.status.Position > 3 {
		index = a.yt.index // start over, as with tracks
	}
	if index < 0 || index >= len(a.yt.queue) {
		a.setNotice("End of the list")
		return nil
	}
	return a.playVideo(a.yt.queue, index)
}

func (a *App) ytChangeVolume(delta int) tea.Cmd {
	a.yt.player.SetVolume(clamp(a.yt.status.Volume+delta, 0, 100))
	return a.refreshYouTube()
}

// ytToggleLoop repeats the video, or goes on with the rest of the list. It
// stays for the next videos.
func (a *App) ytToggleLoop() tea.Cmd {
	on := !a.yt.status.Loop
	a.yt.player.SetLoop(on)
	if on {
		a.setNotice("Repeating this video")
	} else {
		a.setNotice("Repeat off")
	}
	return a.refreshYouTube()
}

func (a *App) ytSeek(pos float64) tea.Cmd {
	if err := a.yt.player.Seek(pos); err != nil {
		a.setNotice("YouTube: " + err.Error())
	}
	return a.refreshYouTube()
}

// showVideoQueue lists the queue in Up Next, with the current video marked.
func (a *App) showVideoQueue() {
	tracks := make([]models.QueueTrack, len(a.yt.queue))
	for i, v := range a.yt.queue {
		tracks[i] = models.QueueTrack{Index: i + 1, Track: videoTrack(v), IsCurrent: i == a.yt.index}
	}
	a.yt.upNext.SetTracks(tracks, "")
}

// upNext is the Up Next panel shown: the stations or the videos while one is
// loaded, the queue of Apple Music otherwise.
func (a *App) upNext() *panels.QueuePanel {
	if a.radioActive() {
		return &a.radio.upNext
	}
	if a.ytActive() {
		return &a.yt.upNext
	}
	return &a.queue
}

// playQueuedVideo jumps to the video selected in Up Next.
func (a *App) playQueuedVideo() tea.Cmd {
	qt := a.yt.upNext.Selected()
	if qt == nil {
		return nil
	}
	return a.playVideo(a.yt.queue, qt.Index-1)
}

// playSelectedVideo plays the selected result, and the results after it.
func (a *App) playSelectedVideo() tea.Cmd {
	i := a.yt.list.SelectedIndex() - 1
	if i < 0 || i >= len(a.yt.shown) {
		return nil
	}
	return a.playVideo(slices.Clone(a.yt.shown), i)
}

// videoSpace is the room of the video: its panel, and the picture in it.
type videoSpace struct {
	w, h       int  // the panel, h is 0 when there is none
	cols, rows int  // the picture
	beside     bool // the results go next to the panel, not below it
}

// videoSpace returns the size of the video panel and of the picture in it, in
// cells. The picture keeps 16:9 for the cell size the terminal reports, and
// has a frame of its own inside the panel's, with a column of room on its
// sides.
func (a App) videoSpace() videoSpace {
	l := a.layout
	if a.fullVideo() && !a.yt.anim.active {
		cols, rows := a.fullPicture()
		return videoSpace{w: a.width, h: l.bodyH, cols: cols, rows: rows}
	}
	if !a.yt.on || a.queueInMain() || l.tooSmall() {
		return videoSpace{w: l.mainW}
	}
	const chrome = 2 + 2*panels.ScreenBorder // the panel's frame and the picture's
	ratio := a.cellRatio
	// fit returns the rows of the picture in a panel of w columns and up to h
	// rows, with a space on each side of its frame.
	fit := func(w, h int) int {
		return min(int(math.Round(float64(w-chrome-2)*9/16/ratio)), h-chrome)
	}

	s := videoSpace{w: l.mainW}
	s.rows = fit(s.w, min(int(float64(l.colsH)*maxVideoShare), l.colsH-minQueueRows))
	// In a wide window with little height the picture is larger at the side.
	w := l.mainW - max(minListWidth, l.mainW*35/100)
	if rows := fit(w, l.colsH); rows >= minVideoRows && rows*4 >= s.rows*5 {
		s = videoSpace{w: w, rows: rows, beside: true}
	}
	if s.rows < minVideoRows {
		return videoSpace{w: l.mainW}
	}
	s.h = s.rows + chrome
	if s.beside {
		s.h = l.colsH
	}
	s.cols = min(s.w-chrome-2, int(math.Round(float64(s.rows)*16/9*ratio)))
	return s
}

// videoArea returns the height of the video panel and the size of the picture.
func (a App) videoArea() (panelH, cols, rows int) {
	s := a.videoSpace()
	return s.h, s.cols, s.rows
}

// ytListSize returns the size of the results, which get what the video leaves.
func (a App) ytListSize() (width, height int) {
	s := a.videoSpace()
	if s.beside {
		return a.layout.mainW - s.w, a.layout.colsH
	}
	return a.layout.mainW, a.layout.colsH - s.h
}

// videoQuality returns the quality videos play at, and whether it is chosen
// from the size of the picture: the lowest that has as many pixels as it. Only
// the full screen goes up to 1080p, if the terminal reads frames from files.
func (a App) videoQuality() (q youtube.Quality, auto bool) {
	if q, ok := youtube.ParseQuality(a.config.VideoQuality); ok {
		return q, false
	}
	_, _, rows := a.videoArea()
	_, cellH := artwork.CellSize()
	return youtube.QualityFor(rows*cellH, a.highestAutoQuality()), true
}

func (a App) highestAutoQuality() youtube.Quality {
	if a.fullVideo() && !a.yt.anim.active && a.yt.video != nil && a.yt.video.Files() {
		return youtube.FullHD
	}
	return youtube.HD
}

// cycleVideoQuality goes to the next quality, the automatic one after the
// highest. The video that plays changes at once, from where it is.
func (a *App) cycleVideoQuality() tea.Cmd {
	next := youtube.Qualities[0].String()
	if q, ok := youtube.ParseQuality(a.config.VideoQuality); ok {
		next = ""
		if i := slices.Index(youtube.Qualities, q); i+1 < len(youtube.Qualities) {
			next = youtube.Qualities[i+1].String()
		}
	}
	a.config.VideoQuality = next
	q, auto := a.videoQuality()
	renew := a.setVideoQuality(q)
	notice := "Video quality: " + qualityLabel(q, auto)
	if renew != nil || a.yt.renewing != "" {
		notice += ", asking YouTube for it"
	} else if st := a.yt.player.Status(); st.Active() && st.Quality < q {
		notice += ", this video has up to " + st.Quality.String()
	}
	a.setNotice(notice)
	return tea.Batch(renew, a.saveConfig())
}

// setVideoQuality changes the quality of the video that plays. One that plays
// from the disk may need a stream that has expired: it goes on as it is while
// YouTube is asked for another (see receiveYTRenewed).
func (a *App) setVideoQuality(q youtube.Quality) tea.Cmd {
	if !a.yt.player.Expired(q) {
		a.yt.renewing = ""
		a.yt.player.SetQuality(q)
		return nil
	}
	id := a.yt.player.Status().Video.ID
	if a.yt.renewing == id {
		return nil // already asked for
	}
	a.yt.renewing = id
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ytResolveTimeout)
		defer cancel()
		stream, _, err := youtube.Resolve(ctx, id, nil)
		return ytRenewedMsg{id: id, stream: stream, err: err}
	}
}

// receiveYTRenewed takes the video to the quality its new stream was for,
// which may have changed meanwhile.
func (a *App) receiveYTRenewed(msg ytRenewedMsg) tea.Cmd {
	if msg.id != a.yt.renewing {
		return nil // it is not needed anymore
	}
	a.yt.renewing = ""
	if a.yt.pending != nil || a.yt.player.Status().Video.ID != msg.id {
		return nil // another video was chosen
	}
	if msg.err != nil {
		a.setNotice("YouTube: " + msg.err.Error())
		return nil
	}
	a.yt.player.Renew(msg.stream)
	if q, auto := a.videoQuality(); !auto || q > a.yt.status.Quality {
		a.yt.player.SetQuality(q)
	}
	return a.refreshYouTube()
}

func qualityLabel(q youtube.Quality, auto bool) string {
	if auto {
		return q.String() + " (auto)"
	}
	return q.String()
}

// fullVideoQuality is the quality of the video while it takes the whole body,
// without the panel that shows it in its title.
func (a App) fullVideoQuality() string {
	if !a.fullVideo() || a.yt.anim.active || !a.yt.status.Active() {
		return ""
	}
	return qualityLabel(a.yt.status.Quality, a.config.VideoQuality == "")
}

// fullPicture returns the size of the picture over the whole body: as tall
// as the body, or as wide as the window, in 16:9.
func (a App) fullPicture() (cols, rows int) {
	rows = a.layout.bodyH
	cols = int(math.Round(float64(rows) * 16 / 9 * a.cellRatio))
	if cols > a.width {
		cols = a.width
		rows = int(math.Round(float64(cols) * 9 / 16 / a.cellRatio))
	}
	return cols, rows
}

// toggleFullVideo shows the video in place of the panels, or back. With
// animate, it grows from its panel to the whole body, or shrinks back, as the
// visualizer does.
func (a *App) toggleFullVideo(animate bool) tea.Cmd {
	if !a.yt.full && !a.ytActive() {
		a.setNotice("Play a video first")
		return nil
	}
	box, pic := a.videoRect()
	running := a.yt.anim.active
	a.yt.full = !a.yt.full
	if !animate || a.layout.tooSmall() {
		a.yt.anim = videoTransition{}
		a.relayout()
		return a.raiseVideoQuality()
	}
	// Turned around halfway: it goes back from where it is.
	a.yt.anim = videoTransition{active: true, from: box, fromPic: pic, start: time.Now()}
	a.relayout()
	if running {
		return nil // its frames are already coming
	}
	return videoAnimCmd()
}

// raiseVideoQuality takes a video at the automatic quality up to the one the
// whole body needs, from where it is. It does not go down on the way back,
// which would stop the video again.
func (a *App) raiseVideoQuality() tea.Cmd {
	if q, auto := a.videoQuality(); a.fullVideo() && auto && a.yt.status.Active() && q > a.yt.status.Quality {
		return a.setVideoQuality(q)
	}
	return nil
}

// videoTransition is the video growing to the whole body, or shrinking back
// to its panel: a box that covers the panels, with the picture in it.
type videoTransition struct {
	active        bool
	from, fromPic rect // the box and the picture when it started
	start         time.Time
	p             float64 // progress, 0 to 1
}

type videoAnimMsg time.Time

func videoAnimCmd() tea.Cmd {
	return tea.Tick(time.Second/60, func(t time.Time) tea.Msg { return videoAnimMsg(t) })
}

// stepVideoAnim moves the transition to the current time.
func (a *App) stepVideoAnim() tea.Cmd {
	if !a.yt.anim.active {
		return nil
	}
	a.yt.anim.p = min(1, float64(time.Since(a.yt.anim.start))/float64(visAnimDuration))
	if a.yt.anim.p >= 1 {
		a.yt.anim = videoTransition{}
		a.relayout() // the results take the rest of the column, or none of it
		return a.raiseVideoQuality()
	}
	a.placeVideo()
	return videoAnimCmd()
}

// videoTarget is where the video goes: the box it is drawn in, and the
// picture in it. Over the body, the picture is centered without frames; in
// its panel, it is where VideoView draws it.
func (a App) videoTarget() (box, pic rect) {
	l := a.layout
	if a.yt.full {
		cols, rows := a.fullPicture()
		return rect{0, 0, a.width, l.bodyH}, rect{(a.width - cols) / 2, (l.bodyH - rows) / 2, cols, rows}
	}
	space := a.videoSpace()
	panelW, panelH, cols, rows := space.w, space.h, space.cols, space.rows
	if panelH == 0 {
		return rect{l.leftW, 0, l.mainW, 0}, rect{l.leftW, 0, 0, 0}
	}
	screenW, screenH := cols+2*panels.ScreenBorder, rows+2*panels.ScreenBorder
	x := l.leftW + 1 + (panelW-2-screenW)/2 + panels.ScreenBorder
	y := 1 + (panelH-2-screenH)/2 + panels.ScreenBorder
	return rect{l.leftW, 0, panelW, panelH}, rect{x, y, cols, rows}
}

// videoRect is where the box and the picture are drawn now. The picture
// stays inside the box.
func (a App) videoRect() (box, pic rect) {
	box, pic = a.videoTarget()
	if !a.yt.anim.active {
		return box, pic
	}
	e := easeOut(a.yt.anim.p)
	box = mixRect(a.yt.anim.from, box, e).clip(a.width, a.layout.bodyH)
	pic = mixRect(a.yt.anim.fromPic, pic, e)
	pic.x, pic.y = max(pic.x, box.x), max(pic.y, box.y)
	pic.w = max(0, min(pic.w, box.x+box.w-pic.x))
	pic.h = max(0, min(pic.h, box.y+box.h-pic.y))
	return box, pic
}

// fullVideo reports whether the video takes the whole body, or is growing
// to it.
func (a App) fullVideo() bool {
	return a.yt.full && a.yt.on && a.ytActive() && !a.layout.tooSmall()
}

// videoBoxLines renders the box of the video, with the picture at pic, or a
// message in the middle.
func (a App) videoBoxLines(box, pic rect) []string {
	np := a.ytNowPlaying()
	lines := make([]string, box.h)
	text := ""
	switch {
	case np.State == models.StateLoading:
		if !a.faded() {
			lines = a.loader(time.Now()).Lines(box.w, box.h)
		}
	case a.yt.video == nil:
		text = "Playing the audio - the picture needs Ghostty or Kitty"
	case a.faded() || pic.w <= 0 || pic.h <= 0:
		// The picture is hidden behind popups.
	default:
		pad := strings.Repeat(" ", pic.x-box.x)
		for i, l := range strings.Split(artwork.Cells(a.yt.video.ID(), pic.w, pic.h), "\n") {
			lines[pic.y-box.y+i] = pad + l
		}
	}
	if text != "" && box.h > 0 {
		lines[box.h/2] = panels.Center(theme.Dim.Render(text), box.w)
	}
	return fitLines(strings.Join(lines, "\n"), box.w, box.h)
}

// placeVideo tells the video where it is on the screen, and hides it behind
// popups and when the panel is not there.
func (a *App) placeVideo() {
	if a.yt.video == nil {
		return
	}
	cols, rows := 0, 0
	if a.yt.anim.active {
		_, pic := a.videoRect()
		cols, rows = pic.w, pic.h
	} else {
		_, cols, rows = a.videoArea()
	}
	a.yt.video.Place(cols, rows, cols > 0 && rows > 0 && !a.faded())
}

// videoPanel renders the video panel.
func (a App) videoPanel(space videoSpace) []string {
	cols, rows := space.cols, space.rows
	np := a.ytNowPlaying()
	view := panels.VideoView{
		Title:   np.Track.Name,
		Channel: np.Track.Artist,
		Faded:   a.faded(),
	}
	if a.ytActive() {
		view.Quality = qualityLabel(a.yt.status.Quality, a.config.VideoQuality == "")
	}
	switch {
	case !a.ytActive():
		view.Message = "Press / to search YouTube"
	case np.State == models.StateLoading:
		view.Loader = a.loader(time.Now())
		if a.yt.video != nil {
			view.Cols, view.Rows = cols, rows // the frame, empty
		}
	case a.yt.video == nil:
		view.Message = "Playing the audio - the picture needs Ghostty or Kitty"
	case a.yt.anim.active:
		view.Cols, view.Rows = cols, rows // the picture is in the box that moves
	default:
		view.ImageID, view.Cols, view.Rows = a.yt.video.ID(), cols, rows
	}
	return fitLines(view.Render(space.w, space.h), space.w, space.h)
}

func pauseMusic() tea.Cmd {
	return func() tea.Msg {
		_ = applescript.Pause()
		time.Sleep(settleDelay)
		np, _ := applescript.GetNowPlaying()
		return nowPlayingMsg(np)
	}
}
