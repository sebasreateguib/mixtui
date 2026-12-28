package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sebasreateguib/mixtui/internal/models"
)

func TestParseSearch(t *testing.T) {
	out := strings.Join([]string{
		`{"id": "iAzFA9-1tuw", "title": "Get Even", "channel": "SOFT SURGE", "duration": 187.0, "live_status": null, "view_count": 1234, "channel_is_verified": true}`,
		`{"id": "jfKfPfyJRdk", "title": "lofi radio", "channel": "", "uploader": "Lofi Girl", "duration": null, "live_status": "is_live"}`,
		`not json`,
		`{"id": "--flag", "title": "not a video id"}`,
	}, "\n")

	got := parseSearch([]byte(out))
	want := []Video{
		{ID: "iAzFA9-1tuw", Title: "Get Even", Channel: "SOFT SURGE", Duration: 187, Verified: true, Stats: models.VideoStats{Views: 1234}},
		{ID: "jfKfPfyJRdk", Title: "lofi radio", Channel: "Lofi Girl", Live: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseSearch =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseResolve(t *testing.T) {
	stream, stats, err := parseResolve([]byte(`{
		"requested_formats": [{"url": "https://v.example/video"}, {"url": "https://v.example/audio"}],
		"view_count": 1086508709, "like_count": 8627131, "channel_follower_count": 39900000,
		"upload_date": "20131103", "formats": [{"url": "https://v.example/other"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if stream != (Stream{Video: "https://v.example/video", Audio: "https://v.example/audio"}) {
		t.Errorf("stream = %+v", stream)
	}
	want := models.VideoStats{Views: 1086508709, Likes: 8627131, Subscribers: 39900000,
		Uploaded: time.Date(2013, 11, 3, 0, 0, 0, 0, time.UTC)}
	if stats != want {
		t.Errorf("stats = %+v, want %+v", stats, want)
	}

	// A single stream with both, and the likes hidden.
	stream, stats, err = parseResolve([]byte(`{"url": "https://v.example/both", "like_count": null}`))
	if err != nil || stream != (Stream{Video: "https://v.example/both"}) || stats != (models.VideoStats{}) {
		t.Errorf("single stream: %+v, %+v, %v", stream, stats, err)
	}

	for _, out := range []string{`{}`, `{"url": "file:///etc/passwd"}`, `not json`} {
		if _, _, err := parseResolve([]byte(out)); err == nil {
			t.Errorf("parseResolve(%s) succeeded", out)
		}
	}
}

// The picture for 1080p is the cheapest to decode of those that fill the
// frame, served as the one for the lower qualities is.
func TestFullHD(t *testing.T) {
	f := func(url, codec string, w, h int, fps float64) format {
		return format{URL: "https://v.example/" + url, Protocol: "https", Codec: codec, Range: "SDR", Width: w, Height: h, FPS: fps}
	}
	sd := f("sd", "avc1.4D401F", 1280, 720, 30)
	hls := f("hls", "avc1.640028", 1920, 1080, 30)
	hls.Protocol = "m3u8_native"
	hdr := f("hdr", "vp9.2", 1920, 1080, 30)
	hdr.Range = "HDR10"
	sound := format{URL: "https://v.example/sound", Protocol: "https", Codec: "none"}

	for _, c := range []struct {
		name    string
		sd      format
		formats []format
		want    string
	}{
		{"none", sd, nil, ""},
		{"nothing larger", sd, []format{sound, f("360", "avc1", 640, 360, 30), sd, hls, hdr}, ""},
		{"H.264", sd, []format{sd, f("vp9", "vp9", 1920, 1080, 30), f("avc", "avc1.640028", 1920, 1080, 30), f("av1", "av01", 1920, 1080, 30), hls, hdr, f("4k", "vp9", 3840, 2160, 30)}, "avc"},
		{"60 fps only", sd, []format{sd, f("60", "avc1.64002A", 1920, 1080, 60)}, "60"},
		{"30 over 60 fps", sd, []format{f("60", "avc1", 1920, 1080, 60), f("30", "avc1", 1920, 1080, 30)}, "30"},
		{"no H.264", sd, []format{sd, f("1440", "vp9", 2560, 1440, 30), f("vp9", "vp9", 1920, 1080, 30)}, "vp9"},
		{"wide", f("sd", "avc1", 1280, 534, 24), []format{f("wide", "avc1", 1920, 800, 24), f("4k", "vp9", 3840, 1600, 24)}, "wide"},
		{"vertical", f("sd", "avc1", 360, 640, 30), []format{f("480", "avc1", 480, 854, 30), f("720", "avc1", 720, 1280, 30), f("1080", "avc1", 1080, 1920, 30)}, "720"},
	} {
		want := c.want
		if want != "" {
			want = "https://v.example/" + want
		}
		if got := fullHD(c.formats, c.sd); got != want {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
	}

	s, _, err := parseResolve([]byte(`{
		"requested_formats": [{"url": "https://v.example/sd", "protocol": "https", "width": 1280, "height": 720},
			{"url": "https://v.example/audio", "protocol": "https"}],
		"formats": [{"url": "https://v.example/hd", "protocol": "https", "vcodec": "avc1.640028", "dynamic_range": "SDR", "width": 1920, "height": 1080, "fps": 25}]
	}`))
	if want := (Stream{Video: "https://v.example/sd", Audio: "https://v.example/audio", FullHD: "https://v.example/hd"}); err != nil || s != want {
		t.Errorf("stream = %+v, %v, want %+v", s, err, want)
	}
	if s.limit(1080) != 1080 || s.limit(540) != 540 || s.picture(1080) != s.FullHD || s.picture(720) != s.Video {
		t.Errorf("%+v does not use its 1080p picture at 1080p only", s)
	}
	s.FullHD = ""
	if s.limit(1080) != 720 || s.limit(540) != 540 || s.picture(1080) != s.Video {
		t.Error("1080p without a picture for it")
	}
}

func TestHeatmap(t *testing.T) {
	// Four segments of 25 s, the most replayed one at half of the top value.
	segments := []segment{{0, 25, 0.5}, {25, 50, 0.25}, {50, 75, 0}, {75, 100, 0.125}}
	h := heatmap(segments, 100)
	for i, want := range map[int]uint8{0: 255, 24: 255, 25: 128, 50: 0, 99: 64} {
		if h[i] != want {
			t.Errorf("part %d = %d, want %d", i, h[i], want)
		}
	}
	if heatmap(nil, 100).Known() || heatmap(segments, 0).Known() || heatmap([]segment{{0, 100, 0}}, 100).Known() {
		t.Error("a heatmap was made of nothing")
	}

	_, stats, err := parseResolve([]byte(`{"url": "https://v.example/both", "duration": 100,
		"heatmap": [{"start_time": 0, "end_time": 50, "value": 1}, {"start_time": 50, "end_time": 100, "value": 0.2}]}`))
	if err != nil || stats.Heatmap[0] != 255 || stats.Heatmap[99] != 51 {
		t.Errorf("heatmap of Resolve = %v, %v", stats.Heatmap, err)
	}
}

func TestResolveRejectsBadIDs(t *testing.T) {
	for _, id := range []string{"", "--exec=x", "short", "iAzFA9-1tuw&list=1"} {
		if _, _, err := Resolve(context.Background(), id, nil); err == nil {
			t.Errorf("Resolve(%q) succeeded", id)
		}
	}
}

func TestFFmpegArgs(t *testing.T) {
	// The sound is read audio.Lead ahead, and goes out on descriptor 3.
	args := strings.Join(ffmpegArgs(Stream{Video: "V", Audio: "A"}, 30, 50, 720, false), " ")
	for _, part := range []string{"-re -readrate_catchup 1 -ss 30.00 -i V", "-ss 30.25 -i A", "-map 0:v:0", "-map 1:a:0", "volume=0.250",
		"scale=1280:720:", "pad=1280:720:", "-f s16le -ar 48000 -ac 2 pipe:3"} {
		if !strings.Contains(args, part) {
			t.Errorf("args lack %q:\n%s", part, args)
		}
	}
	args = strings.Join(ffmpegArgs(Stream{Video: "V", Audio: "A", FullHD: "F"}, 0, 50, 1080, false), " ")
	if !strings.Contains(args, "-i F ") || strings.Contains(args, "-i V ") || !strings.Contains(args, "-i A ") || !strings.Contains(args, "scale=1920:1080:") {
		t.Errorf("1080p:\n%s", args)
	}
	if strings.Contains(args, "audiotoolbox") {
		t.Errorf("the decoder plays the sound itself:\n%s", args)
	}

	args = strings.Join(ffmpegArgs(Stream{Video: "AV"}, 0, 100, 360, false), " ")
	if strings.Count(args, "-ss") != 1 || !strings.Contains(args, "-ss 0.25 -i AV") || strings.Count(args, "-i AV") != 2 ||
		!strings.Contains(args, "-map 0:v:0") || !strings.Contains(args, "-map 1:a:0") || !strings.Contains(args, "scale=640:360:") {
		t.Errorf("combined stream from the start, opened once per kind:\n%s", args)
	}

	args = strings.Join(ffmpegArgs(Stream{Video: "L"}, 0, 100, 360, true), " ")
	if strings.Contains(args, "-ss") {
		t.Errorf("live stream read ahead:\n%s", args)
	}
}

// TestLivePlayback plays a real video, muted. It needs yt-dlp, ffmpeg, the
// network and an audio output: YOUTUBE_LIVE_TEST=1 go test ./internal/youtube
func TestLivePlayback(t *testing.T) {
	if os.Getenv("YOUTUBE_LIVE_TEST") == "" {
		t.Skip("set YOUTUBE_LIVE_TEST=1 to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	videos, err := Search(ctx, "get even slowed")
	if err != nil || len(videos) == 0 {
		t.Fatalf("Search: %v, %d results", err, len(videos))
	}
	v := videos[0]
	stream, _, err := Resolve(ctx, v.ID, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	frames := make(chan [2]int, 1000) // the size of each frame
	p := NewPlayer(func(pix []byte, w, h int) {
		if len(pix) != w*h*3 {
			t.Errorf("frame of %d bytes for %dx%d", len(pix), w, h)
		}
		frames <- [2]int{w, h}
	})
	p.SetVolume(0)
	if err := p.Play(v, stream, 20, 720); err != nil {
		t.Fatalf("Play: %v", err)
	}
	waitStarted(t, p)

	time.Sleep(2 * time.Second)
	n := len(frames)
	if n < 40 || n > 2*maxFrameRate+10 {
		t.Errorf("%d frames in ~2 s, want 48 to %d", n, 2*maxFrameRate)
	}
	if size := <-frames; size != [2]int{1280, 720} {
		t.Errorf("frames of %v at 720p", size)
	}
	if pos := p.Status().Position; pos < 21.5 || pos > 23 {
		t.Errorf("position %.1f after 2 s from 20", pos)
	}

	p.TogglePause()
	paused := p.Status()
	time.Sleep(time.Second)
	if s := p.Status(); s.State != Paused || s.Position != paused.Position {
		t.Errorf("paused: %+v then %+v", paused, s)
	}

	// A paused video takes a new quality when it resumes.
	p.Seek(90)
	p.SetQuality(540)
	for len(frames) > 0 {
		<-frames
	}
	p.TogglePause()
	waitStarted(t, p)
	if pos := p.Status().Position; pos < 90 || pos > 91 {
		t.Errorf("position %.1f after seeking to 90", pos)
	}
	time.Sleep(500 * time.Millisecond)
	if size := <-frames; size != [2]int{960, 540} {
		t.Errorf("frames of %v after changing to 540p", size)
	}

	// The full screen takes a video that plays up to 1080p, at full speed.
	if stream.FullHD == "" {
		t.Fatal("the video has no 1080p")
	}
	p.SetQuality(1080)
	waitStarted(t, p)
	for len(frames) > 0 {
		<-frames
	}
	time.Sleep(2 * time.Second)
	if n := len(frames); n < 40 || n > 2*maxFrameRate+10 {
		t.Errorf("%d frames in ~2 s at 1080p, want 48 to %d", n, 2*maxFrameRate)
	}
	if size := <-frames; size != [2]int{1920, 1080} {
		t.Errorf("frames of %v at 1080p", size)
	}

	// When YouTube refuses the 1080p picture, the video goes on at 720p.
	refuse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer refuse.Close()
	bad := stream
	bad.FullHD = refuse.URL
	if err := p.Play(v, bad, 20, 1080); err != nil {
		t.Fatalf("Play: %v", err)
	}
	waitStarted(t, p)
	if q := p.Status().Quality; q != 720 {
		t.Errorf("playing at %v without the 1080p picture", q)
	}
	p.Stop()
	if s := p.Status(); s.Active() {
		t.Errorf("still active after Stop: %+v", s)
	}
}

// TestLiveStore plays a real video through the store, and then again without
// its URLs. It needs the same as TestLivePlayback.
func TestLiveStore(t *testing.T) {
	if os.Getenv("YOUTUBE_LIVE_TEST") == "" {
		t.Skip("set YOUTUBE_LIVE_TEST=1 to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	videos, err := Search(ctx, "get even slowed")
	if err != nil || len(videos) == 0 {
		t.Fatalf("Search: %v, %d results", err, len(videos))
	}
	v := videos[0]
	stream, _, err := Resolve(ctx, v.ID, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	frames := make(chan struct{}, 10000)
	p := NewPlayer(func([]byte, int, int) { frames <- struct{}{} })
	s := testStore(t, 1<<30)
	p.UseStore(s)
	p.SetVolume(0)

	began := time.Now()
	if err := p.Play(v, stream, 0, 720); err != nil {
		t.Fatal(err)
	}
	waitStarted(t, p)
	t.Logf("first frame after %v", time.Since(began))
	for _, ok := s.Kept(v.ID, 720); !ok; _, ok = s.Kept(v.ID, 720) {
		if time.Since(began) > time.Minute {
			t.Fatal("not saved after a minute")
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Logf("saved after %v: %d MB", time.Since(began), s.size(v.ID, kindSD)>>20)

	began = time.Now()
	if err := p.Seek(100); err != nil {
		t.Fatal(err)
	}
	waitStarted(t, p)
	t.Logf("moved in %v", time.Since(began))
	for len(frames) > 0 {
		<-frames
	}
	time.Sleep(2 * time.Second)
	if n := len(frames); n < 40 || n > 2*maxFrameRate+10 {
		t.Errorf("%d frames in ~2 s from the disk", n)
	}
	p.Stop()

	gone := Stream{Video: "https://127.0.0.1:1/sd", Audio: "https://127.0.0.1:1/sound"}
	if err := p.PlayKnown(v, gone, 60, 720); err != nil {
		t.Fatal(err)
	}
	waitStarted(t, p)
	p.Stop()
}

func waitStarted(t *testing.T, p *Player) {
	t.Helper()
	select {
	case e := <-p.Events():
		if e.Kind != Started {
			t.Fatalf("event %+v, want Started", e)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no frame after 20 s")
	}
}

func TestQuality(t *testing.T) {
	for _, c := range []struct {
		px            int
		highest, want Quality
	}{{0, 1080, 360}, {300, 1080, 360}, {360, 1080, 360}, {361, 1080, 540}, {540, 1080, 540}, {600, 1080, 720}, {720, 1080, 720},
		{721, 1080, 1080}, {2000, 1080, 1080}, {540, 720, 540}, {1000, 720, 720}, {2000, 720, 720}} {
		if got := QualityFor(c.px, c.highest); got != c.want {
			t.Errorf("QualityFor(%d, %v) = %v, want %v", c.px, c.highest, got, c.want)
		}
	}
	if w, h := Quality(540).Size(); w != 960 || h != 540 {
		t.Errorf("540p is %dx%d", w, h)
	}
	for _, q := range Qualities {
		if got, ok := ParseQuality(q.String()); !ok || got != q {
			t.Errorf("ParseQuality(%q) = %v, %v", q.String(), got, ok)
		}
	}
	for _, s := range []string{"", "480p", "720", "p", "auto"} {
		if _, ok := ParseQuality(s); ok {
			t.Errorf("ParseQuality(%q) accepted", s)
		}
	}
}
