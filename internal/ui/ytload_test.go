package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/youtube"
)

func loadingVideo(t *testing.T) App {
	v := []youtube.Video{{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200}, {ID: "bbbbbbbbbbb", Title: "Second video", Duration: 100}}
	a := send(t, filledApp(t), press("y"))
	return send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: v}, press("enter"))
}

func TestLoaderFollowsTheStages(t *testing.T) {
	a := loadingVideo(t)
	for _, want := range []string{"Contacting YouTube", "about 6 s left", "0%"} {
		if !strings.Contains(checkScreen(t, a), want) {
			t.Fatalf("the loader lacks %q", want)
		}
	}
	a = send(t, a, ytStageMsg{a.yt.resolveSeq, youtube.StageSolve})
	if screen := checkScreen(t, a); !strings.Contains(screen, "Solving YouTube's challenge") || !strings.Contains(screen, "about 3 s left") {
		t.Fatal("the loader does not show the new stage")
	}

	// It moves by itself, with only one clock.
	if !a.yt.loadMoves || a.followLoad(time.Now()) != nil {
		t.Fatal("the clock of the loader is not on, or there are two")
	}
	time.Sleep(20 * time.Millisecond)
	if b := send(t, a, ytLoadAnimMsg(time.Now())); b.yt.load.Progress() <= a.yt.load.Progress() {
		t.Fatal("the bar does not move")
	}

	// A stage of the video that was left does not count for the next one.
	old := a.yt.resolveSeq
	a = send(t, a, press("n"), ytStageMsg{old, youtube.StageFormats})
	if a.yt.load.Stage() != youtube.StageStart {
		t.Fatalf("the second video is at stage %v", a.yt.load.Stage())
	}

	// Late, it says so.
	a.yt.load = youtube.NewLoad(a.yt.estimates, youtube.StageStart, time.Now().Add(-20*time.Second))
	if !strings.Contains(checkScreen(t, a), "taking longer than usual · 20 s") {
		t.Fatal("the loader does not say that it is late")
	}

	// Stopped, the clock ends and nothing is learned.
	before := a.yt.estimates
	a = send(t, a, press("x"), ytLoadAnimMsg(time.Now()))
	if a.yt.load.Active() || a.yt.loadMoves || a.yt.estimates != before || a.config.VideoLoad != nil {
		t.Fatal("the loader goes on after the video was stopped")
	}
}

func TestLoaderLearnsWhenItPlays(t *testing.T) {
	a := loadingVideo(t)
	a.yt.load = youtube.NewLoad(a.yt.estimates, youtube.StageStart, time.Now().Add(-20*time.Second))
	before := a.yt.estimates
	a.yt.pending = nil
	a.yt.status = youtube.Status{State: youtube.Playing}
	if a.followLoad(time.Now()) == nil {
		t.Fatal("what it learned is not saved")
	}
	if a.yt.load.Active() || a.yt.estimates[youtube.StageStart] <= before[youtube.StageStart] ||
		youtube.ParseEstimates(a.config.VideoLoad) != a.yt.estimates {
		t.Fatalf("learned %v, saved %v", a.yt.estimates, a.config.VideoLoad)
	}

	// Without images, the place of the loader is for a message.
	if screen := checkScreen(t, a); !strings.Contains(screen, "needs Ghostty") || strings.Contains(screen, "left") {
		t.Fatal("the loader is still there while it plays")
	}

	// Moving in the video opens it again: shown, not saved.
	a.config.VideoLoad = nil
	a.yt.status.State = youtube.Loading
	a.followLoad(time.Now())
	if a.yt.load.Stage() != youtube.StageReopen {
		t.Fatal("no loader after a seek")
	}
	a.yt.status.State = youtube.Playing
	if a.followLoad(time.Now()); a.config.VideoLoad != nil {
		t.Fatal("saved after a seek")
	}
}

func TestLoaderFitsEverywhere(t *testing.T) {
	a := loadingVideo(t)
	for _, size := range []tea.WindowSizeMsg{{Width: 60, Height: 16}, {Width: 80, Height: 24}, {Width: 200, Height: 60}} {
		b := send(t, a, size)
		checkScreen(t, b)
		b = send(t, b, press("z"))
		b.yt.anim = videoTransition{}
		checkScreen(t, b)
	}
}

// A link that YouTube refuses is changed for another one, only once, and the
// loader goes on from where it was.
func TestRefusedVideoIsAskedForAgain(t *testing.T) {
	refused := ytEventMsg(youtube.Event{Kind: youtube.Failed, Err: errors.New("403 Forbidden"), Refused: true})
	started := func(a App) App { // as if the player had it
		a.yt.pending, a.yt.starting, a.yt.fromCache = nil, "aaaaaaaaaaa", false
		return a
	}
	a := loadingVideo(t)
	a.yt.load = youtube.NewLoad(a.yt.estimates, youtube.StageStart, time.Now().Add(-5*time.Second))
	a.yt.load.Enter(youtube.StageOpen, time.Now())
	a.yt.load.Move(time.Now())
	before, seq := a.yt.load, a.yt.resolveSeq

	a = send(t, started(a), refused)
	if a.yt.pending == nil || a.yt.resolveSeq == seq || a.notice != "" {
		t.Fatalf("not asked for again: pending %v, notice %q", a.yt.pending != nil, a.notice)
	}
	if a.yt.load.Stage() != youtube.StageStart || a.yt.load.Progress() < before.Progress() || a.yt.load.Elapsed(time.Now()) < 5 {
		t.Fatal("the loader started over")
	}
	if !strings.Contains(checkScreen(t, a), "Asking YouTube for another link") {
		t.Fatal("the loader does not say it")
	}

	a = send(t, started(a), refused)
	if a.yt.pending != nil || !strings.Contains(a.notice, "403") {
		t.Fatalf("refused twice: pending %v, notice %q", a.yt.pending != nil, a.notice)
	}

	// Another failure is not about the link, and one after it played neither.
	for name, e := range map[string]ytEventMsg{"other": ytEventMsg(youtube.Event{Kind: youtube.Failed, Err: errors.New("no sound")}), "late": refused} {
		b := started(loadingVideo(t))
		if name == "late" {
			b = send(t, b, ytEventMsg(youtube.Event{Kind: youtube.Started}))
		}
		if b = send(t, b, e); b.yt.pending != nil || b.notice == "" {
			t.Errorf("%s: asked for again", name)
		}
	}

	// Each video has its own chance.
	a = send(t, started(loadingVideo(t)), refused, press("n"))
	if a.yt.renewed {
		t.Error("the next video lost its chance")
	}
}

// A video that is resumed or moved keeps its picture, and the loader only comes
// when it takes long.
func TestReopeningKeepsThePicture(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	v := youtube.Video{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200}
	a.yt.queue = []youtube.Video{v}
	a.yt.status = youtube.Status{Video: v, State: youtube.Loading}
	now := time.Now()
	a.followLoad(now)
	if a.reopening(now) || !strings.Contains(a.View(), "Opening the video") {
		t.Fatal("no loader before the first frame")
	}

	a.yt.pictured = true
	if s := a.View(); strings.Contains(s, "Opening the video") || !strings.Contains(s, "Playing") || strings.Contains(s, "Loading") {
		t.Fatal("the loader flashes when the video is resumed")
	}
	if a.reopening(now.Add(reopenGrace)) {
		t.Fatal("no loader for a video that takes long")
	}
	a.yt.status.Retries = 1
	if a.reopening(now) {
		t.Fatal("no loader while YouTube refuses the video")
	}
	a.yt.status.Retries = 0
	if a.playVideo(a.yt.queue, 0); a.yt.pictured {
		t.Fatal("another video starts with the picture of the previous one")
	}
}
