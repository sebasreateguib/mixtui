package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/models"
)

// seekMargin keeps a seek to the end of the bar from skipping to the next track.
const seekMargin = 1.0

// seek is the state of moving the playback position with the mouse.
type seek struct {
	dragging bool
	target   float64 // position under the mouse
	sent     float64 // last position sent to Music
	pending  int     // seeks Music has not confirmed yet
}

// shownNowPlaying is what the UI displays: the position under the mouse while
// the bar is dragged.
func (a App) shownNowPlaying() models.NowPlaying {
	np := a.displayedNowPlaying()
	if a.seek.dragging {
		np.Position = a.seek.target
	}
	return np
}

// playerHasTrack reports whether the player bar has the name of the track: the
// Now Playing panel, which shows it, is not on screen in narrow windows nor in
// full screen.
func (a App) playerHasTrack() bool {
	return !a.layout.complete() || a.fullVisualizer() && !a.visAnim.active || a.fullVideo() && !a.yt.anim.active
}

// playerBar locates the progress bar on the screen.
func (a App) playerBar() (x, y, width int) {
	line := newPlayerLine(a.shownNowPlaying(), a.width, a.playerHasTrack())
	// 1: the frame's border.
	return 1 + line.barX, a.layout.bodyH + 1, line.barW
}

// onRepeat reports whether a cell of the screen is on the repeat mode of the
// player bar, which works as a button.
func (a App) onRepeat(x, y int) bool {
	if y != a.layout.bodyH {
		return false
	}
	np := a.shownNowPlaying()
	top, _, _ := strings.Cut(renderPlayer(np, a.width, a.playerHasTrack(), a.fullVideoQuality()), "\n")
	before, after, shown := strings.Cut(ansi.Strip(top), "↺ ")
	if !shown { // no room for it
		return false
	}
	value, _, _ := strings.Cut(after, " ")
	from := ansi.StringWidth(before)
	return x >= from-1 && x <= from+2+ansi.StringWidth(value)
}

// seekTo aims at the position under column x.
func (a *App) seekTo(x int) {
	barX, _, width := a.playerBar()
	total := a.displayedNowPlaying().Track.Duration
	cell := clamp(x-barX, 0, width-1)
	target := total * float64(cell) / float64(max(1, width-1))
	a.seek.target = max(0, min(target, total-seekMargin))
}

func (a *App) handleMouse(msg tea.MouseMsg) tea.Cmd {
	// With the mouse enabled, terminals stop sending the wheel as arrow keys.
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return a.handleKey(tea.KeyMsg{Type: tea.KeyUp})
	case tea.MouseButtonWheelDown:
		return a.handleKey(tea.KeyMsg{Type: tea.KeyDown})
	}

	switch msg.Action {
	case tea.MouseActionPress:
		a.seek.dragging = false
		if msg.Button == tea.MouseButtonLeft && a.popup == popupNone && !a.layout.tooSmall() &&
			!a.radioActive() && a.onRepeat(msg.X, msg.Y) {
			return a.toggleRepeat()
		}
		np := a.displayedNowPlaying()
		if msg.Button != tea.MouseButtonLeft || a.popup != popupNone || a.layout.tooSmall() ||
			np.State == models.StateStopped || np.Track.Duration <= 0 {
			return nil
		}
		if x, y, w := a.playerBar(); msg.Y == y && msg.X >= x && msg.X < x+w {
			a.seek.dragging = true
			a.seekTo(msg.X)
		}

	case tea.MouseActionMotion:
		if a.seek.dragging {
			a.seekTo(msg.X)
		}

	case tea.MouseActionRelease:
		if a.seek.dragging {
			a.seekTo(msg.X)
			a.seek.dragging = false
			if a.ytActive() {
				return a.ytSeek(a.seek.target)
			}
			a.seek.sent = a.seek.target
			a.seek.pending++
			// Right away, so that nothing acts on the old position.
			a.nowPlaying.Position = a.seek.sent
			a.nowPlayingAt = time.Now()
			a.jumpedAt = a.nowPlayingAt
			return doSeek(a.seek.target)
		}
	}
	return nil
}
