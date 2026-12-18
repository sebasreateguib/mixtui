package ui

import (
	"testing"
	"time"

	"github.com/sebasreateguib/mixtui/internal/mediakeys"
	"github.com/sebasreateguib/mixtui/internal/models"
)

func TestMediaKeysFollowTheList(t *testing.T) {
	a := filledApp(t)
	now := time.Now()
	if a.takesMediaKeys(now) {
		t.Fatal("the keys are taken from a list of Music")
	}

	// A track of the library, played from the app.
	a = send(t, a, press("4"), press("enter"), nowPlayingMsg{Track: *a.tracks.Selected(), State: models.StatePlaying})
	if !a.hasContextualPlayback() || !a.takesMediaKeys(now) {
		t.Fatal("the keys are not taken while the list of the app plays")
	}
	for _, step := range []struct {
		key  mediakeys.Key
		want int
	}{{mediakeys.Next, 2}, {mediakeys.Next, 3}, {mediakeys.Previous, 2}} {
		if a = send(t, a, mediaKeyMsg(step.key)); a.playbackTrackIndex != step.want {
			t.Fatalf("track %d, want %d", a.playbackTrackIndex, step.want)
		}
	}

	// Music says it is paused while it changes tracks: the keys stay for a
	// moment, then go back to the system.
	a.nowPlaying.State = models.StatePaused
	if !a.takesMediaKeys(now.Add(time.Second)) {
		t.Fatal("a second press goes to Music")
	}
	if a.takesMediaKeys(now.Add(ownListGrace + time.Second)) {
		t.Fatal("the keys are taken while nothing plays")
	}
}

func TestMediaKeysChangeTheStation(t *testing.T) {
	a := onAir(send(t, radioApp(t), press("enter")), "")
	if !a.takesMediaKeys(time.Now()) {
		t.Fatal("the keys are not taken while a station plays")
	}
	if a = send(t, a, mediaKeyMsg(mediakeys.Next)); a.radio.status.Station != testStations[1] {
		t.Fatalf("station %q", a.radio.status.Station.Name)
	}
}
