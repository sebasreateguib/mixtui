package youtube

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sebasreateguib/mixtui/internal/tempfile"
)

const (
	// DefaultStoreMB is the room for the videos: about 40 songs at 720p.
	DefaultStoreMB = 1024
	// maxVideoBytes is the largest video that is saved. A longer one, such as
	// a concert, would take the place of all the others.
	maxVideoBytes = 250 << 20

	partPrefix         = "part-" // of a file that is not complete (see tempfile)
	videoExt, statsExt = ".mp4", ".json"
)

// The files of a video.
const (
	kindSD    = "sd" // Stream.Video
	kindHD    = "hd" // Stream.FullHD
	kindSound = "sound"
)

// Store is a temporary copy on disk of the videos played lately. A video is
// saved while it plays, faster than it plays, and ffmpeg reads it from a server
// on this computer that gives what has arrived: pausing, moving and playing it
// again do not go through the network, and a short cut is not noticed.
//
// The videos not played for the longest are removed to stay within the limit.
// One that is left before it is complete is not kept, nor is one larger than
// maxVideoBytes, which plays from YouTube.
//
// A nil Store saves nothing.
type Store struct {
	dir    string
	limit  int64
	client *http.Client

	mu    sync.Mutex
	base  string // address of the server, empty until it is needed
	id    string // video being played
	saved Resolved
	files map[string]*download // of the video being played, by kind
}

// OpenStore returns the store, with up to limit bytes in it. It removes what
// is over the limit: everything when it is 0, and the store is then nil.
func OpenStore(limit int64) (*Store, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, "mixtui", "videos")
	if limit <= 0 {
		return nil, os.RemoveAll(dir)
	}
	return newStore(dir, limit)
}

func newStore(dir string, limit int64) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = stallTime
	s := &Store{dir: dir, limit: limit, client: &http.Client{Transport: transport}, files: map[string]*download{}}
	tempfile.RemoveStaleIn(dir, partPrefix)
	s.prune("", 0)
	return s, nil
}

// name is the start of the names of the files of a video. An id tells upper
// from lower case, which the disk of a Mac does not.
func (s *Store) name(id string) string {
	return filepath.Join(s.dir, hex.EncodeToString([]byte(id)))
}

func (s *Store) path(id, kind string) string { return s.name(id) + "." + kind + videoExt }

// size returns the size of a complete file, or 0 when it is not there.
func (s *Store) size(id, kind string) int64 {
	info, err := os.Stat(s.path(id, kind))
	if err != nil {
		return 0
	}
	return info.Size()
}

// Kept returns what Resolve returned for a video that can play whole from the
// disk at q. Its URLs may have expired.
func (s *Store) Kept(id string, q Quality) (Resolved, bool) {
	if s == nil {
		return Resolved{}, false
	}
	data, err := os.ReadFile(s.name(id) + statsExt)
	if err != nil {
		return Resolved{}, false
	}
	var r Resolved
	if json.Unmarshal(data, &r) != nil || !strings.HasPrefix(r.Stream.Video, "http") {
		return Resolved{}, false
	}
	for _, p := range s.parts(id, r.Stream, q) {
		if s.size(id, p.kind) == 0 {
			return Resolved{}, false
		}
	}
	return r, true
}

// has reports whether the picture of a video at q is on the disk.
func (s *Store) has(id string, st Stream, q Quality) bool {
	return s != nil && s.size(id, s.parts(id, st, q)[0].kind) > 0
}

// Forget removes a video that does not play.
func (s *Store) Forget(id string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id == id {
		s.release()
	}
	s.remove(id)
}

func (s *Store) remove(id string) {
	names, _ := filepath.Glob(s.name(id) + ".*")
	for _, name := range names {
		_ = os.Remove(name)
	}
}

// part is a file of a video, and where it comes from.
type part struct{ kind, url string }

// parts returns the picture to play at q and the sound, which are the same
// file in a combined stream. The picture for 1080p does for the others.
func (s *Store) parts(id string, st Stream, q Quality) []part {
	picture := part{kindSD, st.Video}
	if q > HD && st.FullHD != "" || s.size(id, kindHD) > 0 {
		picture = part{kindHD, st.FullHD}
	}
	sound := part{kindSound, st.Audio}
	if st.Audio == "" {
		sound = part{kindSD, st.Video}
	}
	if picture == sound {
		return []part{picture}
	}
	return []part{picture, sound}
}

// open returns the stream to give to ffmpeg to play a video at q: the one of
// the server, which starts to save it, or st when it is not saved.
func (s *Store) open(v Video, st Stream, q Quality) Stream {
	if s == nil || v.Live {
		return st
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != v.ID {
		s.release()
		s.id = v.ID
	}
	full := s.saved.Stream.FullHD
	s.saved = Resolved{Stream: st, Stats: v.Stats, Expires: st.Expiry()}
	if st.FullHD == "" {
		s.saved.Stream.FullHD = full // refused this time: it may work the next one
	}

	parts := s.parts(v.ID, st, q)
	s.drop(func(d *download) bool {
		return !d.complete() && !slices.ContainsFunc(parts, func(p part) bool { return p.kind == d.kind })
	})
	var total, missing int64
	sizes := make([]int64, len(parts))
	for i, p := range parts {
		sizes[i] = s.size(v.ID, p.kind)
		if sizes[i] == 0 {
			sizes[i] = contentLength(p.url)
			missing += sizes[i]
		}
		if sizes[i] == 0 {
			return st
		}
		total += sizes[i]
	}
	if total > min(maxVideoBytes, s.limit) || !s.listen() {
		return st
	}
	if missing > 0 {
		s.prune(v.ID, missing)
	}
	now := time.Now()
	_ = os.Chtimes(s.name(v.ID)+statsExt, now, now) // see prune
	for i, p := range parts {
		if !s.start(v.ID, p, sizes[i]) {
			return st
		}
	}
	address := func(p part) string { return s.base + v.ID + "/" + p.kind }
	return Stream{Video: address(parts[0]), Audio: address(parts[len(parts)-1])}
}

// start opens a file of the video being played, or starts to download it.
func (s *Store) start(id string, p part, size int64) bool {
	if d := s.files[p.kind]; d != nil {
		if d.size == size {
			d.setURL(p.url)
			return true
		}
		s.drop(func(o *download) bool { return o == d })
	}
	if f, err := os.Open(s.path(id, p.kind)); err == nil {
		s.files[p.kind] = savedDownload(p.kind, size, f)
		return true
	}
	f, err := os.OpenFile(tempfile.NameIn(s.dir, partPrefix, hex.EncodeToString([]byte(id))+"."+p.kind),
		os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return false
	}
	d := newDownload(p.kind, p.url, size, f, s.client)
	s.files[p.kind] = d
	go func() {
		if d.run() {
			s.finish(id, d)
		}
	}()
	return true
}

// finish gives a complete file its name.
func (s *Store) finish(id string, d *download) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != id || s.files[d.kind] != d {
		return // it was left just before
	}
	data, err := json.Marshal(s.saved)
	if err != nil || os.WriteFile(s.name(id)+statsExt, data, 0o600) != nil || os.Rename(d.f.Name(), s.path(id, d.kind)) != nil {
		return // it plays from the unfinished file, which is not kept
	}
	if d.kind == kindHD && s.saved.Stream.Audio != "" {
		// The larger picture takes the place of the other.
		s.drop(func(o *download) bool { return o.kind == kindSD })
		_ = os.Remove(s.path(id, kindSD))
	}
}

// leave ends the playback of a video: what is not complete is removed.
func (s *Store) leave() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.release()
}

func (s *Store) release() {
	s.drop(func(*download) bool { return true })
	if s.id != "" && slices.ContainsFunc(s.parts(s.id, s.saved.Stream, HD), func(p part) bool { return s.size(s.id, p.kind) == 0 }) {
		s.remove(s.id) // the sound without the picture, usually
	}
	s.id, s.saved = "", Resolved{}
}

// drop closes files of the video being played. The unfinished name does not
// exist anymore for those that are complete.
func (s *Store) drop(which func(*download) bool) {
	for kind, d := range s.files {
		if which(d) {
			d.close()
			if strings.HasPrefix(filepath.Base(d.f.Name()), partPrefix) {
				_ = os.Remove(d.f.Name())
			}
			delete(s.files, kind)
		}
	}
}

// prune removes the videos that have not been played for the longest, until
// there is room for need more bytes. The one with id stays.
func (s *Store) prune(id string, need int64) {
	type video struct {
		names []string
		size  int64
		used  time.Time
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	videos := map[string]*video{}
	total := need
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || strings.HasPrefix(e.Name(), partPrefix) {
			continue
		}
		total += info.Size()
		key, _, _ := strings.Cut(e.Name(), ".")
		if id != "" && key == filepath.Base(s.name(id)) {
			continue
		}
		v := videos[key]
		if v == nil {
			v = &video{}
			videos[key] = v
		}
		v.names = append(v.names, e.Name())
		v.size += info.Size()
		if info.ModTime().After(v.used) {
			v.used = info.ModTime()
		}
	}
	oldest := make([]*video, 0, len(videos))
	for _, v := range videos {
		oldest = append(oldest, v)
	}
	slices.SortFunc(oldest, func(a, b *video) int { return a.used.Compare(b.used) })
	for _, v := range oldest {
		if total <= s.limit {
			return
		}
		for _, name := range v.names {
			_ = os.Remove(filepath.Join(s.dir, name))
		}
		total -= v.size
	}
}

// listen starts the server, only for this computer and at an address that
// other programs cannot guess.
func (s *Store) listen() bool {
	if s.base != "" {
		return true
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false
	}
	root := "/" + rand.Text() + "/"
	s.base = "http://" + l.Addr().String() + root
	server := &http.Server{
		ErrorLog: log.New(io.Discard, "", 0), // it would be written over the screen
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			file, ok := strings.CutPrefix(r.URL.Path, root)
			id, kind, _ := strings.Cut(file, "/")
			s.mu.Lock()
			d := s.files[kind]
			ok = ok && d != nil && id == s.id
			s.mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			d.serve(w, r)
		}),
	}
	go func() { _ = server.Serve(l) }()
	return true
}

// contentLength is the size of the file of a stream URL, or 0 when it does not
// say: it is a playlist, which is not saved.
func contentLength(raw string) int64 {
	u, err := url.Parse(raw)
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(u.Query().Get("clen"), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// localEnv is the environment of an ffmpeg that reads from the server: a proxy
// set for the network must not get in the way.
func localEnv() []string {
	hosts := "127.0.0.1"
	if v := os.Getenv("no_proxy"); v != "" {
		hosts = v + "," + hosts
	}
	return append(os.Environ(), "no_proxy="+hosts)
}
