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
	"os/exec"
	"regexp"
	"strings"
)

// SearchLimit is the number of results of a search. Each search is a request
// to YouTube made by yt-dlp, which takes a few seconds whatever the size.
const SearchLimit = 25

// streamFormat prefers H.264 up to 480p, cheap to decode and already more
// than the terminal shows, and the AAC audio. Videos with no separate streams
// fall back to a combined one.
const streamFormat = "bv*[height<=480][vcodec^=avc1]+ba[ext=m4a]/bv*[height<=480]+ba/b[height<=480]/b"

// Video is a search result.
type Video struct {
	ID       string
	Title    string
	Channel  string
	Duration float64 // seconds, 0 when unknown or live
	Live     bool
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
		v := Video{ID: e.ID, Title: e.Title, Channel: e.Channel, Live: e.LiveStatus == "is_live"}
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

// Resolve returns the stream URLs of a video. They expire after a few hours.
func Resolve(ctx context.Context, id string) (Stream, error) {
	if !videoID.MatchString(id) {
		return Stream{}, fmt.Errorf("invalid video id %q", id)
	}
	out, err := ytdlp(ctx, "--no-playlist", "-f", streamFormat, "--print", "urls", "https://www.youtube.com/watch?v="+id)
	if err != nil {
		return Stream{}, err
	}
	var urls []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "http") {
			urls = append(urls, line)
		}
	}
	switch len(urls) {
	case 1:
		return Stream{Video: urls[0]}, nil
	case 2:
		return Stream{Video: urls[0], Audio: urls[1]}, nil
	default:
		return Stream{}, errors.New("yt-dlp found no playable stream")
	}
}

func ytdlp(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "yt-dlp", append([]string{"--no-warnings", "--quiet"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("yt-dlp is not installed: brew install yt-dlp")
		}
		if msg := lastLine(stderr.String()); msg != "" {
			return nil, errors.New(strings.TrimPrefix(msg, "ERROR: "))
		}
		return nil, err
	}
	return out, nil
}

// lastLine returns the last non-empty line of s.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
