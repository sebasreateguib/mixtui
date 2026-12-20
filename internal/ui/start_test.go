package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
)

func startedWith(t *testing.T, mode string) App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "") // no cava
	a := NewApp(0, 0, config.Config{StartMode: mode}, config.History{}, nil, nil, false, false)
	t.Cleanup(a.Close)
	return send(t, a, tea.WindowSizeMsg{Width: 140, Height: 45})
}

func screen(a App) string { return ansi.Strip(a.View()) }

func TestAsksWhatToStartWith(t *testing.T) {
	for _, size := range [][2]int{{140, 45}, {80, 24}, {60, 16}, {40, 10}} {
		var m tea.Model = newStartScreen()
		m, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		lines := strings.Split(m.View(), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w != size[0] {
				t.Errorf("%v: a line of %d", size, w)
			}
		}
		if text := ansi.Strip(m.View()); size[1] >= 16 {
			for _, want := range []string{"What do you want to start with?", "Apple Music", "YouTube", "Radio"} {
				if !strings.Contains(text, want) {
					t.Errorf("%v: no %q", size, want)
				}
			}
		}
	}
	choose := func(keys ...string) string {
		var m tea.Model = newStartScreen()
		for _, k := range keys {
			m, _ = m.Update(press(k))
		}
		return m.(startScreen).chosen
	}
	for want, keys := range map[string][]string{
		config.StartMusic:   {"enter"},
		config.StartYouTube: {"down", "enter"},
		config.StartRadio:   {"k", "enter"},
		"":                  {"down", "esc"},
	} {
		if got := choose(keys...); got != want {
			t.Errorf("%v: chose %q, want %q", keys, got, want)
		}
		if want != "" && !IsStartMode(want) {
			t.Errorf("%q is not a mode", want)
		}
	}
	if IsStartMode("") || IsStartMode("podcasts") {
		t.Error("accepts an unknown mode")
	}
}

// Music stays closed until its library is wanted.
func TestMusicOpensOnlyWhenWanted(t *testing.T) {
	for _, c := range []struct {
		mode, leave string
		src         source
	}{
		{config.StartYouTube, "y", srcYouTube},
		{config.StartRadio, "b", srcRadio},
		{config.StartYouTube, "d", srcYouTube},
	} {
		a := startedWith(t, c.mode)
		if a.source() != c.src || a.music != musicClosed {
			t.Fatalf("%s: source %v, music %v", c.mode, a.source(), a.music)
		}
		a = send(t, a, press(" "), press("n"), press("+"), press("s"), press("r"))
		if a.music != musicClosed || !strings.Contains(a.notice, "Nothing is playing") {
			t.Errorf("%s: the playback keys: music %v, notice %q", c.mode, a.music, a.notice)
		}
		// From YouTube to the radio and back there is no need for it.
		a = send(t, a, press("y"), press("b"))
		if c.src == srcYouTube && a.music != musicOpening { // y left YouTube
			t.Errorf("%s: leaving did not open Music", c.mode)
		}

		a = send(t, startedWith(t, c.mode), press(c.leave))
		if a.music != musicOpening {
			t.Errorf("%s: %s did not open Music", c.mode, c.leave)
		}
		a = send(t, a, musicOpenedMsg{})
		if a.music != musicOpen {
			t.Errorf("%s: music %v once open", c.mode, a.music)
		}
	}
	a := send(t, startedWith(t, config.StartYouTube), press("b"))
	if a.source() != srcRadio || a.music != musicClosed {
		t.Errorf("going to the radio opened Music: %v", a.music)
	}
	if a := startedWith(t, config.StartMusic); a.source() != srcMusic || a.music != musicOpen {
		t.Errorf("Apple Music: source %v, music %v", a.source(), a.music)
	}
}

// An early answer, from before Music is open, does not stay on screen.
func TestLibraryArrivesOnceMusicIsOpen(t *testing.T) {
	a := send(t, startedWith(t, config.StartYouTube), press("y"),
		tracksMsg{ctx: trackContext{kind: kindLibrary}, err: errors.New("not open")})
	if !strings.Contains(screen(a), "Loading…") {
		t.Error("it does not say that it is loading")
	}
	a = send(t, a, musicOpenedMsg{}, tracksMsg{ctx: trackContext{kind: kindLibrary}, tracks: []models.Track{{Name: "A Song"}}})
	if !strings.Contains(screen(a), "A Song") {
		t.Error("the library is not shown")
	}
}

func TestWithoutMusicOrWithoutSongs(t *testing.T) {
	a := send(t, startedWith(t, config.StartRadio), press("b"), musicOpenedMsg{errors.New("could not open Apple Music")})
	if s := screen(a); !strings.Contains(s, "could not open Apple Music") || !strings.Contains(s, otherModes) {
		t.Error("it does not say what happened")
	}
	if a = send(t, a, press("R")); a.music != musicOpening {
		t.Error("R does not try again")
	}

	a = send(t, startedWith(t, config.StartMusic), tracksMsg{ctx: trackContext{kind: kindLibrary}})
	if !strings.Contains(screen(a), "Your library is empty") || !strings.Contains(screen(a), otherModes) {
		t.Error("an empty library does not say where to go")
	}
}

func TestChangeWhatItOpensWith(t *testing.T) {
	a := send(t, startedWith(t, config.StartMusic), press("m"))
	if a.popup != popupStart || !strings.Contains(screen(a), "Open mixtui with") {
		t.Fatal("m does not open the popup")
	}
	if b := send(t, a, press("down"), press("esc")); b.config.StartMode != config.StartMusic || b.popup != popupNone {
		t.Error("esc does not cancel")
	}
	m, cmd := send(t, a, press("down")).Update(press("enter"))
	a = m.(App)
	if a.config.StartMode != config.StartYouTube || a.source() != srcMusic {
		t.Errorf("mode %q, source %v", a.config.StartMode, a.source())
	}
	if cmd == nil {
		t.Fatal("not saved")
	}
}
