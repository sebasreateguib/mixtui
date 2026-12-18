package radio

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type closeBuffer struct{ bytes.Buffer }

func (*closeBuffer) Close() error { return nil }

func TestGainWriter(t *testing.T) {
	dst, started, gain := &closeBuffer{}, 0, 0.5
	g := &gainWriter{dst: dst, gain: func() float64 { return gain }, onFirst: func() { started++ }}
	// 1000, -1000 and 32767, with the second sample cut in two writes.
	sound := []byte{0xe8, 0x03, 0x18, 0xfc, 0xff, 0x7f}
	for _, b := range [][]byte{sound[:3], sound[3:]} {
		if n, err := g.Write(b); n != len(b) || err != nil {
			t.Fatal(n, err)
		}
	}
	if want := []byte{0xf4, 0x01, 0x0c, 0xfe, 0x00, 0x40}; !bytes.Equal(dst.Bytes(), want) || started != 1 {
		t.Fatalf("% x, started %d", dst.Bytes(), started)
	}
	if !bytes.Equal(sound, []byte{0xe8, 0x03, 0x18, 0xfc, 0xff, 0x7f}) {
		t.Fatal("the sound it was given changed")
	}
}

// The sound of a station never reaches ffmpeg as something that opens files.
func TestDecoderArgs(t *testing.T) {
	for _, s := range []opened{{body: http.NoBody}, {url: "http://x.example/a.m3u8"}} {
		args := strings.Join(decoderArgs(s), " ")
		if !strings.Contains(args, "-protocol_whitelist") || strings.Contains(args, "file") {
			t.Errorf("args = %s", args)
		}
	}
}

func TestPlayerStates(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)

	p := NewPlayer()
	if p.Status().Active() {
		t.Fatal("active before playing")
	}
	s := Station{Name: "One", URL: srv.URL}
	p.Play(s)
	if st := p.Status(); st.State != Loading || st.Station != s || st.Volume != 80 {
		t.Fatalf("%+v", st)
	}
	p.TogglePause()
	if st := p.Status(); st.State != Paused || st.Station != s {
		t.Fatalf("%+v", st)
	}
	p.Pause() // stays paused
	p.TogglePause()
	if st := p.Status(); st.State != Loading {
		t.Fatalf("%+v", st)
	}
	p.SetVolume(130)
	p.Close()
	if st := p.Status(); st.Active() || st.Volume != 100 || st.Station != (Station{}) {
		t.Fatalf("%+v", st)
	}
}

// What an earlier station still says does not touch the one that plays.
func TestLateUpdatesAreIgnored(t *testing.T) {
	p := NewPlayer()
	old := &run{cancel: func() {}}
	p.run, p.state = &run{cancel: func() {}}, Loading
	p.update(old, func() { p.title = "old" })
	if p.title != "" {
		t.Fatal("the title of another station")
	}
}

// TestLiveRadio plays real stations, muted. It needs ffmpeg, the network and
// an audio output: RADIO_LIVE_TEST=1 go test -v -run Live ./internal/radio
func TestLiveRadio(t *testing.T) {
	if os.Getenv("RADIO_LIVE_TEST") == "" {
		t.Skip("set RADIO_LIVE_TEST=1 to run it")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stations, err := Stations(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	hls, err := Stations(ctx, Query{Name: "groove salad"})
	if err != nil {
		t.Fatal(err)
	}
	stations = append(stations[:min(24, len(stations))], hls...)

	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	var mu sync.Mutex
	played := 0
	for _, s := range stations {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			p := NewPlayer()
			defer p.Close()
			p.SetVolume(0)
			start := time.Now()
			p.Play(s)
			for p.Status().State == Loading && time.Since(start) < 20*time.Second {
				time.Sleep(20 * time.Millisecond)
			}
			st, opening := p.Status(), time.Since(start)
			why := ""
			if st.State == Playing {
				// Not all of them say what they are playing.
				for since := time.Now(); st.State == Playing && st.Title == "" && time.Since(since) < 4*time.Second; st = p.Status() {
					time.Sleep(20 * time.Millisecond)
				}
			} else {
				select {
				case f := <-p.Failures():
					why = f.Err.Error()
				default:
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if st.State == Playing {
				played++
			}
			t.Logf("%-32.32s %-5s state %d, opened in %4d ms, title %q %s", s.Name, s.Codec, st.State, opening.Milliseconds(), st.Title, why)
		}()
	}
	wg.Wait()
	if t.Logf("%d of %d played", played, len(stations)); played < len(stations)*3/4 {
		t.Fail()
	}
}
