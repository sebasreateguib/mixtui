package panels

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/applemusictui/internal/models"
)

func TestCompactCount(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0", 999: "999", 1000: "1K", 8627: "8.6K", 76543: "76.5K", 765000: "765K", 999999: "999K",
		39900000: "39.9M", 1086508709: "1B", 2950000000: "2.9B",
	} {
		if got := CompactCount(n); got != want {
			t.Errorf("CompactCount(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestNowPlayingShowsVideoStats(t *testing.T) {
	n := NewNowPlayingPanel()
	n.SetSize(40, 30)
	np := models.NowPlaying{
		Track: models.Track{Name: "Story of My Life", Artist: "One Direction", Album: "YouTube", Format: "YouTube"},
		Video: models.VideoStats{
			Views: 1086508709, Likes: 8627131, Subscribers: 39900000,
			Uploaded: time.Date(2013, 11, 3, 0, 0, 0, 0, time.UTC),
		},
	}
	n.SetNowPlaying(np)
	view := ansi.Strip(n.View(0, false))
	for _, want := range []string{"39.9M subscribers", "1B views · 8.6M likes", "Nov 3, 2013"} {
		if !strings.Contains(view, want) {
			t.Errorf("Now Playing lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "▶ YouTube") {
		t.Error("the stats did not take the place of the badge")
	}

	// Before the video starts only the views from the search are known.
	np.Video = models.VideoStats{Views: 1234}
	n.SetNowPlaying(np)
	if view := ansi.Strip(n.View(0, false)); !strings.Contains(view, "YouTube") || !strings.Contains(view, "1.2K views") || strings.Contains(view, "likes") {
		t.Errorf("partial stats:\n%s", view)
	}
}
