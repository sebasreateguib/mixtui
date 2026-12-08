package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

// insideBody fails when r goes out of the body of a.
func insideBody(t *testing.T, a App, r rect, what string) {
	t.Helper()
	if r.x < 0 || r.y < 0 || r.w < 0 || r.h < 0 || r.x+r.w > a.width || r.y+r.h > a.layout.bodyH {
		t.Errorf("%s %+v is out of the body of %dx%d", what, r, a.width, a.layout.bodyH)
	}
}

// fromOutside are where an animation may have started before the terminal
// shrank: bigger than the body, or past its edges.
var fromOutside = []rect{{0, 0, 400, 200}, {130, 40, 80, 30}, {-10, -5, 50, 10}}

// Resized while it grows, the visualizer ends up full screen at once.
func TestResizeEndsTheVisualizerAnimation(t *testing.T) {
	a := send(t, filledApp(t), press("z"))
	if !a.visAnim.active {
		t.Fatal("z did not start growing the visualizer")
	}
	a.visAnim.start = time.Now().Add(-visAnimDuration / 2)
	a = send(t, a, visAnimMsg(time.Now()))
	a = send(t, a, tea.WindowSizeMsg{Width: 90, Height: 30})
	if a.visAnim.active {
		t.Fatal("the visualizer still moves after the resize")
	}
	if !a.fullVisualizer() {
		t.Fatal("the visualizer is not full screen")
	}
	checkScreen(t, a)
}

// The visualizer never goes out of the body, wherever its animation began.
func TestVisualizerAnimationStaysInTheBody(t *testing.T) {
	a := send(t, filledApp(t), press("z"))
	for _, from := range fromOutside {
		for _, p := range []float64{0, 0.3, 0.7} {
			a.visAnim = visTransition{active: true, from: from, start: time.Now(), p: p}
			insideBody(t, a, a.visRect(), "visualizer")
			checkScreen(t, a)
		}
	}
}

// Going full screen and back never asks cava for other bars: it would restart,
// and the bars would freeze while it starts again.
func TestFullVisualizerKeepsTheCavaBars(t *testing.T) {
	a := filledApp(t)
	bars := a.visualizerBars()
	if bars <= panels.VisualizerBars(a.layout.mainW) {
		t.Fatalf("%d bars: not enough for the full screen", bars)
	}
	for _, step := range []tea.Msg{press("z"), visAnimMsg(time.Now().Add(time.Second)), press("z"), press("z")} {
		a = send(t, a, step)
		if a.visAnim.active {
			a.visAnim.start = time.Now().Add(-time.Second)
			a = send(t, a, visAnimMsg(time.Now()))
		}
		if got := a.visualizerBars(); got != bars {
			t.Fatalf("after %v: %d bars, was %d", step, got, bars)
		}
		checkScreen(t, a)
	}
}

// playingVideo is filledApp with a video playing in YouTube.
func playingVideo(t *testing.T) App {
	t.Helper()
	a := send(t, filledApp(t), press("y"))
	a.cellRatio = 2
	a = send(t, a, press("/"), press("l"), press("o"), press("f"), press("i"), press("enter"))
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "lofi", videos: []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video", Channel: "Chan", Duration: 200},
	}})
	return send(t, a, press("enter"))
}

// Resized while it grows, the video ends up full screen at once.
func TestResizeEndsTheVideoAnimation(t *testing.T) {
	a := send(t, playingVideo(t), press("z"))
	if !a.yt.anim.active {
		t.Fatal("z did not start growing the video")
	}
	a.yt.anim.start = time.Now().Add(-visAnimDuration / 2)
	a = send(t, a, videoAnimMsg(time.Now()))
	a = send(t, a, tea.WindowSizeMsg{Width: 90, Height: 30})
	if a.yt.anim.active {
		t.Fatal("the video still moves after the resize")
	}
	if !a.fullVideo() {
		t.Fatal("the video is not full screen")
	}
	checkScreen(t, a)
}

// The video never goes out of the body, wherever its animation began.
func TestVideoAnimationStaysInTheBody(t *testing.T) {
	a := send(t, playingVideo(t), press("z"))
	for _, from := range fromOutside {
		for _, p := range []float64{0, 0.3, 0.7} {
			a.yt.anim = videoTransition{active: true, from: from, fromPic: from, start: time.Now(), p: p}
			box, pic := a.videoRect()
			insideBody(t, a, box, "video box")
			insideBody(t, a, pic, "video picture")
			checkScreen(t, a)
		}
	}
}
