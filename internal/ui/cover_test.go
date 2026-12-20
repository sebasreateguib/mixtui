package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/motion"
)

// coverApp plays a song in a terminal with images. ffmpeg is a script that only
// waits.
func coverApp(t *testing.T) App {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t)
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	a.imagesSupported = true
	a.cover = newCoverState(true, true)
	t.Cleanup(func() { a.cover.player.Stop(); a.cover.video.Close() })
	return send(t, a, tea.WindowSizeMsg{Width: 140, Height: 45}, playingFrom("One", "Album"))
}

func playingFrom(name, album string) nowPlayingMsg {
	return nowPlayingMsg{Track: models.Track{Name: name, Artist: "Artist", Album: album, Duration: 100}, State: models.StatePlaying}
}

func TestArtworkModes(t *testing.T) {
	a := coverApp(t)
	for _, want := range []struct {
		photo, animated bool
		notice          string
	}{{true, false, "photo"}, {true, true, "animated"}, {false, false, "pixelated"}, {true, false, "photo"}} {
		a = send(t, a, press("i"))
		if a.config.PhotoArtwork != want.photo || a.config.AnimatedArtwork != want.animated || !strings.Contains(a.notice, want.notice) {
			t.Fatalf("want %+v, got %v %v %q", want, a.config.PhotoArtwork, a.config.AnimatedArtwork, a.notice)
		}
	}
	t.Setenv("PATH", "")
	a = send(t, a, press("i"))
	if a.config.PhotoArtwork || !strings.Contains(a.notice, "brew install ffmpeg") {
		t.Errorf("without ffmpeg: %q", a.notice)
	}
}

func TestAnimatedCover(t *testing.T) {
	a := send(t, coverApp(t), press("i"))
	if a.cover.key != "" {
		t.Fatal("it looks for a cover before it is asked to")
	}
	a = send(t, a, press("i"))
	key := motion.Key("Artist", "Album")
	if a.cover.key != key {
		t.Fatalf("key %q", a.cover.key)
	}

	a = send(t, a, coverFoundMsg{"another", "/old", nil})
	if a.cover.path != "" {
		t.Fatal("it shows the cover of another album")
	}
	a = send(t, a, coverFoundMsg{key, "/cover", nil})
	if a.cover.path != "/cover" || a.cover.shown {
		t.Fatalf("path %q, shown %v", a.cover.path, a.cover.shown)
	}
	a = send(t, a, coverEventMsg{Path: "/cover"})
	if !a.cover.shown {
		t.Fatal("it does not show")
	}

	// The next song of the album does not start it again, and another does.
	if a = send(t, a, playingFrom("Two", "Album")); !a.cover.shown {
		t.Error("the next song stopped it")
	}
	b := send(t, a, press("y"), press("y"), press("?"), press("esc"))
	if !b.cover.shown {
		t.Error("looking at YouTube stopped it")
	}
	a = send(t, a, playingFrom("Three", "Other"))
	if a.cover.shown || a.cover.path != "" || a.cover.key != motion.Key("Artist", "Other") {
		t.Errorf("another album: %+v", a.cover)
	}
	if a = send(t, a, coverEventMsg{Path: "/cover"}); a.cover.shown {
		t.Error("a late event brought it back")
	}

	// One that does not play leaves the photo, and is not tried again.
	key = a.cover.key
	a = send(t, a, coverFoundMsg{key, "/broken", nil}, coverEventMsg{Path: "/broken", Err: errors.New("x")})
	if a.cover.shown || a.cover.path != "" || a.cover.key != key {
		t.Errorf("a broken one: %+v", a.cover)
	}
	if a = send(t, a, press("i")); a.cover.key != "" {
		t.Error("the pixelated artwork still has a cover")
	}
}

// The photo of an album without animated cover says why it does not move.
func TestNoAnimatedCover(t *testing.T) {
	a := send(t, coverApp(t), press("i"), press("i"))
	for _, album := range []string{"Other", "Another"} {
		a = send(t, a, playingFrom("Two", album))
		a.notice = ""
		a = send(t, a, coverFoundMsg{a.cover.key, "", motion.ErrNone})
		if !strings.Contains(a.notice, "no animated cover") || a.artworkMode() != "photo, not animated" {
			t.Errorf("%s: notice %q, mode %q", album, a.notice, a.artworkMode())
		}
	}
	a.notice = ""
	if a = send(t, a, playingFrom("Three", "Another")); a.notice != "" {
		t.Errorf("notice %q for the next song of the album", a.notice)
	}
}

// Now Playing says how it shows the artwork.
func TestArtworkModeInPanel(t *testing.T) {
	a := coverApp(t)
	title := func() string {
		for _, l := range strings.Split(ansi.Strip(a.View()), "\n") {
			if strings.Contains(l, "Now Playing") {
				return l
			}
		}
		return ""
	}
	see := func(want string) {
		t.Helper()
		if l := title(); !strings.Contains(l, "─"+want+"─╮") {
			t.Errorf("want %q in %q", want, l)
		}
	}
	see("pixelated")
	a = send(t, a, press("i"))
	see("photo")
	a = send(t, a, press("i"))
	see("animated…")
	a = send(t, a, coverFoundMsg{a.cover.key, "/cover", nil}, coverEventMsg{Path: "/cover"})
	see("animated")
	a = send(t, a, playingFrom("Two", "Other"))
	see("animated…")
	a = send(t, a, coverFoundMsg{a.cover.key, "", motion.ErrNone})
	see("photo, not animated")
	a.imagesSupported = false
	a = send(t, a, playingFrom("Three", "Other"))
	if l := title(); strings.Contains(l, "pixelated") || strings.Contains(l, "photo") {
		t.Errorf("a terminal without images says %q", l)
	}
}
