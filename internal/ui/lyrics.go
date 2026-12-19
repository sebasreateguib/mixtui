package ui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/applescript"
	"github.com/sebasreateguib/mixtui/internal/lyrics"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
)

const lyricsTimeout = 30 * time.Second

// lyricsState is the lyrics of the track that plays, shown with L in place of
// Up Next. They are looked for only while they are shown, and kept by the
// client for each track.
type lyricsState struct {
	on     bool
	client *lyrics.Client

	checked bool         // track is the one that plays
	track   models.Track // the lyrics are of this track
	key     string       // its lyrics.Query key, "" when nothing plays

	loading bool
	lyrics  lyrics.Lyrics
	err     error
	top     int // first row shown of plain lyrics
	rev     int // grows with every change to what is shown
}

type lyricsMsg struct {
	key    string
	lyrics lyrics.Lyrics
	err    error
}

// toggleLyrics shows the lyrics in place of Up Next, or back.
func (a *App) toggleLyrics() tea.Cmd {
	a.lyrics.on = !a.lyrics.on
	a.lyrics.rev++
	if !a.lyrics.on {
		return nil
	}
	// Looked for again: the last try may have failed.
	a.lyrics.checked, a.lyrics.key = false, ""
	if !a.layout.complete() && a.focus != panelQueue {
		// Up Next, and so the lyrics, is only shown while it has the focus.
		a.focus = panelQueue
		a.relayout()
	}
	return a.syncLyrics()
}

// lyricsQuery is the song the lyrics of track are looked for as.
func (a App) lyricsQuery(track models.Track) (lyrics.Query, bool) {
	// What the radio plays has no lyrics: there is no telling how far into the
	// song it is.
	if track.Name == "" || a.radioActive() {
		return lyrics.Query{}, false
	}
	if a.ytActive() {
		return lyrics.FromVideo(track.Name, track.Artist, track.Duration), true
	}
	return lyrics.Query{Artist: track.Artist, Title: track.Name, Album: track.Album, Duration: track.Duration}, true
}

// syncLyrics looks for the lyrics of the track that plays when it changes,
// while they are shown.
func (a *App) syncLyrics() tea.Cmd {
	if !a.lyrics.on {
		return nil
	}
	track := a.displayedNowPlaying().Track
	if a.lyrics.checked && track == a.lyrics.track {
		return nil
	}
	a.lyrics.checked, a.lyrics.track = true, track
	a.lyrics.rev++ // the title shows its name
	q, ok := a.lyricsQuery(track)
	key := ""
	if ok {
		key = q.Key()
	}
	if key == a.lyrics.key {
		return nil // the same song: its views or its check mark changed
	}

	a.lyrics.key, a.lyrics.top = key, 0
	a.lyrics.lyrics, a.lyrics.err, a.lyrics.loading = lyrics.Lyrics{}, nil, false
	if !ok {
		return nil
	}
	if l, err, cached := a.lyrics.client.Cached(q); cached {
		a.lyrics.lyrics, a.lyrics.err = l, err
		return nil
	}
	a.lyrics.loading = true
	appleName := ""
	if !a.ytActive() {
		appleName = track.Name
	}
	return fetchLyrics(a.lyrics.client, q, appleName)
}

// fetchLyrics looks for the lyrics of q on LRCLIB. For a track of Apple Music
// (appleName set) it falls back on those Music may have in the song's file.
func fetchLyrics(client *lyrics.Client, q lyrics.Query, appleName string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lyricsTimeout)
		defer cancel()
		l, err := client.Fetch(ctx, q)
		if errors.Is(err, lyrics.ErrNotFound) && appleName != "" {
			if text := applescript.GetCurrentLyrics(appleName); text != "" {
				l, err = lyrics.FromText("", text, "Apple Music"), nil
				client.Store(q, l)
			}
		}
		return lyricsMsg{key: q.Key(), lyrics: l, err: err}
	}
}

func (a *App) receiveLyrics(msg lyricsMsg) {
	if msg.key != a.lyrics.key {
		return // the track changed meanwhile
	}
	a.lyrics.loading = false
	a.lyrics.lyrics, a.lyrics.err = msg.lyrics, msg.err
	a.lyrics.top = 0
	a.lyrics.rev++
}

// lyricsShown reports whether the lyrics are on screen, in place of Up Next.
func (a App) lyricsShown() bool {
	return a.lyrics.on && !a.layout.tooSmall() && (a.layout.complete() || a.queueInMain())
}

// lyricsSize is the size of the lyrics panel: that of Up Next.
func (a App) lyricsSize() (width, height int) {
	return a.layout.queueSize()
}

// lyricsPosition is where the song is now. Music is only asked every second
// or so: the time since is added while it plays.
func (a App) lyricsPosition() time.Duration {
	np := a.shownNowPlaying()
	pos := np.Position
	if !a.ytActive() && np.State == models.StatePlaying && !a.seek.dragging && !a.nowPlayingAt.IsZero() {
		pos += time.Since(a.nowPlayingAt).Seconds()
		if np.Track.Duration > 0 {
			pos = min(pos, np.Track.Duration)
		}
	}
	return time.Duration(pos * float64(time.Second))
}

// scrollLyrics moves plain lyrics with the keys that move lists. Synced
// lyrics follow the song.
func (a *App) scrollLyrics(key string) {
	l := a.lyrics.lyrics
	if a.lyrics.loading || len(l.Synced) > 0 || len(l.Plain) == 0 {
		return
	}
	w, h := a.lyricsSize()
	page := max(1, h-2)
	top := a.lyrics.top
	switch key {
	case "up", "k":
		top--
	case "down", "j":
		top++
	case "pgup", "ctrl+u":
		top -= page
	case "pgdown", "ctrl+d":
		top += page
	case "home", "g":
		top = 0
	case "end", "G":
		top = panels.LyricsMaxTop(l.Plain, w, h)
	}
	top = clamp(top, 0, panels.LyricsMaxTop(l.Plain, w, h))
	if top != a.lyrics.top {
		a.lyrics.top = top
		a.lyrics.rev++
	}
}

// currentLyricsLine is the line of the synced lyrics being sung, -1 before
// the first one or without synced lyrics.
func (a App) currentLyricsLine() int {
	if a.lyrics.loading || len(a.lyrics.lyrics.Synced) == 0 {
		return -1
	}
	return lyrics.CurrentLine(a.lyrics.lyrics.Synced, a.lyricsPosition())
}

// lyricsView is what the lyrics panel shows, with current the line being sung.
func (a App) lyricsView(current int) panels.LyricsView {
	s := a.lyrics
	v := panels.LyricsView{
		Track:   s.track.Name,
		Focused: a.focus == panelQueue,
		Current: current,
		Top:     s.top,
		Source:  s.lyrics.Source,
	}
	switch {
	case a.radioActive():
		v.Message = "No lyrics for the radio"
	case s.key == "":
		v.Message = "Nothing is playing"
	case s.loading:
		v.Message = "Looking for lyrics…"
	case s.err != nil && !errors.Is(s.err, lyrics.ErrNotFound):
		v.Message = "Could not get the lyrics - press L twice to try again"
	case s.lyrics.Instrumental && len(s.lyrics.Plain) == 0:
		v.Message = "♪ Instrumental ♪"
	case !s.lyrics.Found():
		v.Message = "No lyrics found"
	case len(s.lyrics.Synced) > 0:
		v.Synced = true
		v.Lines = make([]string, len(s.lyrics.Synced))
		for i, line := range s.lyrics.Synced {
			v.Lines[i] = line.Text
		}
	default:
		v.Lines = s.lyrics.Plain
	}
	return v
}

// lyricsLines renders the lyrics panel. It is drawn again only when the line
// being sung changes, not every frame.
func (a App) lyricsLines(width, height int) []string {
	current := a.currentLyricsLine()
	key := lyricsKey{width, height, a.lyrics.rev, current, a.focus == panelQueue}
	return a.cache.lyrics.get(key, func() []string {
		return fitLines(a.lyricsView(current).Render(width, height), width, height)
	})
}
