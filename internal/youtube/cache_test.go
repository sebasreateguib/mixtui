package youtube

import (
	"fmt"
	"testing"
	"time"
)

func TestCacheNeverReturnsAStreamThatExpiresDuringTheVideo(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	c := NewCache()
	c.Put("aaaaaaaaaaa", Resolved{Stream: Stream{Video: "v"}, Expires: now.Add(time.Hour)}, now)

	if _, ok := c.Get("aaaaaaaaaaa", 240, now); !ok {
		t.Fatal("a stream good for an hour was not returned for a 4 minute video")
	}
	// 51 minutes of video and the 10 minute margin go past the hour.
	if _, ok := c.Get("aaaaaaaaaaa", 51*60, now); ok {
		t.Fatal("a stream that expires during the video was returned")
	}
	if c.Len() != 0 {
		t.Fatal("the stream that cannot be used was kept")
	}

	c.Put("bbbbbbbbbbb", Resolved{Expires: now.Add(time.Hour)}, now)
	if _, ok := c.Get("bbbbbbbbbbb", 0, now.Add(55*time.Minute)); ok {
		t.Fatal("a stream 5 minutes from expiring was returned")
	}
}

func TestCacheStaysSmall(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	c := NewCache()
	for i := range cacheSize + 10 {
		c.Put(fmt.Sprintf("%011d", i), Resolved{Expires: now.Add(6 * time.Hour)}, now)
		if i == 5 {
			c.Get(fmt.Sprintf("%011d", 0), 0, now) // used again: kept longer
		}
	}
	if c.Len() != cacheSize {
		t.Fatalf("%d videos kept, want %d", c.Len(), cacheSize)
	}
	if _, ok := c.Get(fmt.Sprintf("%011d", 1), 0, now); ok {
		t.Fatal("the least recently used video was kept")
	}

	// Adding a video drops those that expired, used or not.
	later := now.Add(7 * time.Hour)
	c.Put("ccccccccccc", Resolved{Expires: later.Add(time.Hour)}, later)
	if c.Len() != 1 {
		t.Fatalf("%d videos kept after the others expired", c.Len())
	}

	c.Put("ddddddddddd", Resolved{}, now) // no expiry known
	c.Drop("ccccccccccc")
	if c.Len() != 0 {
		t.Fatal("a stream without expiry was kept, or Drop did not drop")
	}
}

func TestStreamExpiry(t *testing.T) {
	u := func(expire string) string { return "https://r1.googlevideo.com/videoplayback?expire=" + expire + "&ip=1.2.3.4" }
	if got := (Stream{Video: u("2000"), Audio: u("1000")}).Expiry(); !got.Equal(time.Unix(1000, 0)) {
		t.Fatalf("expiry = %v, want the earliest", got)
	}
	for _, s := range []Stream{{Video: u("2000"), Audio: "https://x/no-expire"}, {Video: u("soon")}, {}} {
		if !s.Expiry().IsZero() {
			t.Errorf("%+v has an expiry", s)
		}
	}
}
