package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL is LRCLIB's API: free, without a key.
	DefaultBaseURL = "https://lrclib.net/api"

	// userAgent is asked for by LRCLIB, to know which apps use it.
	userAgent = "mixtui (terminal music player)"

	// syncTolerance is how far, in seconds, the length of a song may be from
	// the one LRCLIB has for its synced lyrics to still follow it. Farther,
	// as with a music video that starts with a scene, only the words are kept.
	syncTolerance = 8.0

	// maxResponse is the most read of an answer.
	maxResponse = 4 << 20
)

// SourceLRCLIB is the Source of the lyrics found on LRCLIB.
const SourceLRCLIB = "LRCLIB"

// ErrNotFound means that there are no lyrics for the song.
var ErrNotFound = errors.New("no lyrics found")

// Client finds lyrics on LRCLIB and keeps those it found, or did not find,
// for each song. It is safe to use from several goroutines.
type Client struct {
	BaseURL string
	HTTP    *http.Client

	mu    sync.Mutex
	cache map[string]Lyrics // an empty Lyrics: not found
}

func NewClient() *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		cache:   map[string]Lyrics{},
	}
}

// Cached returns what is known of the lyrics of q: the lyrics, or
// ErrNotFound. ok is false when q was not looked for yet.
func (c *Client) Cached(q Query) (l Lyrics, err error, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok = c.cache[q.Key()]
	if ok && !l.Found() {
		return l, ErrNotFound, true
	}
	return l, nil, ok
}

// Store remembers the lyrics of q, found elsewhere.
func (c *Client) Store(q Query, l Lyrics) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache[q.Key()] = l
}

// Fetch returns the lyrics of q, from the cache or from LRCLIB. It returns
// ErrNotFound when LRCLIB has none, which is remembered; other errors, such
// as the network being down, are not.
func (c *Client) Fetch(ctx context.Context, q Query) (Lyrics, error) {
	if l, err, ok := c.Cached(q); ok {
		return l, err
	}
	l, err := c.find(ctx, q)
	if err == nil || errors.Is(err, ErrNotFound) {
		c.Store(q, l)
	}
	return l, err
}

// record is a song as LRCLIB answers it.
type record struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

func (r record) lyrics() Lyrics {
	l := FromText(r.SyncedLyrics, r.PlainLyrics, SourceLRCLIB)
	l.Instrumental = r.Instrumental && len(l.Plain) == 0
	return l
}

// find asks for the exact song first, then searches for it by its cleaned
// title and artist, then by both in a single query.
func (c *Client) find(ctx context.Context, q Query) (Lyrics, error) {
	if q.Title == "" {
		return Lyrics{}, ErrNotFound
	}
	if q.Artist != "" {
		params := url.Values{"track_name": {q.Title}, "artist_name": {q.Artist}}
		if q.Album != "" {
			params.Set("album_name", q.Album)
		}
		if q.Duration > 0 {
			params.Set("duration", strconv.Itoa(int(math.Round(q.Duration))))
		}
		var r record
		switch err := c.get(ctx, "/get", params, &r); {
		case err == nil && r.lyrics().Found():
			return r.lyrics(), nil
		case err != nil && !errors.Is(err, ErrNotFound):
			return Lyrics{}, err
		}
	}

	title := CleanTitle(q.Title)
	if title == "" {
		title = q.Title
	}
	searches := []url.Values{}
	if q.Artist != "" {
		searches = append(searches, url.Values{"track_name": {title}, "artist_name": {q.Artist}})
	}
	// Guests and duets are often listed another way: the first artist only.
	searches = append(searches, url.Values{"q": {strings.TrimSpace(PrimaryArtist(q.Artist) + " " + title)}})
	for _, params := range searches {
		var results []record
		if err := c.get(ctx, "/search", params, &results); err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return Lyrics{}, err
		}
		if l, ok := best(results, q.Duration); ok {
			return l, nil
		}
	}
	return Lyrics{}, ErrNotFound
}

// best picks the lyrics of the result that fits a song of duration seconds
// (0 if unknown) best: synced ones of the same length first. The synced lyrics
// of a result of another length are left out: they would not follow the song.
func best(results []record, duration float64) (Lyrics, bool) {
	var found Lyrics
	bestScore := math.Inf(1)
	for _, r := range results {
		l := r.lyrics()
		if !l.Found() {
			continue
		}
		off := 0.0
		if duration > 0 && r.Duration > 0 {
			off = math.Abs(r.Duration - duration)
		}
		if off > syncTolerance {
			l.Synced = nil
		}
		score := off
		if len(l.Synced) == 0 {
			score += 1000 // plain lyrics only when nothing is synced
		}
		if l.Instrumental {
			score += 2000 // a song with words is more likely the one
		}
		if score < bestScore {
			found, bestScore = l, score
		}
	}
	return found, found.Found()
}

// get asks LRCLIB for path and decodes the JSON answer into v. A 404 is
// ErrNotFound.
func (c *Client) get(ctx context.Context, path string, params url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("lyrics: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("lyrics: LRCLIB answered %s", resp.Status)
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponse))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("lyrics: %w", err)
	}
	return nil
}
