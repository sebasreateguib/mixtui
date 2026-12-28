package youtube

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sebasreateguib/mixtui/internal/models"
)

const testID = "iAzFA9-1tuw"

// fakeYouTube serves files in pieces, as YouTube does.
type fakeYouTube struct {
	*httptest.Server
	files  map[string][]byte
	status atomic.Int32 // answered instead of the files, unless 0
	hold   atomic.Int64 // no byte from this one on is sent, unless 0
	asked  atomic.Int32
}

func newFakeYouTube(t *testing.T, files map[string][]byte) *fakeYouTube {
	y := &fakeYouTube{files: files}
	y.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		y.asked.Add(1)
		if code := y.status.Load(); code != 0 {
			w.WriteHeader(int(code))
			return
		}
		var from int64
		_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
		if hold := y.hold.Load(); hold != 0 && from < hold && !r.URL.Query().Has("whole") {
			// The rest of this request never comes.
			data := y.files[r.URL.Path[1:]]
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(data)-1, len(data)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(data[from:hold])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(y.files[r.URL.Path[1:]]))
	}))
	t.Cleanup(y.CloseClientConnections)
	return y
}

func (y *fakeYouTube) url(name string) string {
	return fmt.Sprintf("%s/%s?clen=%d", y.URL, name, len(y.files[name]))
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	src := rand.New(rand.NewPCG(1, uint64(n)))
	for i := range b {
		b[i] = byte(src.Uint32())
	}
	return b
}

func testStore(t *testing.T, limit int64) *Store {
	t.Helper()
	s, err := newStore(filepath.Join(t.TempDir(), "videos"), limit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.leave)
	return s
}

func get(t *testing.T, url string, from int) (int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func names(t *testing.T, s *Store) []string {
	t.Helper()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// A video is saved while it plays, and then plays without YouTube.
func TestStoreKeepsWhatPlays(t *testing.T) {
	y := newFakeYouTube(t, map[string][]byte{"sd": randomBytes(12<<20 + 7), "hd": randomBytes(3 << 20), "sound": randomBytes(100)})
	defer y.Close()
	s := testStore(t, 100<<20)
	v := Video{ID: testID, Stats: models.VideoStats{Views: 42}}
	st := Stream{Video: y.url("sd"), Audio: y.url("sound"), FullHD: y.url("hd")}

	out := s.open(v, st, 720)
	if !strings.HasPrefix(out.Video, "http://127.0.0.1:") || out.FullHD != "" {
		t.Fatalf("not played from the store: %+v", out)
	}
	for _, from := range []int{0, 9_000_001, 12<<20 + 6} {
		if code, body := get(t, out.Video, from); code != http.StatusPartialContent || !bytes.Equal(body, y.files["sd"][from:]) {
			t.Fatalf("from %d: status %d, %d bytes", from, code, len(body))
		}
	}
	if _, body := get(t, out.Audio, 0); !bytes.Equal(body, y.files["sound"]) {
		t.Fatal("the sound is not the one of the stream")
	}
	eventually(t, "not kept", func() bool { _, ok := s.Kept(testID, 720); return ok })
	if _, ok := s.Kept(testID, 1080); ok {
		t.Fatal("kept at 1080p, which was not played")
	}

	// The other picture takes its place, and does for both qualities.
	s.open(v, st, 1080)
	eventually(t, "1080p not kept", func() bool { _, ok := s.Kept(testID, 1080); return ok })
	eventually(t, "both pictures are kept", func() bool { return s.size(testID, kindSD) == 0 })
	s.leave()

	y.Close()
	r, ok := s.Kept(testID, 720)
	if !ok || r.Stats.Views != 42 || r.Stream != st {
		t.Fatalf("kept %v: %+v", ok, r)
	}
	out = s.open(v, r.Stream, 720)
	if _, body := get(t, out.Video, 1000); !bytes.Equal(body, y.files["hd"][1000:]) {
		t.Fatal("the video does not play without YouTube")
	}
	s.Forget(testID)
	if left := names(t, s); len(left) != 0 {
		t.Fatalf("left after Forget: %v", left)
	}
}

// A part that is waited for comes before the rest.
func TestDownloadGoesWhereItIsNeeded(t *testing.T) {
	y := newFakeYouTube(t, map[string][]byte{"sd": randomBytes(40 << 20)})
	defer y.Close()
	const from = 30 << 20
	s := testStore(t, 100<<20)
	out := s.open(Video{ID: testID}, Stream{Video: y.url("sd")}, 720)
	if out.Audio != out.Video {
		t.Fatalf("a combined stream is saved once: %+v", out)
	}
	d := s.files[kindSD]
	if err := d.wait(context.Background(), from); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	left := d.left
	d.mu.Unlock()
	if left == 0 {
		t.Skip("the whole file came at once")
	}
	if _, body := get(t, out.Video, from); !bytes.Equal(body, y.files["sd"][from:]) {
		t.Fatal("wrong bytes after moving")
	}
	eventually(t, "the part skipped was not downloaded", d.complete)
	if got, _ := os.ReadFile(d.f.Name()); got != nil && !bytes.Equal(got, y.files["sd"]) {
		t.Fatal("the file is wrong")
	}
}

// A video left halfway is not kept, and neither are the ones that are too
// large, live or not a file.
func TestStoreDoesNotKeep(t *testing.T) {
	y := newFakeYouTube(t, map[string][]byte{"sd": randomBytes(5 << 20)})
	defer y.Close()
	y.hold.Store(1 << 20)
	s := testStore(t, 100<<20)
	st := Stream{Video: y.url("sd")}
	s.open(Video{ID: testID}, st, 720)
	d := s.files[kindSD]
	if err := d.wait(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	s.leave()
	if left := names(t, s); len(left) != 0 {
		t.Fatalf("left halfway: %v", left)
	}

	// The sound, which arrives first, goes with the picture.
	y.files["sound"] = randomBytes(100)
	s.open(Video{ID: testID}, Stream{Video: y.url("sd"), Audio: y.url("sound") + "&whole"}, 720)
	eventually(t, "the sound did not arrive", func() bool { return s.size(testID, kindSound) > 0 })
	s.leave()
	if left := names(t, s); len(left) != 0 {
		t.Fatalf("left halfway with the sound: %v", left)
	}

	for name, c := range map[string]struct {
		v  Video
		st Stream
	}{
		"large":    {Video{ID: testID}, Stream{Video: fmt.Sprintf("%s/sd?clen=%d", y.URL, maxVideoBytes+1)}},
		"live":     {Video{ID: testID, Live: true}, st},
		"playlist": {Video{ID: testID}, Stream{Video: y.URL + "/index.m3u8"}},
	} {
		if out := s.open(c.v, c.st, 720); out != c.st {
			t.Errorf("%s: saved as %+v", name, out)
		}
	}
	var none *Store
	if out := none.open(Video{ID: testID}, st, 720); out != st {
		t.Error("a nil store changed the stream")
	}
	none.leave()
	none.Forget(testID)
	if _, ok := none.Kept(testID, 720); ok {
		t.Error("a nil store kept a video")
	}
}

// What YouTube refuses gets to the player, which may try again.
func TestStorePassesRefusals(t *testing.T) {
	y := newFakeYouTube(t, map[string][]byte{"sd": randomBytes(1000)})
	defer y.Close()
	y.status.Store(http.StatusForbidden)
	s := testStore(t, 100<<20)
	out := s.open(Video{ID: testID}, Stream{Video: y.url("sd")}, 720)
	if code, _ := get(t, out.Video, 0); code != http.StatusForbidden {
		t.Fatalf("status %d", code)
	}
	asked := y.asked.Load()
	time.Sleep(100 * time.Millisecond)
	if n := y.asked.Load(); n > asked+1 {
		t.Fatalf("asked %d more times with nobody waiting", n-asked)
	}
	y.status.Store(0)
	if _, body := get(t, out.Video, 0); !bytes.Equal(body, y.files["sd"]) {
		t.Fatal("it does not play once YouTube lets it")
	}
}

// When a file cannot be saved, it plays from its URL.
func TestStoreFallsBackToTheURL(t *testing.T) {
	y := newFakeYouTube(t, map[string][]byte{"sd": randomBytes(1 << 20)})
	defer y.Close()
	s := testStore(t, 100<<20)
	y.status.Store(http.StatusForbidden) // nothing is saved yet
	out := s.open(Video{ID: testID}, Stream{Video: y.url("sd")}, 720)
	get(t, out.Video, 0)
	_ = s.files[kindSD].f.Close() // as a full disk
	y.status.Store(0)
	if _, body := get(t, out.Video, 5); !bytes.Equal(body, y.files["sd"][5:]) {
		t.Fatal("not played from the URL")
	}
}

func TestPruneRemovesTheOldest(t *testing.T) {
	s := testStore(t, 1000)
	now := time.Now()
	add := func(id string, age time.Duration) {
		for _, kind := range []string{kindSD, kindSound} {
			if err := os.WriteFile(s.path(id, kind), make([]byte, 200), 0o600); err != nil {
				t.Fatal(err)
			}
			_ = os.Chtimes(s.path(id, kind), now.Add(-age), now.Add(-age))
		}
	}
	add("aaaaaaaaaaa", 3*time.Hour)
	add("bbbbbbbbbbb", 2*time.Hour)
	s.prune("", 0)
	if len(names(t, s)) != 4 {
		t.Fatal("removed within the limit")
	}
	// The oldest stays when it is the one that plays.
	s.prune("aaaaaaaaaaa", 300)
	if s.size("aaaaaaaaaaa", kindSD) == 0 || s.size("bbbbbbbbbbb", kindSD) != 0 || s.size("bbbbbbbbbbb", kindSound) != 0 {
		t.Fatalf("left %v", names(t, s))
	}
}

func TestOpenStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s, err := OpenStore(1 << 20)
	if err != nil || s == nil {
		t.Fatal(s, err)
	}
	if none, err := OpenStore(0); none != nil || err != nil {
		t.Fatal(none, err)
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Fatal("a limit of 0 did not empty the store")
	}
}

// ffmpeg plays a video from the server while it arrives, from the middle too.
func TestFFmpegReadsFromTheStore(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	file := filepath.Join(t.TempDir(), "v.mp4")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=20",
		"-c:v", "mpeg4", "-b:v", "3M", "-movflags", "+faststart", file).CombinedOutput(); err != nil {
		t.Skipf("no test video: %v %s", err, out)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	y := newFakeYouTube(t, map[string][]byte{"sd": data})
	defer y.Close()
	t.Setenv("http_proxy", "http://127.0.0.1:1") // must not be used
	s := testStore(t, 100<<20)
	out := s.open(Video{ID: testID}, Stream{Video: y.url("sd")}, 720)
	cmd := exec.Command("ffmpeg", "-loglevel", "error", "-ss", "15", "-i", out.Video, "-frames:v", "10", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	cmd.Env = localEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	frames, err := cmd.Output()
	if err != nil || len(frames) != 10*640*360*3 {
		t.Fatalf("%d bytes, %v: %s", len(frames), err, stderr.String())
	}
}

// A video that repeats starts over at its end, and goes on to Ended once it
// does not.
func TestLoop(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "v.mp4")
	if out, err := exec.Command(ffmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=30:duration=1",
		"-f", "lavfi", "-i", "sine=duration=1", "-c:v", "mpeg4", "-c:a", "aac", "-movflags", "+faststart", file).CombinedOutput(); err != nil {
		t.Skipf("no test video: %v %s", err, out)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// An ffmpeg that does not use the output device.
	script := "#!/bin/bash\nexec '" + ffmpeg + "' \"${@/#audiotoolbox/null}\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	y := newFakeYouTube(t, map[string][]byte{"sd": data})
	defer y.Close()

	p := NewPlayer(func([]byte, int, int) {})
	defer p.Stop()
	p.UseStore(testStore(t, 100<<20))
	p.SetLoop(true)
	if err := p.Play(Video{ID: testID, Duration: 1}, Stream{Video: y.url("sd")}, 0, 360); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		waitStarted(t, p)
	}
	p.SetLoop(false)
	select {
	case e := <-p.Events():
		if e.Kind != Ended {
			t.Fatalf("event %+v, want Ended", e)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it does not end")
	}
}
