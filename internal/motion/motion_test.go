package motion

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestKey(t *testing.T) {
	same := Key("Playboi Carti", "MUSIC")
	if same == "" || Key("Playboi Carti & The Weeknd", "Music") != same {
		t.Error("the songs of an album have different keys")
	}
	if Key("The Weeknd", "After Hours") == Key("The Weeknd", "After Hours (Deluxe)") {
		t.Error("two editions have the same key")
	}
	if Key("", "x") != "" || Key("x", "") != "" || Key("=", "?") != "" {
		t.Error("a key without artist or album")
	}
	if !sameArtist("Tyler, The Creator", "Tyler, The Creator & Kali Uchis") || sameArtist("SZA", "Szabo") || sameArtist("", "SZA") {
		t.Error("sameArtist")
	}
}

const masterList = `#EXTM3U
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=1,BANDWIDTH=300000,CODECS="avc1.64001f",RESOLUTION=360x360
small.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=100000,CODECS="hvc1.2",RESOLUTION=486x486
hevc.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=1700000,CODECS="avc1.64001f",RESOLUTION=486x486
heavy.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=1200000,CODECS="avc1.64001f",RESOLUTION=486x486
right.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=9000000,CODECS="avc1.640020",RESOLUTION=1080x1080
large.m3u8
`

func TestPickVariant(t *testing.T) {
	const master = "https://mvod.itunes.apple.com/a/b/master.m3u8"
	if got, err := pickVariant(master, []byte(masterList)); err != nil || got != "https://mvod.itunes.apple.com/a/b/right.m3u8" {
		t.Errorf("%q, %v", got, err)
	}
	small := strings.Join(strings.SplitN(masterList, "\n", 4)[:3], "\n")
	if got, err := pickVariant(master, []byte(small)); err != nil || !strings.HasSuffix(got, "small.m3u8") {
		t.Errorf("only a small one: %q, %v", got, err)
	}
	if _, err := pickVariant(master, []byte("#EXTM3U\n")); err == nil {
		t.Error("no error without streams")
	}
	if _, err := pickVariant(master, []byte(strings.ReplaceAll(small, "small.m3u8", "https://example.com/x.m3u8"))); err == nil {
		t.Error("accepts another host")
	}
}

func page(video string) string {
	art := `"videoArtwork":null`
	if video != "" {
		art = fmt.Sprintf(`"videoArtwork":{"dictionary":{"motionDetailSquare":{"video":%q}}}`, video)
	}
	return `<html><script type="application/json" id="serialized-server-data">{"data":[{"data":{"sections":[{"items":[{` + art + `}]}]}}]}</script></html>`
}

func TestCoverIn(t *testing.T) {
	if _, err := coverIn([]byte(page(""))); !errors.Is(err, ErrNone) {
		t.Errorf("without video: %v", err)
	}
	for name, p := range map[string]string{
		"no data": "<html></html>", "not JSON": `<script id="serialized-server-data">{</script>`,
		"empty": `<script id="serialized-server-data">{"data":[]}</script>`,
		"host":  page("https://example.com/a.m3u8"), "file": page("file:///etc/passwd"), "http": page("http://a.apple.com/a"),
		"similar": page("https://notapple.com/a"),
	} {
		if _, err := coverIn([]byte(p)); err == nil || errors.Is(err, ErrNone) {
			t.Errorf("%s: %v", name, err) // it would be remembered as an album without cover
		}
	}
}

// fakeApple serves two editions, the second one with a cover, and puts an ffmpeg
// that writes the address it gets.
func fakeApple(t *testing.T) (requests *atomic.Int32) {
	t.Helper()
	requests = new(atomic.Int32)
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/search":
			q := r.URL.Query()
			switch term := q.Get("term"); {
			case strings.Contains(term, "Broken"):
				http.Error(w, "no", http.StatusServiceUnavailable)
			case q.Get("entity") == "musicArtist":
				fmt.Fprint(w, `{"results":[{"artistId":8,"artistName":"The Weeknd Tribute"},{"artistId":9,"artistName":"The Weeknd"}]}`)
			case strings.HasSuffix(term, "Blinding Lights"):
				fmt.Fprint(w, `{"results":[
					{"collectionId":1,"collectionName":"After Hours (Remixes)","artistName":"The Weeknd"},
					{"collectionId":2,"collectionName":"After Hours","artistName":"Somebody Else"},
					{"collectionId":3,"collectionName":"After Hours","artistName":"The Weeknd"},
					{"collectionId":3,"collectionName":"After Hours","artistName":"The Weeknd"},
					{"collectionId":4,"collectionName":"After Hours","artistName":"The Weeknd & Somebody"}]}`)
			default: // it misses the song
				fmt.Fprint(w, `{"results":[]}`)
			}
		case "/lookup":
			if id := r.URL.Query().Get("id"); id != "9" {
				t.Errorf("albums of %s", id)
			}
			fmt.Fprint(w, `{"results":[{"artistId":9,"artistName":"The Weeknd"},
				{"collectionId":4,"collectionName":"Trilogy","artistName":"The Weeknd"},
				{"collectionId":3,"collectionName":"Still","artistName":"The Weeknd"}]}`)
		case "/album/3":
			fmt.Fprint(w, page(""))
		case "/album/4":
			fmt.Fprint(w, page(srv.URL+"/video/master.m3u8"))
		case "/video/master.m3u8":
			fmt.Fprint(w, masterList)
		default:
			t.Errorf("asked for %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s, a, h, c := directoryURL, albumURL, videoHost, client
	t.Cleanup(func() { directoryURL, albumURL, videoHost, client = s, a, h, c })
	directoryURL, albumURL, videoHost, client = srv.URL+"/", srv.URL+"/album/", "127.0.0.1", srv.Client()

	bin := t.TempDir()
	script := "#!/bin/sh\nwhile [ $# -gt 1 ]; do [ \"$1\" = -i ] && in=$2; shift; done\nprintf %s \"$in\" > \"${1#file:}\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	return requests
}

func TestFetchKeepsWhatItFinds(t *testing.T) {
	requests := fakeApple(t)
	ctx := context.Background()
	song := Song{"The Weeknd", "Blinding Lights (Official Audio)", "After Hours"}
	path, err := Fetch(ctx, song)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.HasSuffix(string(data), "/video/right.m3u8") {
		t.Errorf("downloaded %q", data)
	}
	before := requests.Load()
	if again, err := Fetch(ctx, Song{"The Weeknd & Somebody", "Faith", "After Hours"}); err != nil || again != path || requests.Load() != before {
		t.Errorf("not kept: %q, %v, %d requests", again, err, requests.Load()-before)
	}

	if p, err := Fetch(ctx, Song{"The Weeknd", "Wicked Games", "Trilogy"}); err != nil || p == path {
		t.Errorf("among the albums of the artist: %q, %v", p, err)
	}

	// Found by its name, without a cover: it is not asked again.
	still := Song{"The Weeknd", "Faith", "Still"}
	if _, err := Fetch(ctx, still); !errors.Is(err, ErrNone) || errors.Is(err, errNoAlbum) {
		t.Errorf("album without cover: %v", err)
	}
	before = requests.Load()
	if _, err := Fetch(ctx, still); !errors.Is(err, ErrNone) || requests.Load() != before {
		t.Errorf("asked again: %v", err)
	}

	// Not found: the next song may find it.
	for range 2 {
		before = requests.Load()
		if _, err := Fetch(ctx, Song{"The Weeknd", "Faith", "Another One"}); !errors.Is(err, ErrNone) || requests.Load() == before {
			t.Errorf("unknown album: %v", err)
		}
	}

	// A failure is not an answer.
	for range 2 {
		before = requests.Load()
		if _, err := Fetch(ctx, Song{"The Weeknd", "Broken", "Broken"}); err == nil || errors.Is(err, ErrNone) || requests.Load() == before {
			t.Errorf("a failure was kept: %v", err)
		}
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"old.mp4", "mid.mp4", "new.mp4", "x.none"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, 100), 0o644); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(time.Duration(i-10) * time.Hour)
		_ = os.Chtimes(p, when, when)
	}
	prune(dir, 250)
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 3 || strings.Contains(strings.Join(left, " "), "old.mp4") {
		t.Errorf("left %v", left)
	}
}

func TestPlayer(t *testing.T) {
	if Check() != nil {
		t.Skip("no ffmpeg")
	}
	path := filepath.Join(t.TempDir(), "cover.mp4")
	// Shorter than the test: it has to start over.
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=64x64:rate=30", "-t", "0.3", "-pix_fmt", "yuv420p", path).CombinedOutput(); err != nil {
		t.Skipf("no test video: %v: %s", err, out)
	}
	var frames atomic.Int32
	p := NewPlayer(func(pix []byte, w, h int) {
		if w != 32 || h != 32 || len(pix) != 32*32*3 {
			t.Errorf("frame of %dx%d, %d bytes", w, h, len(pix))
		}
		frames.Add(1)
	})
	wait := func(what string) Event {
		t.Helper()
		select {
		case e := <-p.Events():
			return e
		case <-time.After(20 * time.Second):
			t.Fatal("no event: " + what)
			return Event{}
		}
	}
	reach := func(n int32) bool {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if frames.Load() >= n {
				return true
			}
		}
		return false
	}

	if err := p.Play(path, 32); err != nil {
		t.Fatal(err)
	}
	p.SetPaused(true) // the first frames come anyway
	if e := wait("ready"); e.Err != nil || e.Path != path {
		t.Fatalf("%+v", e)
	}
	still := frames.Load()
	time.Sleep(200 * time.Millisecond)
	if n := frames.Load(); n != still {
		t.Errorf("%d frames while paused", n-still)
	}
	p.SetPaused(false)
	if !reach(still + 25) {
		t.Fatal("it does not repeat")
	}
	p.SetPaused(true)
	p.Stop() // also while paused
	stopped := frames.Load()
	time.Sleep(100 * time.Millisecond)
	if frames.Load() != stopped {
		t.Error("a frame after Stop")
	}
	p.Stop()

	if err := os.WriteFile(path, []byte("not a video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.Play(path, 32); err != nil {
		t.Fatal(err)
	}
	if e := wait("failure"); e.Err == nil {
		t.Error("no error for a broken file")
	}
	p.Stop()
}
