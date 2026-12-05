package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/applemusictui/internal/models"
	"github.com/sebasreateguib/applemusictui/internal/youtube"
)

// checkScreen fails when the screen is not exactly width x height cells.
func checkScreen(t *testing.T, a App) string {
	t.Helper()
	view := a.View()
	lines := strings.Split(view, "\n")
	if len(lines) != a.height {
		t.Fatalf("%d lines, want %d", len(lines), a.height)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != a.width {
			t.Fatalf("line %d is %d cells wide, want %d: %q", i, w, a.width, ansi.Strip(l))
		}
	}
	return ansi.Strip(view)
}

func TestYouTubeSearchAndPlay(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	if !a.yt.on || a.focus != panelTracks {
		t.Fatal("y did not show YouTube")
	}
	screen := checkScreen(t, a)
	for _, want := range []string{"Video", "YouTube", "Press / to search YouTube"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("YouTube screen lacks %q", want)
		}
	}
	if strings.Contains(screen, "Tracks") {
		t.Fatal("the tracks are still shown")
	}

	a = send(t, a, press("/"))
	if !strings.Contains(checkScreen(t, a), "Search YouTube") {
		t.Fatal("the search popup does not say it searches YouTube")
	}
	a = send(t, a, press("l"), press("o"), press("f"), press("i"), press("enter"))
	if a.popup != popupNone || a.yt.query != "lofi" {
		t.Fatalf("search not started: popup %v, query %q", a.popup, a.yt.query)
	}

	videos := []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video", Channel: "Chan", Duration: 200},
		{ID: "bbbbbbbbbbb", Title: "Second video", Channel: "Chan", Duration: 100},
	}
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq - 1, query: "old", videos: videos[:1]})
	if a.yt.list.Len() != 0 {
		t.Fatal("an outdated search was shown")
	}
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "lofi", videos: videos})
	if screen := checkScreen(t, a); !strings.Contains(screen, "Second video") {
		t.Fatal("results are not shown")
	}

	// The stream is resolved in a command, which send does not run.
	a = send(t, a, press("down"), press("enter"))
	if !a.ytActive() || a.yt.index != 1 {
		t.Fatalf("enter did not start the second video: active %v, index %d", a.ytActive(), a.yt.index)
	}
	screen = checkScreen(t, a)
	if !strings.Contains(screen, "Loading") || !strings.Contains(screen, "Second video") {
		t.Fatal("the player does not show the video loading")
	}

	a = send(t, a, press("x"))
	if a.ytActive() {
		t.Fatal("x did not stop the video")
	}
	if a = send(t, a, ytResolvedMsg{seq: a.yt.resolveSeq - 1, video: videos[1]}); a.ytActive() {
		t.Fatal("a stream resolved after stopping started the video")
	}

	a = send(t, a, press("y"))
	if a.yt.on || !strings.Contains(checkScreen(t, a), "Tracks") {
		t.Fatal("y did not go back to Apple Music")
	}
}

func TestVideoKeepsItsAspect(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	for _, ratio := range []float64{2, 2.2} {
		a.cellRatio = ratio
		panelH, cols, rows := a.videoArea()
		if rows < minVideoRows || panelH != rows+4 {
			t.Fatalf("ratio %v: panel %d, rows %d", ratio, panelH, rows)
		}
		if cols > a.layout.mainW-6 {
			t.Fatalf("ratio %v: %d columns in a %d wide panel", ratio, cols, a.layout.mainW)
		}
		aspect := float64(cols) / (float64(rows) * ratio)
		if math.Abs(aspect-16.0/9) > 0.1 {
			t.Fatalf("ratio %v: %dx%d cells is %.2f:1", ratio, cols, rows, aspect)
		}
		if float64(panelH) > float64(a.layout.bodyH)*maxVideoShare {
			t.Fatalf("ratio %v: video takes %d of %d rows", ratio, panelH, a.layout.bodyH)
		}
	}
}

func TestVideoThumbnailIsTheArtwork(t *testing.T) {
	dir := t.TempDir()
	file := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}

	a := send(t, filledApp(t), press("y"))
	videos := []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video"},
		{ID: "bbbbbbbbbbb", Title: "Second video"},
	}
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: videos}, press("enter"))

	late := file("late.jpg")
	if a = send(t, a, ytThumbMsg{id: "bbbbbbbbbbb", path: late}); exists(late) || a.displayedNowPlaying().ArtworkPath != "" {
		t.Fatal("the thumbnail of another video was kept")
	}
	first := file("first.jpg")
	if a = send(t, a, ytThumbMsg{id: "aaaaaaaaaaa", path: first}); a.displayedNowPlaying().ArtworkPath != first {
		t.Fatal("the thumbnail is not the artwork while the video loads")
	}

	a = send(t, a, press("n"))
	if a.displayedNowPlaying().ArtworkPath != "" {
		t.Fatal("the next video shows the thumbnail of the previous one")
	}
	second := file("second.jpg")
	a = send(t, a, ytThumbMsg{id: "bbbbbbbbbbb", path: second})
	if a.displayedNowPlaying().ArtworkPath != second || exists(first) {
		t.Fatal("the thumbnail was not replaced, or the old file was kept")
	}

	a = send(t, a, press("x"))
	if a.displayedNowPlaying().ArtworkPath == second {
		t.Fatal("Apple Music shows the thumbnail after the video stopped")
	}
	a.Close()
	if exists(second) {
		t.Fatal("Close left the thumbnail")
	}
}

// While a video is loaded Up Next lists the videos, and enter there plays one.
func TestUpNextShowsTheVideos(t *testing.T) {
	appleNext := "日本語の曲 🎵 8"
	a := send(t, filledApp(t), press("y"))
	videos := []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video", Channel: "Chan"},
		{ID: "bbbbbbbbbbb", Title: "Second video", Channel: "Chan"},
		{ID: "ccccccccccc", Title: "Third video", Channel: "Chan"},
	}
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: videos})
	if !strings.Contains(checkScreen(t, a), appleNext) {
		t.Fatal("Up Next lost the queue of Apple Music before a video started")
	}

	a = send(t, a, press("down"), press("enter"))
	screen := checkScreen(t, a)
	upNext := screen[strings.Index(screen, "Up Next"):]
	if strings.Contains(upNext, appleNext) || !strings.Contains(upNext, "▶ Second video") || !strings.Contains(upNext, "Third video") {
		t.Fatalf("Up Next does not show the videos:\n%s", upNext)
	}

	a = send(t, a, press("5"), press("down"), press("enter"))
	if !a.ytActive() || a.yt.index != 2 || a.yt.pending == nil || a.yt.pending.ID != "ccccccccccc" {
		t.Fatalf("enter in Up Next did not play the third video: index %d", a.yt.index)
	}

	a = send(t, a, press("x"))
	if !strings.Contains(checkScreen(t, a), appleNext) {
		t.Fatal("the queue of Apple Music did not come back after the video stopped")
	}
}

// The results have a column of views, aligned right, and a check mark after
// verified channels.
func TestResultsShowViewsAndVerified(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	videos := []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "Story of My Life", Channel: "One Direction", Duration: 248, Verified: true,
			Stats: models.VideoStats{Views: 1086508709}},
		{ID: "bbbbbbbbbbb", Title: "A cover", Channel: "Someone", Duration: 246, Stats: models.VideoStats{Views: 76543}},
	}
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: videos})
	lines := strings.Split(checkScreen(t, a), "\n")
	row := func(text string) string {
		for _, l := range lines {
			if strings.Contains(l, text) {
				return l
			}
		}
		t.Fatalf("no line with %q", text)
		return ""
	}
	header, first, second := row("Views"), row("Story of My Life"), row("A cover")
	if !strings.Contains(first, "One Direction ✓") || strings.Contains(second, "✓") {
		t.Fatalf("check marks wrong:\n%s\n%s", first, second)
	}
	end := func(l, s string) int { return ansi.StringWidth(l[:strings.Index(l, s)+len(s)]) }
	if e := end(header, "Views"); end(first, "1B") != e || end(second, "76.5K") != e {
		t.Fatalf("views not aligned right:\n%s\n%s\n%s", header, first, second)
	}
}
