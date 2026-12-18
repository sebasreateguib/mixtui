package radio

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// icyBlock is a title as it goes inside a stream.
func icyBlock(text string) []byte {
	n := (len(text) + 15) / 16
	return append([]byte{byte(n)}, append([]byte(text), make([]byte, n*16-len(text))...)...)
}

func TestIcyReaderTakesTheTitlesOut(t *testing.T) {
	var src bytes.Buffer
	src.WriteString("aaaaaaaa")
	src.Write(icyBlock("StreamTitle='Toto - Africa';StreamUrl='';"))
	src.WriteString("bbbbbbbb")
	src.WriteByte(0) // the same title
	src.WriteString("cccc")

	for name, r := range map[string]io.Reader{
		"at once":     bytes.NewReader(src.Bytes()),
		"byte a byte": iotest.OneByteReader(bytes.NewReader(src.Bytes())),
	} {
		var titles []string
		got, err := io.ReadAll(&icyReader{src: r, interval: 8, left: 8, onTitle: func(s string) { titles = append(titles, s) }})
		if err != nil || string(got) != "aaaaaaaabbbbbbbbcccc" {
			t.Errorf("%s: sound = %q, %v", name, got, err)
		}
		if len(titles) != 1 || titles[0] != "Toto - Africa" {
			t.Errorf("%s: titles = %q", name, titles)
		}
	}
}

func TestParseTitle(t *testing.T) {
	for block, want := range map[string]string{
		"StreamTitle='Guns N' Roses - Don't Cry';StreamUrl='http://x';\x00\x00":       "Guns N' Roses - Don't Cry",
		"StreamTitle='Beyonc\xe9 - Halo';":                                            "Beyoncé - Halo", // Latin-1
		"StreamTitle='\x1b]0;hi\x07Song';":                                            "]0;hiSong",
		"StreamTitle=' - ';":                                                          "",
		"StreamTitle='';":                                                             "",
		`StreamTitle='Olivia Dean - text="So Easy" song_spot="M" length="00:04:15"';`: "Olivia Dean - So Easy",
		"StreamTitle='cut":                                                            "cut",
	} {
		if got, ok := parseTitle([]byte(block)); !ok || got != want {
			t.Errorf("%q: %q, %v", block, got, ok)
		}
	}
	if _, ok := parseTitle([]byte("StreamUrl='x';")); ok {
		t.Error("a block without a title has one")
	}
}

func TestSplitTitle(t *testing.T) {
	for title, want := range map[string][2]string{
		"Toto - Africa":            {"Toto", "Africa"},
		"a-ha - Take On Me":        {"a-ha", "Take On Me"},
		"Artist - Song - Remix":    {"Artist", "Song - Remix"},
		"The news":                 {"", "The news"},
		"https://dancewave.online": {"", "https://dancewave.online"},
	} {
		if a, s := SplitTitle(title); a != want[0] || s != want[1] {
			t.Errorf("%q: %q, %q", title, a, s)
		}
	}
}

func TestOpen(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	serve := func(path, kind, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", kind)
			fmt.Fprint(w, body)
		})
	}
	serve("/live", "audio/mpeg", "sound")
	serve("/list.pls", "audio/x-scpls", "[playlist]\nNumberOfEntries=1\nFile1="+srv.URL+"/live\n")
	serve("/list.m3u", "text/plain", "#EXTM3U\n#EXTINF:-1,Radio\nlive\n")
	serve("/hls.m3u8", "application/vnd.apple.mpegurl", "#EXTM3U\n#EXT-X-VERSION:3\nchunk.ts\n")
	serve("/file.m3u", "audio/x-mpegurl", "file:///etc/passwd\n")
	serve("/loop.m3u", "audio/x-mpegurl", "loop.m3u\n")
	mux.HandleFunc("/titles", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Icy-MetaData") != "1" {
			t.Error("the titles were not asked for")
		}
		w.Header().Set("Icy-Metaint", "5")
		fmt.Fprintf(w, "sound%smore", icyBlock("StreamTitle='A - B';"))
	})

	title := ""
	for path, want := range map[string]string{"/live": "sound", "/list.pls": "sound", "/list.m3u": "sound", "/titles": "soundmore"} {
		s, err := open(context.Background(), srv.URL+path, func(t string) { title = t })
		if err != nil || s.body == nil {
			t.Errorf("%s: %+v, %v", path, s, err)
			continue
		}
		if got, _ := io.ReadAll(s.body); string(got) != want {
			t.Errorf("%s: %q", path, got)
		}
		s.body.Close()
	}
	if title != "A - B" {
		t.Errorf("title = %q", title)
	}
	if s, err := open(context.Background(), srv.URL+"/hls.m3u8", nil); err != nil || s.url != srv.URL+"/hls.m3u8" {
		t.Errorf("HLS: %+v, %v", s, err)
	}
	for _, path := range []string{"/file.m3u", "/loop.m3u", "/none"} {
		if s, err := open(context.Background(), srv.URL+path, nil); err == nil {
			t.Errorf("%s: opened %+v", path, s)
		}
	}
}

// Servers that do not speak proper HTTP are left to ffmpeg.
func TestOpenOldServer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = c.Read(make([]byte, 1024))
		_, _ = io.WriteString(c, "ICY 200 OK\r\nicy-name:Old\r\n\r\nsound")
	}()
	address := "http://" + l.Addr().String() + "/"
	if s, err := open(context.Background(), address, nil); err != nil || s.url != address {
		t.Fatalf("%+v, %v", s, err)
	}
}

// A station that goes silent without closing does not hang.
func TestStallReader(t *testing.T) {
	src, w := io.Pipe()
	defer w.Close()
	r := newStallReader(src, 20*time.Millisecond)
	go func() { _, _ = io.Copy(w, strings.NewReader("ab")) }()
	got, err := io.ReadAll(r)
	if err == nil || string(got) != "ab" {
		t.Fatalf("%q, %v", got, err)
	}
}
