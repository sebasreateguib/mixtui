package ui

import (
	"fmt"
	"math"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

// ytStageMsg is a stage of resolving a video that started.
type ytStageMsg struct {
	seq   int
	stage youtube.Stage
}

func (a App) waitYTStage() tea.Cmd {
	stages := a.yt.stages
	return func() tea.Msg { return <-stages }
}

func (a *App) receiveYTStage(msg ytStageMsg) {
	if msg.seq == a.yt.resolveSeq && a.yt.pending != nil {
		a.yt.load.Enter(msg.stage, time.Now())
	}
}

type ytLoadAnimMsg time.Time

func loadAnimCmd() tea.Cmd {
	return tea.Tick(time.Second/30, func(t time.Time) tea.Msg { return ytLoadAnimMsg(t) })
}

// followLoad starts the loader when the video is not playing yet, and ends it
// when it is, learning how long it took.
func (a *App) followLoad(now time.Time) tea.Cmd {
	if a.yt.pending == nil && a.yt.status.State != youtube.Loading {
		load := a.yt.load
		a.yt.load = youtube.Load{}
		if !load.Active() || a.yt.status.State != youtube.Playing {
			return nil // there was none, or it did not get to play
		}
		a.yt.estimates = load.Learn(now)
		if load.Stage() == youtube.StageReopen {
			return nil // also after a seek or a pause: not worth a file each time
		}
		a.config.VideoLoad = a.yt.estimates[:]
		return a.saveConfig()
	}
	if !a.yt.load.Active() { // it was moved, or resumed
		a.yt.load = youtube.NewLoad(a.yt.estimates, youtube.StageReopen, now)
	}
	if a.yt.loadMoves {
		return nil
	}
	a.yt.loadMoves = true
	return loadAnimCmd()
}

// reopenGrace is how long a video that is resumed or moved keeps its last frame
// before the loader takes its place. From the disk it opens much sooner, and
// the loader would only flash.
const reopenGrace = time.Second

// reopening reports whether the video that plays is being opened again, and has
// not taken long: it is shown as if it were already playing.
func (a App) reopening(now time.Time) bool {
	return a.yt.pictured && a.yt.pending == nil && a.yt.status.State == youtube.Loading && a.yt.status.Retries == 0 &&
		(!a.yt.load.Active() || a.yt.load.Elapsed(now) < reopenGrace.Seconds())
}

// stepLoad moves the loader to the current time.
func (a *App) stepLoad() tea.Cmd {
	if !a.yt.load.Active() {
		a.yt.loadMoves = false
		return nil
	}
	a.yt.load.Move(time.Now())
	return loadAnimCmd()
}

// loadLate is how many seconds after the estimate a video is said to be slow.
const loadLate = 3

// loader says what the video is waiting for, and for how long.
func (a App) loader(now time.Time) *panels.Loader {
	load := a.yt.load
	if !load.Active() {
		load = youtube.NewLoad(a.yt.estimates, youtube.StageStart, now)
	}
	l := &panels.Loader{
		Label:    stageLabel(load.Stage()),
		Progress: load.Progress(),
		Time:     load.Elapsed(now),
	}
	if a.yt.renewed && load.Stage() == youtube.StageStart {
		l.Label = "Asking YouTube for another link"
	}
	if n := a.yt.status.Retries; n > 0 && a.yt.pending == nil {
		l.Label = fmt.Sprintf("Waiting for YouTube to let it play · try %d", n+1)
	}
	switch left := load.Left(now); {
	case left >= 1:
		l.Left = fmt.Sprintf("about %d s left", int(math.Round(left)))
	case left > -loadLate:
		l.Left = "almost ready"
	default:
		l.Left = fmt.Sprintf("taking longer than usual · %d s", int(load.Elapsed(now)))
	}
	return l
}

func stageLabel(s youtube.Stage) string {
	switch s {
	case youtube.StagePage:
		return "Reading the video page"
	case youtube.StagePlayer:
		return "Getting YouTube's player"
	case youtube.StageStreams:
		return "Asking for the streams"
	case youtube.StageSolve:
		return "Solving YouTube's challenge"
	case youtube.StageFormats:
		return "Choosing the best quality"
	case youtube.StageOpen, youtube.StageReopen:
		return "Opening the video"
	default:
		return "Contacting YouTube"
	}
}
