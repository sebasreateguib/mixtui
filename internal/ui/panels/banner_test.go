package panels

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/models"
)

// Narrowest and shortest track lists that still have room for the banner.
const (
	bannerMinWidth  = bannerWidth + 2*bannerPadding + 2
	bannerMinHeight = 2 + 1 + 1 + bannerRows + minRowsWithBanner
)

func TestBannerArt(t *testing.T) {
	if len(banner) != 6 {
		t.Fatalf("banner has %d lines, want 6", len(banner))
	}
	for i, l := range banner {
		if w := ansi.StringWidth(l); w != bannerWidth {
			t.Errorf("banner line %d is %d cells wide, want %d", i, w, bannerWidth)
		}
		if got := ansi.Strip(shade(l)); got != l {
			t.Errorf("shade changed line %d: %q", i, got)
		}
	}
}

func TestBannerHeight(t *testing.T) {
	for _, c := range []struct {
		name          string
		width, height int
		want          int
	}{
		{"roomy", 80, 40, bannerRows},
		{"just fits", bannerMinWidth, bannerMinHeight, bannerRows},
		{"one column too narrow", bannerMinWidth - 1, 40, 0},
		{"one row too short", 80, bannerMinHeight - 1, 0},
		{"tiny", 10, 5, 0},
	} {
		if got := bannerHeight(c.width, c.height); got != c.want {
			t.Errorf("%s: bannerHeight(%d, %d) = %d, want %d", c.name, c.width, c.height, got, c.want)
		}
	}
}

func someTracks(n int) []models.Track {
	tracks := make([]models.Track, n)
	for i := range tracks {
		tracks[i] = models.Track{Name: fmt.Sprintf("Song %03d", i+1), Artist: "Artist", Album: "Album", Duration: 200}
	}
	return tracks
}

func plainLines(view string) []string {
	lines := strings.Split(view, "\n")
	for i, l := range lines {
		lines[i] = ansi.Strip(l)
	}
	return lines
}

// visibleSongs returns the songs shown, in order.
func visibleSongs(lines []string) []string {
	var songs []string
	for _, l := range lines {
		if i := strings.Index(l, "Song "); i >= 0 {
			songs = append(songs, l[i:i+len("Song 000")])
		}
	}
	return songs
}

func TestTrackListMakesRoomForTheBanner(t *testing.T) {
	for _, kind := range []string{"playlist", KindRadio} {
		const width, height = 80, 30
		tl := NewTrackList()
		tl.SetSize(width, height)
		tl.SetTracks(kind, "Mix", someTracks(100), "")

		rows := height - 3 - bannerRows
		if tl.cur.rows != rows {
			t.Fatalf("%s: %d rows for tracks, want %d", kind, tl.cur.rows, rows)
		}
		lines := plainLines(tl.View())
		if len(lines) != height {
			t.Fatalf("%s: view has %d lines, want %d", kind, len(lines), height)
		}
		if strings.Trim(lines[1], "│ ▐") != "" || !strings.Contains(lines[1+bannerTop], banner[0]) || !strings.Contains(lines[6+bannerTop], banner[5]) {
			t.Errorf("%s: banner not at the top:\n%s", kind, strings.Join(lines[:2+bannerRows], "\n"))
		}
		if strings.Contains(lines[1+bannerRows], "Song") || !strings.Contains(lines[2+bannerRows], "Song 001") {
			t.Errorf("%s: tracks do not start below the banner and the column titles:\n%s", kind, strings.Join(lines, "\n"))
		}
		if got := len(visibleSongs(lines)); got != rows {
			t.Errorf("%s: %d tracks shown, want %d", kind, got, rows)
		}

		// Paging and moving to the end keep the selection on screen, and the
		// last rows of the list are not hidden behind the bottom border.
		for _, key := range []string{"pgdown", "pgdown", "down", "pgup", "end"} {
			tl.HandleKey(key)
			lines = plainLines(tl.View())
			want := fmt.Sprintf("Song %03d", tl.SelectedIndex())
			songs := visibleSongs(lines)
			if len(songs) != rows || !strings.Contains(strings.Join(songs, ","), want) {
				t.Errorf("%s: after %s, %s is not among the %d shown: %v", kind, key, want, rows, songs)
			}
		}
		if songs := visibleSongs(lines); songs[len(songs)-1] != "Song 100" {
			t.Errorf("%s: last track not shown at the end: %v", kind, songs)
		}
	}
}

func TestTrackListHidesTheBannerWithoutRoom(t *testing.T) {
	for _, size := range [][2]int{{bannerMinWidth - 1, 40}, {80, bannerMinHeight - 1}} {
		tl := NewTrackList()
		tl.SetSize(size[0], size[1])
		tl.SetTracks("playlist", "Mix", someTracks(100), "")
		if want := size[1] - 3; tl.cur.rows != want {
			t.Errorf("%v: %d rows for tracks, want all %d", size, tl.cur.rows, want)
		}
		lines := plainLines(tl.View())
		if strings.Contains(strings.Join(lines, "\n"), "███") {
			t.Errorf("%v: banner shown without room for it", size)
		}
		if !strings.Contains(lines[2], "Song 001") {
			t.Errorf("%v: tracks do not start right below the column titles: %q", size, lines[2])
		}
	}
}

// The videos have the whole panel, whatever its size, and also after a list
// that had the banner.
func TestVideosHaveNoBanner(t *testing.T) {
	tl := NewTrackList()
	tl.SetSize(80, 30)
	for _, tracks := range [][]models.Track{nil, someTracks(100)} {
		tl.SetTracks("playlist", "Mix", someTracks(100), "")
		tl.SetTracks("youtube", "Mix", tracks, "Nothing")
		lines := plainLines(tl.View())
		if strings.Contains(strings.Join(lines, "\n"), "███") {
			t.Errorf("banner shown over %d videos", len(tracks))
		}
		if tl.cur.rows != 27 || len(visibleSongs(lines)) != min(27, len(tracks)) {
			t.Errorf("%d rows for %d videos, want 27", tl.cur.rows, len(tracks))
		}
	}
}

func TestFilterKeepsTheBanner(t *testing.T) {
	tl := NewTrackList()
	tl.SetSize(80, bannerMinHeight)
	tl.SetTracks("playlist", "Mix", someTracks(100), "")
	tl.SetFilter("Song", true)

	if tl.cur.rows != minRowsWithBanner {
		t.Errorf("%d rows for tracks while filtering, want %d", tl.cur.rows, minRowsWithBanner)
	}
	lines := plainLines(tl.View())
	if len(lines) != bannerMinHeight || !strings.Contains(lines[1+bannerTop], banner[0]) {
		t.Fatalf("banner gone while filtering:\n%s", strings.Join(lines, "\n"))
	}
	if got := len(visibleSongs(lines)); got != minRowsWithBanner {
		t.Errorf("%d tracks shown while filtering, want %d", got, minRowsWithBanner)
	}
}

func TestBannerIsCentered(t *testing.T) {
	const inner = 61
	for i, l := range renderBanner(inner)[bannerTop : bannerTop+len(banner)] {
		plain := ansi.Strip(l)
		if ansi.StringWidth(plain) != inner {
			t.Fatalf("line %d is %d cells wide, want %d", i, ansi.StringWidth(plain), inner)
		}
		if left := len(plain) - len(strings.TrimLeft(plain, " ")); left != (inner-bannerWidth)/2 {
			t.Errorf("line %d starts at column %d, want %d", i, left, (inner-bannerWidth)/2)
		}
	}
}
