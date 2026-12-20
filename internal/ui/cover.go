package ui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/motion"
)

const (
	// coverDelay avoids looking for the cover of every album that is skipped.
	coverDelay = 800 * time.Millisecond
	// coverTimeout is how long finding and downloading a cover may take.
	coverTimeout = time.Minute

	// coverSize is the side of the animated cover in pixels, and
	// coverSizeInline where the terminal does not read files: there every
	// frame is compressed and written to it.
	coverSize, coverSizeInline = 480, 240
)

// coverState is the animated cover of the album that plays, over its photo.
type coverState struct {
	video  *artwork.Video // nil without real images
	player *motion.Player

	key    string // album whose cover is wanted, empty for none (see motion.Key)
	path   string // file being played
	shown  bool   // it moves: the panel shows it in place of the photo
	none   bool   // the album has none, or it could not be played
	cancel context.CancelFunc
}

type (
	coverWantedMsg struct{ key string }
	coverFoundMsg  struct {
		key, path string
		err       error
	}
	coverEventMsg motion.Event
)

func newCoverState(images, frameFiles bool) coverState {
	if !images {
		return coverState{}
	}
	video := artwork.NewVideo(frameFiles)
	return coverState{video: video, player: motion.NewPlayer(video.Frame)}
}

func (a App) waitCover() tea.Cmd {
	if a.cover.player == nil {
		return nil
	}
	events := a.cover.player.Events()
	return func() tea.Msg { return coverEventMsg(<-events) }
}

// wantedCover is the album whose animated cover has to show.
func (a App) wantedCover() string {
	if a.cover.video == nil || !a.config.PhotoArtwork || !a.config.AnimatedArtwork || a.ytActive() || a.radioActive() {
		return ""
	}
	return motion.Key(a.nowPlaying.Track.Artist, a.nowPlaying.Track.Album)
}

// syncCover follows the album that plays. The next song of the same one leaves
// the cover as it is.
func (a *App) syncCover() tea.Cmd {
	key := a.wantedCover()
	if key == a.cover.key {
		return nil
	}
	a.stopCover()
	a.cover.key = key
	if key == "" {
		return nil
	}
	return tea.Tick(coverDelay, func(time.Time) tea.Msg { return coverWantedMsg{key} })
}

// stopCover goes back to the photo.
func (a *App) stopCover() {
	if a.cover.cancel != nil {
		a.cover.cancel()
		a.cover.cancel = nil
	}
	a.cover.key, a.cover.none = "", false
	if a.cover.path == "" {
		return
	}
	a.cover.player.Stop()
	a.cover.path, a.cover.shown = "", false
	a.setPanelImage()
	a.cover.video.Clear()
}

// setPanelImage gives Now Playing the image it shows: the animated cover, the
// photo or, if there is none, the pixelated artwork.
func (a *App) setPanelImage() {
	id := a.imageID
	if a.cover.shown {
		id = a.cover.video.ID()
	}
	a.nowPlayingPanel.SetImage(id)
}

func (a *App) fetchCover(msg coverWantedMsg) tea.Cmd {
	if msg.key != a.cover.key || a.cover.cancel != nil {
		return nil // the album changed meanwhile
	}
	ctx, cancel := context.WithTimeout(context.Background(), coverTimeout)
	a.cover.cancel = cancel
	track := a.nowPlaying.Track
	song := motion.Song{Artist: track.Artist, Title: track.Name, Album: track.Album}
	return func() tea.Msg {
		defer cancel()
		path, err := motion.Fetch(ctx, song)
		return coverFoundMsg{msg.key, path, err}
	}
}

func (a *App) receiveCover(msg coverFoundMsg) {
	if msg.key != a.cover.key || msg.key == "" {
		return
	}
	a.cover.cancel = nil
	if msg.err != nil {
		a.cover.none = true
		if errors.Is(msg.err, motion.ErrNone) {
			a.setNotice("This album has no animated cover - showing the photo")
		} else {
			a.setNotice("Could not get the animated cover - showing the photo")
		}
		return
	}
	size := coverSizeInline
	if a.cover.video.Files() {
		size = coverSize
	}
	a.placeCover() // before the first frame
	if a.cover.player.Play(msg.path, size) == nil {
		a.cover.path = msg.path
	} else {
		a.cover.none = true
	}
}

// artworkMode is what Now Playing says about its artwork, empty in a terminal
// that can only show it pixelated.
func (a App) artworkMode() string {
	switch {
	case !a.imagesSupported:
		return ""
	case !a.config.PhotoArtwork:
		return "pixelated"
	case !a.config.AnimatedArtwork || a.cover.key == "": // a video has no animated cover
		return "photo"
	case a.cover.none:
		return "photo, not animated"
	case !a.cover.shown:
		return "animated…" // on its way
	}
	return "animated"
}

func (a *App) receiveCoverEvent(msg coverEventMsg) tea.Cmd {
	if msg.Path == a.cover.path && msg.Path != "" {
		if msg.Err != nil {
			key := a.cover.key
			a.stopCover()
			a.cover.key, a.cover.none = key, true // not again until the album changes
			a.setNotice("Could not play the animated cover - showing the photo")
			motion.Forget(msg.Path)
		} else {
			a.cover.shown = true
			a.setPanelImage()
		}
	}
	return a.waitCover()
}

// placeCover tells the cover where it is, and holds it still while nobody sees
// it or the song is paused.
func (a *App) placeCover() {
	if a.cover.video == nil || a.cover.key == "" {
		return
	}
	cols, rows := a.nowPlayingPanel.ArtworkSize()
	visible := cols > 0 && rows > 0 && !a.playerHasTrack() && !a.faded()
	a.cover.video.Place(cols, rows, visible)
	// The first frames go through even if it is paused: it replaces the photo.
	a.cover.player.SetPaused(!visible || !a.isPlaying())
}
