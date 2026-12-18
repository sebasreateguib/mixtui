package youtube

import (
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/sebasreateguib/mixtui/internal/models"
)

const (
	// cacheSize is the most videos Cache keeps, a few kilobytes each.
	cacheSize = 30
	// expiryMargin is how long the URLs of a video must still work after
	// it would end if played now, for a pause or a seek.
	expiryMargin = 10 * time.Minute
)

// Resolved is what Resolve returns for a video, and when its URLs expire.
type Resolved struct {
	Stream  Stream
	Stats   models.VideoStats
	Expires time.Time
}

// Cache keeps what Resolve returned for the latest videos, so that playing
// one again starts at once. It is only in memory.
//
// It never returns a stream that would expire before its video ends, holds
// at most cacheSize videos, dropping the least recently used, and drops those
// that expired whenever one is added. It is not safe for concurrent use.
type Cache struct {
	entries []cacheEntry // most recently used first
}

type cacheEntry struct {
	id string
	r  Resolved
}

func NewCache() *Cache { return &Cache{} }

// Get returns the stream of a video of duration seconds, if it is kept and
// still works for the whole video.
func (c *Cache) Get(id string, duration float64, now time.Time) (Resolved, bool) {
	i := slices.IndexFunc(c.entries, func(e cacheEntry) bool { return e.id == id })
	if i < 0 {
		return Resolved{}, false
	}
	e := c.entries[i]
	need := time.Duration(max(0, duration)*float64(time.Second)) + expiryMargin
	if !now.Add(need).Before(e.r.Expires) {
		c.entries = slices.Delete(c.entries, i, i+1)
		return Resolved{}, false
	}
	copy(c.entries[1:i+1], c.entries[:i])
	c.entries[0] = e
	return e.r, true
}

// Put keeps r for a video. A stream with no known expiry is not kept.
func (c *Cache) Put(id string, r Resolved, now time.Time) {
	if r.Expires.IsZero() || !now.Before(r.Expires) {
		return
	}
	c.entries = slices.DeleteFunc(c.entries, func(e cacheEntry) bool {
		return e.id == id || !now.Before(e.r.Expires)
	})
	c.entries = slices.Insert(c.entries, 0, cacheEntry{id, r})
	if len(c.entries) > cacheSize {
		c.entries = slices.Delete(c.entries, cacheSize, len(c.entries))
	}
}

// Drop forgets a video, whose stream stopped working.
func (c *Cache) Drop(id string) {
	c.entries = slices.DeleteFunc(c.entries, func(e cacheEntry) bool { return e.id == id })
}

// Len is the number of videos kept.
func (c *Cache) Len() int { return len(c.entries) }

// Expiry returns when the URLs of s stop working, from their expire
// parameter: the earliest one. It is the zero time when one does not say.
func (s Stream) Expiry() time.Time {
	var first time.Time
	for _, raw := range []string{s.Video, s.Audio, s.FullHD} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			return time.Time{}
		}
		sec, err := strconv.ParseInt(u.Query().Get("expire"), 10, 64)
		if err != nil || sec <= 0 {
			return time.Time{}
		}
		if t := time.Unix(sec, 0); first.IsZero() || t.Before(first) {
			first = t
		}
	}
	return first
}
