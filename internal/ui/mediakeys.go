package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/mediakeys"
	"github.com/sebasreateguib/mixtui/internal/radio"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

// ownListGrace is how long the media keys stay with the app once its list is
// not playing. Music reports that it stopped while it changes tracks, and a
// second press then must not go to it.
const ownListGrace = 3 * time.Second

type mediaKeyMsg mediakeys.Key

func waitMediaKeys() tea.Cmd {
	return func() tea.Msg { return mediaKeyMsg(<-mediakeys.Pressed()) }
}

// receiveMediaKey does what n and p do.
func (a *App) receiveMediaKey(key mediaKeyMsg) tea.Cmd {
	if mediakeys.Key(key) == mediakeys.Previous {
		return a.skip(-1)
	}
	return a.skip(1)
}

// skip goes to the next thing of the list that plays, or the previous one.
func (a *App) skip(delta int) tea.Cmd {
	switch {
	case a.radioActive():
		return a.radioStep(delta)
	case a.ytActive():
		return a.ytStep(delta)
	case a.withoutMusic():
		return nil
	case delta > 0:
		return a.nextCmd()
	default:
		return a.prevCmd()
	}
}

// takesMediaKeys reports whether the previous and next keys of the keyboard are
// for the app: only while it plays a list of its own. The rest of the time they
// belong to Music, or to whatever app is playing.
func (a *App) takesMediaKeys(now time.Time) bool {
	if a.playsOwnList() {
		a.ownListAt = now
	}
	return !a.ownListAt.IsZero() && now.Sub(a.ownListAt) < ownListGrace
}

func (a App) playsOwnList() bool {
	switch {
	case a.radioActive():
		return a.radio.status.State == radio.Playing || a.radio.status.State == radio.Loading
	case a.ytActive():
		return a.yt.pending != nil || a.yt.status.State == youtube.Playing || a.yt.status.State == youtube.Loading
	default:
		return a.hasContextualPlayback() && a.isPlaying()
	}
}
