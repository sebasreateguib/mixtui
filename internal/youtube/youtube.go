// Package youtube searches and plays YouTube videos with two external tools:
// yt-dlp finds the videos and their stream URLs, and ffmpeg plays the audio
// and decodes the picture into frames for the terminal.
//
// No account or API key is involved. When YouTube changes and playback stops
// working, updating yt-dlp is the fix.
package youtube

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/sebasreateguib/mixtui/internal/audio"
	"github.com/sebasreateguib/mixtui/internal/models"
)

// SearchLimit is the number of results of a search. Each search is a request
// to YouTube made by yt-dlp, which takes a few seconds whatever the size.
const SearchLimit = 25

// streamFormat prefers H.264 up to 720p, the highest Quality, cheap to
// decode, at 30 fps at most, which is all a video plays at, and the AAC
// audio. It asks for a stream of picture only (bv, not bv*): YouTube also
// has a combined one at 360p, which would be taken instead. Videos with no
// separate streams fall back to a combined one.
const streamFormat = "bv[height<=720][fps<=30][vcodec^=avc1]+ba[ext=m4a]/bv[height<=720][vcodec^=avc1]+ba[ext=m4a]/bv[height<=720]+ba/b[height<=720]/b"

// Video is a search result.
type Video struct {
	ID       string
	Title    string
	Channel  string
	Duration float64 // seconds, 0 when unknown or live
	Live     bool
	Verified bool              // the channel is verified by YouTube
	Stats    models.VideoStats // the views only, until Resolve
}

// Stream holds the URLs ffmpeg plays. Audio is empty when Video has both.
type Stream struct {
	Video, Audio string
}

var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// Check reports which of the tools YouTube needs is missing.
func Check() error {
	var missing []string
	for _, tool := range []string{"yt-dlp", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("YouTube needs %s: brew install %s", strings.Join(missing, " and "), strings.Join(missing, " "))
	}
	return nil
}

// Search asks YouTube for videos matching query.
func Search(ctx context.Context, query string) ([]Video, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	// The query is part of one argument that starts with "ytsearch", so it
	// cannot be taken for an option.
	out, err := ytdlp(ctx, "--flat-playlist", "--dump-json", fmt.Sprintf("ytsearch%d:%s", SearchLimit, query))
	if err != nil {
		return nil, err
	}
	return parseSearch(out), nil
}

// searchEntry is the part of yt-dlp's JSON that Search uses.
type searchEntry struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Channel    string   `json:"channel"`
	Uploader   string   `json:"uploader"`
	Duration   *float64 `json:"duration"`
	LiveStatus string   `json:"live_status"`
	Views      int64    `json:"view_count"`
	Verified   bool     `json:"channel_is_verified"`
}

// parseSearch reads one JSON object per line, skipping what is not a video.
func parseSearch(out []byte) []Video {
	var videos []Video
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e searchEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil || !videoID.MatchString(e.ID) {
			continue
		}
		v := Video{ID: e.ID, Title: e.Title, Channel: e.Channel, Live: e.LiveStatus == "is_live", Verified: e.Verified}
		v.Stats.Views = e.Views
		if v.Channel == "" {
			v.Channel = e.Uploader
		}
		if e.Duration != nil && !v.Live {
			v.Duration = *e.Duration
		}
		videos = append(videos, v)
	}
	return videos
}

// Resolve returns the stream URLs of a video, which expire after a few hours,
// and its stats. Both come from the same request to YouTube. onStage is told,
// from another goroutine, each stage that starts.
func Resolve(ctx context.Context, id string, onStage func(Stage)) (Stream, models.VideoStats, error) {
	if !videoID.MatchString(id) {
		return Stream{}, models.VideoStats{}, fmt.Errorf("invalid video id %q", id)
	}
	out := resolveOutput{onStage: onStage}
	err := runYTDLP(ctx, &out, "--no-quiet", "--no-playlist", "-f", streamFormat, "--dump-json", "https://www.youtube.com/watch?v="+id)
	if err != nil {
		return Stream{}, models.VideoStats{}, err
	}
	return parseResolve(out.result())
}

// resolveEntry is the part of yt-dlp's JSON that Resolve uses. A format made
// of two streams has their URLs in requested_formats, video first; a single
// one has its URL at the top.
type resolveEntry struct {
	URL              string `json:"url"`
	RequestedFormats []struct {
		URL string `json:"url"`
	} `json:"requested_formats"`
	Views       int64     `json:"view_count"`
	Likes       int64     `json:"like_count"`
	Subscribers int64     `json:"channel_follower_count"`
	UploadDate  string    `json:"upload_date"` // YYYYMMDD
	Duration    float64   `json:"duration"`
	Heatmap     []segment `json:"heatmap"`
}

// segment is a part of the heatmap, with a value from 0 to 1.
type segment struct {
	Start float64 `json:"start_time"`
	End   float64 `json:"end_time"`
	Value float64 `json:"value"`
}

// heatmap spreads the segments over the equal parts of models.Heatmap, each
// taking the value of the segment at its middle, scaled so that the most
// replayed part is 255.
func heatmap(segments []segment, duration float64) models.Heatmap {
	var h models.Heatmap
	top := 0.0
	for _, s := range segments {
		top = max(top, s.Value)
	}
	if duration <= 0 || top <= 0 {
		return h
	}
	for i := range h {
		t := (float64(i) + 0.5) / models.HeatmapParts * duration
		for _, s := range segments {
			if s.Start <= t && t < s.End {
				h[i] = uint8(math.Round(min(1, max(0, s.Value/top)) * 255))
				break
			}
		}
	}
	return h
}

func parseResolve(out []byte) (Stream, models.VideoStats, error) {
	var e resolveEntry
	if err := json.Unmarshal(out, &e); err != nil {
		return Stream{}, models.VideoStats{}, fmt.Errorf("unexpected answer from yt-dlp: %w", err)
	}
	stats := models.VideoStats{
		Views: e.Views, Likes: e.Likes, Subscribers: e.Subscribers,
		Heatmap: heatmap(e.Heatmap, e.Duration),
	}
	if t, err := time.Parse("20060102", e.UploadDate); err == nil {
		stats.Uploaded = t
	}

	var s Stream
	switch {
	case len(e.RequestedFormats) == 2:
		s = Stream{Video: e.RequestedFormats[0].URL, Audio: e.RequestedFormats[1].URL}
	case len(e.RequestedFormats) == 1:
		s = Stream{Video: e.RequestedFormats[0].URL}
	default:
		s = Stream{Video: e.URL}
	}
	if !strings.HasPrefix(s.Video, "http") || (s.Audio != "" && !strings.HasPrefix(s.Audio, "http")) {
		return Stream{}, models.VideoStats{}, errors.New("yt-dlp found no playable stream")
	}
	return s, stats, nil
}

func ytdlp(ctx context.Context, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := runYTDLP(ctx, &out, append([]string{"--quiet"}, args...)...)
	return out.Bytes(), err
}

func runYTDLP(ctx context.Context, out io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "yt-dlp", append([]string{"--no-warnings"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("yt-dlp is not installed: brew install yt-dlp")
		}
		if msg := audio.LastLine(stderr.String()); msg != "" {
			return errors.New(strings.TrimPrefix(msg, "ERROR: "))
		}
		return err
	}
	return nil
}
