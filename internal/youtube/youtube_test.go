package youtube

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseSearch(t *testing.T) {
	out := strings.Join([]string{
		`{"id": "iAzFA9-1tuw", "title": "Get Even", "channel": "SOFT SURGE", "duration": 187.0, "live_status": null}`,
		`{"id": "jfKfPfyJRdk", "title": "lofi radio", "channel": "", "uploader": "Lofi Girl", "duration": null, "live_status": "is_live"}`,
		`not json`,
		`{"id": "--flag", "title": "not a video id"}`,
	}, "\n")

	got := parseSearch([]byte(out))
	want := []Video{
		{ID: "iAzFA9-1tuw", Title: "Get Even", Channel: "SOFT SURGE", Duration: 187},
		{ID: "jfKfPfyJRdk", Title: "lofi radio", Channel: "Lofi Girl", Live: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseSearch =\n%+v\nwant\n%+v", got, want)
	}
}

func TestResolveRejectsBadIDs(t *testing.T) {
	for _, id := range []string{"", "--exec=x", "short", "iAzFA9-1tuw&list=1"} {
		if _, err := Resolve(context.Background(), id); err == nil {
			t.Errorf("Resolve(%q) succeeded", id)
		}
	}
}

func TestFFmpegArgs(t *testing.T) {
	args := strings.Join(ffmpegArgs(Stream{Video: "V", Audio: "A"}, 30, 50), " ")
	for _, part := range []string{"-ss 30.00 -i V", "-ss 30.00 -i A", "-map 0:v:0", "-map 1:a:0", "volume=0.250", "-f audiotoolbox"} {
		if !strings.Contains(args, part) {
			t.Errorf("args lack %q:\n%s", part, args)
		}
	}

	args = strings.Join(ffmpegArgs(Stream{Video: "AV"}, 0, 100), " ")
	if strings.Contains(args, "-ss") || !strings.Contains(args, "-map 0:a:0") {
		t.Errorf("combined stream from the start:\n%s", args)
	}
}

func TestTailBuffer(t *testing.T) {
	b := &tailBuffer{max: 5}
	b.Write([]byte("abc"))
	b.Write([]byte("defg"))
	if got := b.String(); got != "cdefg" {
		t.Fatalf("tail = %q", got)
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
	stream, err := Resolve(ctx, v.ID)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	frames := make(chan struct{}, 1000)
	p := NewPlayer(func(pix []byte, w, h int) {
		if len(pix) != w*h*3 {
			t.Errorf("frame of %d bytes for %dx%d", len(pix), w, h)
		}
		frames <- struct{}{}
	})
	p.SetVolume(0)
	if err := p.Play(v, stream, 20); err != nil {
		t.Fatalf("Play: %v", err)
	}
	waitStarted(t, p)

	time.Sleep(2 * time.Second)
	n := len(frames)
	if n < 30 || n > 60 {
		t.Errorf("%d frames in ~2 s, want about %d", n, 2*frameRate)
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

	p.Seek(90)
	p.TogglePause()
	waitStarted(t, p)
	if pos := p.Status().Position; pos < 90 || pos > 91 {
		t.Errorf("position %.1f after seeking to 90", pos)
	}
	p.Stop()
	if s := p.Status(); s.Active() {
		t.Errorf("still active after Stop: %+v", s)
	}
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
