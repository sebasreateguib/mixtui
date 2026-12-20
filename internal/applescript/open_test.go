package applescript

import (
	"errors"
	"testing"

	"github.com/sebasreateguib/mixtui/internal/models"
)

// Until Open, nothing may reach Music: asking it anything opens it.
func TestNothingReachesMusicBeforeOpen(t *testing.T) {
	if opened.Load() {
		t.Fatal("Music counts as open from the start")
	}
	_, playing := GetNowPlaying()
	_, playlists := GetPlaylists()
	_, tracks := GetTracks("library", "")
	_, library := GetLibrary()
	_, _, context := GetCurrentContext()
	for name, err := range map[string]error{
		"GetNowPlaying": playing, "GetPlaylists": playlists, "GetTracks": tracks, "GetCurrentContext": context,
		"GetLibrary": library, "PlayPause": PlayPause(), "Pause": Pause(), "SetVolume": SetVolume(10),
	} {
		if err == nil {
			t.Errorf("%s reached Music", name)
		}
	}
	if !errors.Is(tracks, ErrNotOpen) {
		t.Errorf("GetTracks: %v", tracks)
	}
	if np, _ := GetNowPlaying(); np.State != models.StateStopped {
		t.Errorf("state = %q", np.State)
	}
	if playerMonitor.cmd != nil {
		t.Error("the monitor was started")
	}
}
