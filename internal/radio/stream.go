package radio

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// stallTimeout is how long a station may send nothing before it is
	// opened again.
	stallTimeout = 15 * time.Second

	// A playlist of a station is a few lines, and may lead to another one.
	maxPlaylist  = 64 << 10
	maxPlaylists = 3
)

// streamClient has no timeout for the whole answer, which never ends.
var streamClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 10 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	DisableCompression:    true,
	DisableKeepAlives:     true,
}}

// opened is a station ready to play: the sound in body, or, when body is nil,
// an address for ffmpeg to open by itself.
type opened struct {
	body io.ReadCloser
	url  string
}

// open connects to a station, following the playlists that lead to it.
// onTitle gets what it says it is playing, "" when it says nothing.
func open(ctx context.Context, address string, onTitle func(string)) (opened, error) {
	for range maxPlaylists {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return opened{}, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Icy-MetaData", "1") // send the titles too
		resp, err := streamClient.Do(req)
		if err != nil {
			if strings.Contains(err.Error(), "malformed HTTP") {
				// Old servers answer "ICY 200 OK", which ffmpeg understands.
				return opened{url: address}, nil
			}
			return opened{}, connectError(err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return opened{}, fmt.Errorf("the station answered %s", resp.Status)
		}

		body := newStallReader(resp.Body, stallTimeout)
		buffered := bufio.NewReaderSize(body, 4096)
		if !isPlaylist(resp, buffered) {
			var r io.Reader = buffered
			if interval, _ := strconv.Atoi(resp.Header.Get("icy-metaint")); interval > 0 {
				r = &icyReader{src: buffered, interval: interval, left: interval, onTitle: onTitle}
			}
			return opened{body: readCloser{r, body}}, nil
		}
		list, err := io.ReadAll(io.LimitReader(buffered, maxPlaylist))
		body.Close()
		if err != nil {
			return opened{}, err
		}
		if bytes.Contains(list, []byte("#EXT-X-")) {
			return opened{url: address}, nil // HLS: the sound in many files
		}
		next := firstEntry(string(list), resp.Request.URL)
		if next == "" {
			return opened{}, errors.New("the station has no stream")
		}
		address = next
	}
	return opened{}, errors.New("the station has no stream")
}

// connectError drops the address from an error of the HTTP client: it is long,
// and the name of the station is already shown.
func connectError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return errors.New("the station did not answer")
		}
		return ue.Err
	}
	return err
}

type readCloser struct {
	io.Reader
	io.Closer
}

// isPlaylist reports whether the answer lists streams instead of being one.
func isPlaylist(resp *http.Response, body *bufio.Reader) bool {
	kind := strings.ToLower(resp.Header.Get("Content-Type"))
	for _, k := range []string{"mpegurl", "scpls", "pls+xml"} {
		if strings.Contains(kind, k) {
			return true
		}
	}
	start, _ := body.Peek(10)
	return bytes.HasPrefix(start, []byte("#EXTM3U")) || bytes.EqualFold(start, []byte("[playlist]"))
}

// firstEntry returns the first address of an M3U or PLS playlist.
func firstEntry(list string, base *url.URL) string {
	pls := strings.Contains(strings.ToLower(list), "[playlist]")
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if pls {
			key, value, _ := strings.Cut(line, "=")
			if !strings.HasPrefix(strings.ToLower(key), "file") {
				continue
			}
			line = strings.TrimSpace(value)
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if u, err := base.Parse(line); err == nil && playable(u.String()) {
			return u.String()
		}
	}
	return ""
}

// stallReader fails a read that gets nothing for a while: a connection lost
// without notice would wait forever.
type stallReader struct {
	io.ReadCloser
	timer   *time.Timer
	timeout time.Duration
}

func newStallReader(body io.ReadCloser, timeout time.Duration) *stallReader {
	t := time.AfterFunc(timeout, func() { body.Close() })
	t.Stop()
	return &stallReader{body, t, timeout}
}

func (s *stallReader) Read(b []byte) (int, error) {
	s.timer.Reset(s.timeout) // only while reading: the player takes its time
	defer s.timer.Stop()
	return s.ReadCloser.Read(b)
}

func (s *stallReader) Close() error {
	s.timer.Stop()
	return s.ReadCloser.Close()
}

// icyReader takes the titles out of a stream. They come every interval bytes
// of sound: a byte with their length divided by 16, then the text.
type icyReader struct {
	src      io.Reader
	interval int
	left     int // bytes of sound until the next title
	onTitle  func(string)
}

func (r *icyReader) Read(b []byte) (int, error) {
	if r.left == 0 {
		if err := r.readTitle(); err != nil {
			return 0, err
		}
		r.left = r.interval
	}
	n, err := r.src.Read(b[:min(len(b), r.left)])
	r.left -= n
	return n, err
}

func (r *icyReader) readTitle() error {
	var length [1]byte
	if _, err := io.ReadFull(r.src, length[:]); err != nil {
		return err
	}
	if length[0] == 0 {
		return nil // the same as before
	}
	block := make([]byte, int(length[0])*16)
	if _, err := io.ReadFull(r.src, block); err != nil {
		return err
	}
	if title, ok := parseTitle(block); ok {
		r.onTitle(title)
	}
	return nil
}

// parseTitle returns the title in a block such as
// "StreamTitle='Toto - Africa';", with zeros after it.
func parseTitle(block []byte) (title string, ok bool) {
	text := string(bytes.TrimRight(block, "\x00"))
	if !utf8.ValidString(text) {
		// Not UTF-8: Latin-1, whose bytes are the first code points.
		runes := make([]rune, 0, len(text))
		for _, b := range []byte(text) {
			runes = append(runes, rune(b))
		}
		text = string(runes)
	}
	_, text, ok = strings.Cut(text, "StreamTitle='")
	if !ok {
		return "", false
	}
	if i := strings.Index(text, "';"); i >= 0 {
		text = text[:i]
	} else {
		text = strings.TrimSuffix(text, "'")
	}
	return cleanTitle(text), true
}

// iheartRecord matches what the stations of iHeartRadio send as the title:
// Artist - text="Title" song_spot="M" length="00:04:15" and more. It is from
// cliamp (see THIRD_PARTY_LICENSES).
var iheartRecord = regexp.MustCompile(`^(.*?)\s*-\s+text="(.*?)"(?:\s+\w+="[^"]*")+\s*$`)

func cleanTitle(title string) string {
	title = clean(title)
	if m := iheartRecord.FindStringSubmatch(title); m != nil {
		title = m[1] + " - " + m[2]
	}
	title = strings.TrimSpace(title)
	// "-", or " - " around nothing, is a title with nothing in it.
	title = strings.TrimPrefix(title, "- ")
	title = strings.TrimSuffix(title, " -")
	return strings.TrimSpace(strings.Trim(title, "-"))
}

// SplitTitle splits a title in artist and song, which most stations send as
// "Artist - Song". Without both, the whole title is the song.
func SplitTitle(title string) (artist, song string) {
	if a, s, ok := strings.Cut(title, " - "); ok {
		a, s = strings.TrimSpace(a), strings.TrimSpace(s)
		if a != "" && s != "" {
			return a, s
		}
	}
	return "", title
}
