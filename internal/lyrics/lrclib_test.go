package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// fakeLRCLIB answers /get with get (404 when nil) and /search with search.
func fakeLRCLIB(t *testing.T, get *record, search []record) (*Client, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent")
		}
		switch r.URL.Path {
		case "/api/get":
			if get == nil {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"statusCode":404,"name":"TrackNotFound"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(get)
		case "/api/search":
			_ = json.NewEncoder(w).Encode(search)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient()
	c.BaseURL = srv.URL + "/api"
	return c, &calls
}

func TestFetchGet(t *testing.T) {
	c, calls := fakeLRCLIB(t, &record{SyncedLyrics: "[00:01.00]Hi", PlainLyrics: "Hi", Duration: 200}, nil)
	q := Query{Artist: "A", Title: "T", Album: "Al", Duration: 200}
	l, err := c.Fetch(context.Background(), q)
	if err != nil || len(l.Synced) != 1 || l.Source != SourceLRCLIB {
		t.Fatalf("got %+v, %v", l, err)
	}
	// Cached: not asked again.
	if _, err := c.Fetch(context.Background(), q); err != nil || calls.Load() != 1 {
		t.Errorf("asked %d times, err %v", calls.Load(), err)
	}
}

func TestFetchFallsBackToSearch(t *testing.T) {
	c, _ := fakeLRCLIB(t, nil, []record{
		{PlainLyrics: "plain only", Duration: 200},
		{SyncedLyrics: "[00:01.00]far", Duration: 260},
		{SyncedLyrics: "[00:01.00]close", Duration: 203},
	})
	l, err := c.Fetch(context.Background(), Query{Artist: "A", Title: "T (Official Video)", Duration: 200})
	if err != nil || len(l.Synced) != 1 || l.Synced[0].Text != "close" {
		t.Fatalf("got %+v, %v", l, err)
	}
}

func TestFetchDropsSyncOfAnotherLength(t *testing.T) {
	c, _ := fakeLRCLIB(t, nil, []record{{SyncedLyrics: "[00:01.00]words", Duration: 300}})
	l, err := c.Fetch(context.Background(), Query{Artist: "A", Title: "T", Duration: 200})
	if err != nil || l.Synced != nil || len(l.Plain) != 1 {
		t.Fatalf("got %+v, %v", l, err)
	}
}

func TestFetchNotFoundIsCached(t *testing.T) {
	c, calls := fakeLRCLIB(t, nil, nil)
	q := Query{Artist: "A", Title: "T"}
	if _, err := c.Fetch(context.Background(), q); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	asked := calls.Load()
	if _, err := c.Fetch(context.Background(), q); !errors.Is(err, ErrNotFound) || calls.Load() != asked {
		t.Errorf("err = %v, asked %d more times", err, calls.Load()-asked)
	}
}

func TestFetchNetworkErrorIsNotCached(t *testing.T) {
	c := NewClient()
	c.BaseURL = "http://127.0.0.1:1/api" // nothing listens there
	q := Query{Artist: "A", Title: "T"}
	if _, err := c.Fetch(context.Background(), q); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, _, ok := c.Cached(q); ok {
		t.Error("a network error was cached")
	}
}
