package ui

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/youtube"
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

// With YouTube shown the lists on the left are its searches, the channels of
// the results and the videos played.
func TestYouTubeSideLists(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	screen := checkScreen(t, a)
	for _, want := range []string{"Searches", "Channels", "History", "Press / to search"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("left column lacks %q", want)
		}
	}
	if strings.Contains(screen, "Playlists") {
		t.Fatal("the lists of Apple Music are still shown")
	}

	videos := []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video", Channel: "Alpha", Verified: true},
		{ID: "bbbbbbbbbbb", Title: "Second video", Channel: "Beta"},
		{ID: "ccccccccccc", Title: "Third video", Channel: "Alpha", Verified: true},
	}
	search := func(a App, query string) App {
		a = send(t, a, press("/"))
		for _, r := range query {
			a = send(t, a, press(string(r)))
		}
		return send(t, a, press("enter"))
	}
	a = search(a, "lofi")
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "lofi", videos: videos})
	a = search(a, "jazz")
	a = search(a, "lofi") // again: first, once, and without asking YouTube
	if got := a.yt.history.Searches; !slices.Equal(got, []string{"lofi", "jazz"}) {
		t.Fatalf("searches = %q", got)
	}
	if a.yt.list.Len() != 3 {
		t.Fatal("a search made before in this run was not shown at once")
	}

	// Channels, by first appearance, filter the results as the cursor moves.
	a = send(t, a, press("2"))
	screen = checkScreen(t, a)
	for _, want := range []string{"All channels", "Alpha ✓", "Beta"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("channels lack %q", want)
		}
	}
	a = send(t, a, press("down"))
	if a.yt.list.Len() != 2 || strings.Contains(checkScreen(t, a), "Second video") {
		t.Fatal("selecting Alpha did not filter the results")
	}
	a = send(t, a, press("enter"), press("down"), press("enter"))
	if a.yt.pending == nil || a.yt.pending.ID != "ccccccccccc" || len(a.yt.queue) != 2 {
		t.Fatal("the filtered results are not the ones played")
	}

	// Played videos go first in the history, and enter plays them again.
	a.rememberVideo(videos[0])
	a.rememberVideo(videos[2])
	a.rememberVideo(videos[0])
	if h := a.yt.history.Videos; len(h) != 2 || h[0].ID != "aaaaaaaaaaa" || !h[0].Verified {
		t.Fatalf("history = %+v", h)
	}
	a = send(t, a, press("3"), press("down"), press("enter"))
	if a.yt.pending == nil || a.yt.pending.ID != "ccccccccccc" {
		t.Fatal("enter in the history did not play the video")
	}

	// The searches and the history come back in the next run.
	b := NewApp(140, 45, a.config, a.yt.history, nil, nil, false, false)
	b.yt.on = true
	if b.yt.sides[ytSearches].Len() != 2 || b.yt.sides[ytHistory].Len() != 2 {
		t.Fatal("the searches or the history were not restored")
	}
	b.Close()

	a = send(t, a, press("y"))
	if !strings.Contains(checkScreen(t, a), "Playlists") {
		t.Fatal("the lists of Apple Music did not come back")
	}
}

// The searches stop growing after a few rows, and scroll through the others.
func TestSearchesScroll(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	for i := range 12 {
		a.rememberSearch(fmt.Sprintf("search %d", i))
	}
	for _, focus := range []string{"4", "1"} {
		a = send(t, a, press(focus))
		if h := a.layout.sideH[ytSearches]; h != maxVisibleSearches+2 {
			t.Fatalf("focus %s: searches are %d rows high, want %d", focus, h, maxVisibleSearches+2)
		}
	}
	for range 8 {
		a = send(t, a, press("down"))
	}
	screen := checkScreen(t, a)
	if !strings.Contains(screen, "search 3") || strings.Contains(screen, "search 11") || !strings.Contains(screen, "9 of 12") {
		t.Fatalf("the searches did not scroll to the selection:\n%s", strings.Join(strings.Split(screen, "\n")[:9], "\n"))
	}
}

// f in the searches types a filter; the keys go to it, not to the shortcuts.
func TestFilterTheSearches(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	for _, q := range []string{"bad bunny", "lofi beats", "story of my life", "lofi jazz"} {
		a.rememberSearch(q)
	}
	a = send(t, a, press("1"))
	height := a.layout.sideH[ytSearches]
	typeText := func(a App, text string) App {
		for _, r := range text {
			if r == ' ' {
				a = send(t, a, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			} else {
				a = send(t, a, press(string(r)))
			}
		}
		return a
	}

	a = typeText(send(t, a, press("f")), "LOFI")
	screen := checkScreen(t, a)
	if a.yt.sides[ytSearches].Len() != 2 || !strings.Contains(screen, "/ LOFI▏") || strings.Contains(screen, "bad bunny") {
		t.Fatalf("the filter did not narrow the searches:\n%s", screen)
	}
	if a.layout.sideH[ytSearches] != height+1 {
		t.Fatalf("searches are %d rows high while filtering, want %d", a.layout.sideH[ytSearches], height+1)
	}
	a = typeText(a, "q")
	if a.popup != popupNone || !strings.Contains(checkScreen(t, a), "No match") {
		t.Fatal("q left the filter")
	}
	a = send(t, a, tea.KeyMsg{Type: tea.KeyBackspace}, press("down"), press("enter"))
	if a.yt.query != "lofi beats" || a.filteringSide() {
		t.Fatalf("enter searched %q, still typing: %v", a.yt.query, a.filteringSide())
	}

	// The filter stays until esc clears it in the searches.
	a = send(t, a, press("1"))
	if a.yt.sides[ytSearches].Len() != 2 {
		t.Fatal("the filter did not stay")
	}
	a = send(t, a, press("esc"))
	if a.yt.sides[ytSearches].Len() != 4 || a.layout.sideH[ytSearches] != height {
		t.Fatal("esc did not clear the filter")
	}

	// With nothing that matches, enter searches the filter on YouTube.
	a = send(t, typeText(send(t, a, press("f")), "new song"), press("enter"))
	if a.yt.query != "new song" || a.yt.history.Searches[0] != "new song" || a.yt.sides[ytSearches].Filtered() {
		t.Fatalf("query %q, searches %q", a.yt.query, a.yt.history.Searches)
	}
}

// A video played again starts from the cache, and one from the cache that
// fails before its first frame is resolved again.
func TestVideoStreamsAreKept(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	v := youtube.Video{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200}
	if msg := a.resolveVideo(v, 1); msg == nil {
		t.Fatal("no command")
	}
	stream := youtube.Stream{Video: "https://r1.googlevideo.com/videoplayback?expire=" + fmt.Sprint(time.Now().Add(6*time.Hour).Unix())}
	stats := models.VideoStats{Views: 42}
	a.yt.resolved.Put(v.ID, youtube.Resolved{Stream: stream, Stats: stats, Expires: stream.Expiry()}, time.Now())

	msg, ok := a.resolveVideo(v, 7)().(ytResolvedMsg)
	if !ok || !msg.cached || msg.seq != 7 || msg.stream != stream || msg.stats != stats {
		t.Fatalf("the kept stream was not used: %+v", msg)
	}

	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: []youtube.Video{v}}, press("enter"))
	a.yt.pending, a.yt.starting, a.yt.fromCache = nil, v.ID, true // as if it started from the cache
	a = send(t, a, ytEventMsg(youtube.Event{Kind: youtube.Failed, Err: errors.New("403 Forbidden")}))
	if _, kept := a.yt.resolved.Get(v.ID, v.Duration, time.Now()); kept || a.yt.pending == nil || a.notice != "" {
		t.Fatalf("not resolved again: kept %v, pending %v, notice %q", kept, a.yt.pending != nil, a.notice)
	}
	a = send(t, a, ytEventMsg(youtube.Event{Kind: youtube.Failed, Err: errors.New("403 Forbidden")}))
	if !strings.Contains(a.notice, "403") {
		t.Fatal("a fresh stream that fails was tried again instead of showing the error")
	}
}

// A video on the disk plays without asking YouTube, and one that fails is
// removed from it.
func TestVideosOnDisk(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := newTestApp(t)
	a.KeepVideos()
	if a.yt.store == nil {
		t.Fatal("no store")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cache, "mixtui", "videos")
	v := youtube.Video{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200}
	name := filepath.Join(dir, hex.EncodeToString([]byte(v.ID)))
	stream := youtube.Stream{Video: "https://v.example/sd?expire=1", Audio: "https://v.example/sound?expire=1"}
	data, _ := json.Marshal(youtube.Resolved{Stream: stream, Stats: models.VideoStats{Views: 42}})
	for ext, content := range map[string][]byte{".json": data, ".sd.mp4": {1}, ".sound.mp4": {1}} {
		if err := os.WriteFile(name+ext, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	msg, ok := a.resolveVideo(v, 7)().(ytResolvedMsg)
	if !ok || !msg.cached || msg.stream != stream || msg.stats.Views != 42 {
		t.Fatalf("the video on the disk was not used: %+v", msg)
	}
	a.yt.queue = []youtube.Video{v}
	a.renewVideo()
	if _, ok := a.keptVideo(v); ok {
		t.Fatal("a video that does not play is still on the disk")
	}

	none := 0
	a.config.VideoCacheMB = &none
	a.yt.store = nil
	a.KeepVideos()
	if _, err := os.Stat(dir); a.yt.store != nil || !os.IsNotExist(err) {
		t.Fatal("0 did not turn it off")
	}
}

// o goes through the qualities of the videos, then back to the automatic one,
// in YouTube only.
func TestVideoQualityCycles(t *testing.T) {
	a := newTestApp(t)
	a = send(t, a, press("o"))
	if a.config.VideoQuality != "" {
		t.Fatalf("o outside YouTube selected %q", a.config.VideoQuality)
	}

	a = send(t, a, press("y"))
	for _, want := range []string{"360p", "540p", "720p", "1080p", ""} {
		a = send(t, a, press("o"))
		if a.config.VideoQuality != want {
			t.Fatalf("o selected %q, want %q", a.config.VideoQuality, want)
		}
		label := want
		if want == "" {
			label = "(auto)"
		}
		if !strings.Contains(a.notice, "Video quality: ") || !strings.Contains(a.notice, label) {
			t.Fatalf("notice %q after selecting %q", a.notice, want)
		}
	}
	if q, auto := a.videoQuality(); !auto || q != 360 {
		t.Fatalf("automatic quality without a cell size: %v, %v", q, auto)
	}
}

func TestUnknownVideoQualityIsAutomatic(t *testing.T) {
	a := NewApp(0, 0, config.Config{VideoQuality: "4k"}, config.History{}, nil, nil, false, false)
	defer a.Close()
	if a.config.VideoQuality != "" {
		t.Fatalf("quality %q kept", a.config.VideoQuality)
	}
}

// The automatic quality goes up to 1080p in full screen only, once the video
// has grown, and only when the terminal reads the frames from files.
func TestAutomaticFullHD(t *testing.T) {
	for _, files := range []bool{true, false} {
		a := send(t, filledApp(t), press("y"))
		a.yt.video = artwork.NewVideo(files)
		t.Cleanup(a.yt.video.Close)
		a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: []youtube.Video{{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200}}})
		a = send(t, a, press("enter"))
		if q := a.highestAutoQuality(); q != youtube.HD {
			t.Fatalf("files %v: up to %v in the panel", files, q)
		}
		a = send(t, a, press("z"))
		if q := a.highestAutoQuality(); !a.yt.anim.active || q != youtube.HD {
			t.Fatalf("files %v: up to %v while growing", files, q)
		}
		a = finishVideoAnim(t, a)
		want := youtube.HD
		if files {
			want = youtube.FullHD
		}
		if q := a.highestAutoQuality(); !a.fullVideo() || q != want {
			t.Fatalf("files %v: up to %v in full screen, want %v", files, q, want)
		}
	}
}

// z shows the video over the whole body while one is loaded, keeping 16:9,
// and z or esc goes back. The panels come back when the video stops.
func TestFullVideo(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	a.cellRatio = 2
	a = send(t, a, press("z"))
	if a.yt.full || a.notice != "Play a video first" {
		t.Fatalf("z without a video: full %v, notice %q", a.yt.full, a.notice)
	}

	a = send(t, a, press("/"), press("l"), press("o"), press("f"), press("i"), press("enter"))
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "lofi", videos: []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video", Channel: "Chan", Duration: 200},
	}})
	a = send(t, a, press("enter"))
	panelBox, _ := a.videoTarget()
	a = send(t, a, press("z"))
	if !a.fullVideo() || !a.yt.anim.active {
		t.Fatal("z did not start growing the video")
	}

	// Halfway, the box is between the panel and the body, and the picture
	// in it keeps 16:9.
	a.yt.anim.start = time.Now().Add(-visAnimDuration / 2)
	a = send(t, a, videoAnimMsg(time.Now()))
	box, pic := a.videoRect()
	if box.w <= panelBox.w || box.w >= a.width || box.h <= panelBox.h || box.h >= a.layout.bodyH {
		t.Fatalf("box halfway %+v, from %+v to %dx%d", box, panelBox, a.width, a.layout.bodyH)
	}
	if pic.x < box.x || pic.y < box.y || pic.x+pic.w > box.x+box.w || pic.y+pic.h > box.y+box.h {
		t.Fatalf("picture %+v out of the box %+v", pic, box)
	}
	if aspect := float64(pic.w) / (float64(pic.h) * a.cellRatio); math.Abs(aspect-16.0/9) > 0.15 {
		t.Fatalf("picture halfway %dx%d cells is %.2f:1", pic.w, pic.h, aspect)
	}
	checkScreen(t, a)
	a = finishVideoAnim(t, a)
	screen := checkScreen(t, a)
	if strings.Contains(screen, "Searches") || strings.Contains(screen, "Up Next") || !strings.Contains(screen, "Contacting YouTube") {
		t.Fatalf("full screen video shows the panels:\n%s", screen)
	}
	panelH, cols, rows := a.videoArea()
	if panelH != a.layout.bodyH || cols > a.width || rows > a.layout.bodyH {
		t.Fatalf("picture of %dx%d in a body of %dx%d", cols, rows, a.width, a.layout.bodyH)
	}
	if aspect := float64(cols) / (float64(rows) * a.cellRatio); math.Abs(aspect-16.0/9) > 0.1 {
		t.Fatalf("%dx%d cells is %.2f:1", cols, rows, aspect)
	}

	for _, back := range []string{"esc", "z"} {
		a = finishVideoAnim(t, send(t, a, press(back)))
		if a.fullVideo() || !strings.Contains(checkScreen(t, a), "Searches") {
			t.Fatalf("%s did not bring the panels back", back)
		}
		if box, _ := a.videoRect(); box != panelBox {
			t.Fatalf("%s took the video to %+v, not back to its panel %+v", back, box, panelBox)
		}
		a = finishVideoAnim(t, send(t, a, press("z")))
	}

	// Turned around halfway, it shrinks back from where it was.
	a = send(t, a, press("z"))
	a.yt.anim.start = time.Now().Add(-visAnimDuration / 2)
	a = send(t, a, videoAnimMsg(time.Now()))
	halfway, _ := a.videoRect()
	a = send(t, a, press("z"))
	if !a.fullVideo() || a.yt.anim.from != halfway {
		t.Fatalf("turned around from %+v, was at %+v", a.yt.anim.from, halfway)
	}
	a = finishVideoAnim(t, a)

	a = send(t, a, press("x"))
	if a.yt.full || !strings.Contains(checkScreen(t, a), "Searches") {
		t.Fatal("the video stopped, and the body stayed full screen")
	}
}

// The full screen has no panel to show the quality in: the player bar does, in
// any size of window, and only then.
func TestFullVideoShowsItsQuality(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "q", videos: []youtube.Video{{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200}}})
	a = send(t, a, press("enter"))
	a = finishVideoAnim(t, send(t, a, press("z")))
	// As if the player had the video.
	a.yt.pending = nil
	a.yt.status = youtube.Status{Video: a.yt.queue[0], State: youtube.Playing, Quality: 1080}
	if !strings.Contains(checkScreen(t, a), "Playing · 1080p (auto)") {
		t.Fatal("the player bar does not show the quality")
	}
	a.yt.status.Quality = 720 // the cached bar is drawn again
	a.config.VideoQuality = "1080p"
	if screen := checkScreen(t, a); !strings.Contains(screen, "Playing · 720p─") || strings.Contains(screen, "(auto)") {
		t.Fatalf("the player bar does not show the quality it plays at:\n%s", screen)
	}
	a.width, a.height = minWidth, minHeight
	a.relayout()
	if !strings.Contains(checkScreen(t, a), "Playing · 720p") {
		t.Fatal("no quality in the smallest window")
	}
	a.yt.full = false
	a.relayout()
	if strings.Contains(checkScreen(t, a), "Playing · 720p") {
		t.Fatal("the player bar shows the quality next to the panel")
	}
}

// finishVideoAnim ends the transition of the video, as its last step does.
func finishVideoAnim(t *testing.T, a App) App {
	t.Helper()
	if !a.yt.anim.active {
		t.Fatal("the video is not moving")
	}
	a.yt.anim.start = time.Now().Add(-time.Second)
	a = send(t, a, videoAnimMsg(time.Now()))
	if a.yt.anim.active {
		t.Fatal("the transition did not end")
	}
	return a
}

// r, or a click on the repeat mode of the player bar, repeats the video.
func TestRepeatVideo(t *testing.T) {
	a := send(t, filledApp(t), press("y"))
	a = send(t, a, ytSearchMsg{seq: a.yt.searchSeq, query: "lofi", videos: []youtube.Video{
		{ID: "aaaaaaaaaaa", Title: "First video", Duration: 200},
	}}, press("enter"))
	if a = send(t, a, press("r")); a.displayedNowPlaying().RepeatMode != models.RepeatOne || !strings.Contains(a.View(), "↺ one") {
		t.Fatal("r does not repeat the video")
	}
	if !strings.Contains(ansi.Strip(a.View()), " · On repeat") {
		t.Fatal("the state does not say that the video is on repeat")
	}
	button := func() (x, y int) {
		y = a.layout.bodyH
		before, _, ok := strings.Cut(ansi.Strip(strings.Split(a.View(), "\n")[y]), "↺")
		if !ok {
			t.Fatal("no repeat mode in the player bar")
		}
		return ansi.StringWidth(before), y
	}
	x, y := button()
	a = send(t, a, mouse(x-3, y, tea.MouseActionPress), mouse(x, y+1, tea.MouseActionPress), mouse(x, y+1, tea.MouseActionRelease))
	if !a.yt.player.Status().Loop {
		t.Fatal("a click next to the button changed it")
	}
	for _, dx := range []int{0, 4} { // the icon and the end of its value
		was := a.yt.player.Status().Loop
		if a = send(t, a, mouse(x+dx, y, tea.MouseActionPress)); a.yt.player.Status().Loop == was {
			t.Fatalf("a click %d cells into the button does nothing", dx)
		}
	}
	if a = send(t, a, press("r")); a.yt.player.Status().Loop {
		t.Fatal("r does not turn it off")
	}
	if strings.Contains(ansi.Strip(a.View()), "On repeat") {
		t.Fatal("still says that it is on repeat")
	}
}

// Going through the channels before any search keeps the hint of the list.
func TestEmptyYouTubeSaysHowToSearch(t *testing.T) {
	a := send(t, filledApp(t), press("y"), press("2"), press("1"))
	a.showResults()
	if !strings.Contains(ansi.Strip(a.View()), "Press / to search YouTube") {
		t.Fatal("the empty list says nothing")
	}
}
