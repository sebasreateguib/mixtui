// Package motion finds and plays the animated covers some albums have in Apple
// Music.
//
// Music does not give them to other apps, but the public page of an album on
// music.apple.com names the video. The page is not made for this: when it
// changes or does not answer, there is just no animated cover.
package motion

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sebasreateguib/mixtui/internal/lyrics"
)

// ErrNone means that the album has no animated cover.
var ErrNone = errors.New("no animated cover")

// errNoAlbum is an ErrNone because it is not known for sure which album it is.
var errNoAlbum = fmt.Errorf("%w: the album was not found", ErrNone)

// Song is one of the album whose cover is wanted.
type Song struct{ Artist, Title, Album string }

const (
	userAgent = "mixtui (https://github.com/sebasreateguib/mixtui)"

	// maxAlbums is how many albums with the right name are looked at: there
	// may be several editions, and only some have the animation.
	maxAlbums = 3

	maxPageBytes = 8 << 20
	// minVideoSize is the side, in pixels, that looks sharp in Now Playing.
	minVideoSize = 480
)

// Where the albums are; tests point them to a local server.
var (
	directoryURL = "https://itunes.apple.com/"
	albumURL     = "https://music.apple.com/us/album/"
	videoHost    = ".apple.com"
	client       = http.DefaultClient
)

// Key identifies an album: the songs of one have the same, also those with
// guest artists.
func Key(artist, album string) string {
	if fold(artist) == "" || fold(album) == "" {
		return ""
	}
	return fold(lyrics.PrimaryArtist(artist)) + "\x1f" + fold(album)
}

// fold leaves only the letters and digits of s, in lower case, as words.
func fold(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}), " ")
}

// find returns the address of the video of the cover, as a HLS stream.
func find(ctx context.Context, s Song) (string, error) {
	ids, err := albumsOf(ctx, s)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", errNoAlbum
	}
	for _, id := range ids {
		page, err := get(ctx, albumURL+strconv.FormatInt(id, 10))
		if err != nil {
			return "", err
		}
		master, err := coverIn(page)
		if errors.Is(err, ErrNone) {
			continue
		}
		if err != nil {
			return "", err
		}
		list, err := get(ctx, master)
		if err != nil {
			return "", err
		}
		return pickVariant(master, list)
	}
	return "", ErrNone
}

// result is a song, an album or an artist of the directory.
type result struct {
	ArtistID int64  `json:"artistId"`
	AlbumID  int64  `json:"collectionId"`
	Artist   string `json:"artistName"`
	Album    string `json:"collectionName"`
}

// albumsOf returns the albums with the name and the artist of the one of s. A
// similar name is not enough: the cover of another album is worse than a still
// one.
func albumsOf(ctx context.Context, s Song) ([]int64, error) {
	artist := lyrics.PrimaryArtist(s.Artist)
	songs, err := directory(ctx, "search", url.Values{
		"term": {artist + " " + lyrics.CleanTitle(s.Title)}, "entity": {"song"}, "limit": {"25"},
	})
	if err != nil {
		return nil, err
	}
	if ids := s.among(songs); len(ids) > 0 {
		return ids, nil
	}

	// The search misses some songs: then, all the albums of the artist.
	artists, err := directory(ctx, "search", url.Values{"term": {artist}, "entity": {"musicArtist"}, "limit": {"5"}})
	if err != nil {
		return nil, err
	}
	for _, r := range artists {
		if r.ArtistID <= 0 || fold(r.Artist) != fold(artist) {
			continue
		}
		albums, err := directory(ctx, "lookup", url.Values{
			"id": {strconv.FormatInt(r.ArtistID, 10)}, "entity": {"album"}, "limit": {"200"},
		})
		return s.among(albums), err
	}
	return nil, nil
}

// among returns the albums of the results that are the one of s.
func (s Song) among(results []result) []int64 {
	var ids []int64
	for _, r := range results {
		if r.AlbumID > 0 && fold(r.Album) == fold(s.Album) && sameArtist(r.Artist, s.Artist) &&
			!slices.Contains(ids, r.AlbumID) && len(ids) < maxAlbums {
			ids = append(ids, r.AlbumID)
		}
	}
	return ids
}

// directory asks the public directory of Apple's stores.
func directory(ctx context.Context, what string, q url.Values) ([]result, error) {
	q.Set("country", "US")
	data, err := get(ctx, directoryURL+what+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var found struct {
		Results []result `json:"results"`
	}
	if err := json.Unmarshal(data, &found); err != nil {
		return nil, fmt.Errorf("unexpected reply of the directory: %w", err)
	}
	return found.Results, nil
}

// sameArtist reports whether one of the names has the other: a song of an album
// may be by its artist and a guest.
func sameArtist(a, b string) bool {
	a, b = " "+fold(a)+" ", " "+fold(b)+" "
	return len(a) > 2 && len(b) > 2 && (strings.Contains(a, b) || strings.Contains(b, a))
}

var pageData = regexp.MustCompile(`(?s)<script[^>]*\bid="serialized-server-data"[^>]*>(.*?)</script>`)

// coverIn returns the video of the album a page is about. The page has other
// albums too, further down.
func coverIn(page []byte) (string, error) {
	m := pageData.FindSubmatch(page)
	if m == nil {
		return "", errors.New("the page of the album has changed")
	}
	var content struct {
		Data []struct {
			Data struct {
				Sections []struct {
					Items []struct {
						VideoArtwork *struct {
							Dictionary struct {
								Square struct {
									Video string `json:"video"`
								} `json:"motionDetailSquare"`
							} `json:"dictionary"`
						} `json:"videoArtwork"`
					} `json:"items"`
				} `json:"sections"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(m[1], &content); err != nil {
		return "", fmt.Errorf("the page of the album has changed: %w", err)
	}
	if len(content.Data) == 0 || len(content.Data[0].Data.Sections) == 0 || len(content.Data[0].Data.Sections[0].Items) == 0 {
		return "", errors.New("the page of the album has changed")
	}
	art := content.Data[0].Data.Sections[0].Items[0].VideoArtwork
	if art == nil || art.Dictionary.Square.Video == "" {
		return "", ErrNone
	}
	return art.Dictionary.Square.Video, checkVideo(art.Dictionary.Square.Video)
}

// checkVideo accepts only addresses of Apple: they come from a page, and ffmpeg
// opens them.
func checkVideo(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), videoHost) {
		return errors.New("unexpected address of a cover")
	}
	return nil
}

var (
	bandwidth  = regexp.MustCompile(`[:,]BANDWIDTH=(\d+)`)
	resolution = regexp.MustCompile(`RESOLUTION=(\d+)x(\d+)`)
)

// pickVariant chooses the lightest H.264 stream that is large enough, or the
// largest one.
func pickVariant(master string, list []byte) (string, error) {
	base, err := url.Parse(master)
	if err != nil {
		return "", err
	}
	best, bestSize, bestRate := "", 0, 0
	info := ""
	lines := bufio.NewScanner(bytes.NewReader(list))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF") {
			info = line
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") || info == "" {
			continue
		}
		rate, size := number(bandwidth, info), number(resolution, info)
		h264 := strings.Contains(info, "avc1")
		info = ""
		if !h264 || size == 0 {
			continue
		}
		enough, had := size >= minVideoSize, bestSize >= minVideoSize
		better := best == "" || enough && !had || enough == had && (enough && rate < bestRate || !enough && size > bestSize)
		if !better {
			continue
		}
		ref, err := base.Parse(line)
		if err != nil {
			continue
		}
		best, bestSize, bestRate = ref.String(), size, rate
	}
	if best == "" {
		return "", errors.New("the cover has no stream that can be played")
	}
	return best, checkVideo(best)
}

func number(re *regexp.Regexp, s string) int {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("Apple Music: " + resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
}
