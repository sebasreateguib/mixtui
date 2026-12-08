package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/lyrics"
)

const testLRC = "[00:05.00]First line\n[00:15.00]Second line\n[00:40.00]Third line"

// withLyrics shows the lyrics of the track that plays, as if LRCLIB had
// answered with l.
func withLyrics(t *testing.T, a App, l lyrics.Lyrics, err error) App {
	t.Helper()
	a = send(t, a, press("L"))
	if !a.lyrics.on || !a.lyrics.loading || a.lyrics.key == "" {
		t.Fatalf("L did not look for the lyrics: %+v", a.lyrics)
	}
	return send(t, a, lyricsMsg{key: a.lyrics.key, lyrics: l, err: err})
}

func TestLyricsFollowTheSong(t *testing.T) {
	a := withLyrics(t, filledApp(t), lyrics.FromText(testLRC, "", lyrics.SourceLRCLIB), nil)
	// filledApp plays at 20 s: the second line.
	if got := a.currentLyricsLine(); got != 1 {
		t.Fatalf("current line %d, want 1", got)
	}
	view := ansi.Strip(a.View())
	for _, want := range []string{"Lyrics", "Second line", "synced · LRCLIB"} {
		if !strings.Contains(view, want) {
			t.Errorf("the screen does not show %q", want)
		}
	}
	// The lyrics take the place of Up Next, and the tracks stay.
	const tracks, upNext = "Tracks - All Songs", "Up Next"
	if !strings.Contains(view, tracks) {
		t.Error("the tracks are hidden")
	}
	if strings.Contains(view, upNext) {
		t.Error("Up Next is still shown")
	}
	a = send(t, a, press("L"))
	if view := ansi.Strip(a.View()); a.lyrics.on || !strings.Contains(view, upNext) {
		t.Error("L did not bring Up Next back")
	}
}

// On narrow terminals Up Next is only shown while focused: L focuses it.
func TestLyricsOnNarrowTerminals(t *testing.T) {
	a := send(t, filledApp(t), tea.WindowSizeMsg{Width: 90, Height: 30})
	a = withLyrics(t, a, lyrics.FromText(testLRC, "", "x"), nil)
	if a.focus != panelQueue || !a.lyricsShown() {
		t.Fatalf("focus %v, shown %v", a.focus, a.lyricsShown())
	}
	if view := ansi.Strip(a.View()); !strings.Contains(view, "Second line") {
		t.Error("the lyrics are not on screen")
	}
}

func TestLyricsOfAnotherTrackAreIgnored(t *testing.T) {
	a := send(t, filledApp(t), press("L"))
	a = send(t, a, lyricsMsg{key: "another song", lyrics: lyrics.FromText(testLRC, "", "x")})
	if !a.lyrics.loading || a.lyrics.lyrics.Found() {
		t.Errorf("lyrics of another track were shown: %+v", a.lyrics)
	}
}

func TestLyricsMessages(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{lyrics.ErrNotFound, "No lyrics found"},
		{errors.New("offline"), "Could not get the lyrics"},
	} {
		a := withLyrics(t, filledApp(t), lyrics.Lyrics{}, tc.err)
		if view := ansi.Strip(a.View()); !strings.Contains(view, tc.want) {
			t.Errorf("%v: the screen does not say %q", tc.err, tc.want)
		}
	}
}

func TestPlainLyricsScroll(t *testing.T) {
	var verses []string
	for i := range 200 {
		verses = append(verses, "verse "+strings.Repeat("la ", i%7))
	}
	a := withLyrics(t, filledApp(t), lyrics.FromText("", strings.Join(verses, "\n"), "x"), nil)
	a = send(t, a, press("5"), press("down"), press("down"))
	if a.lyrics.top != 2 {
		t.Errorf("top %d after two downs", a.lyrics.top)
	}
	a = send(t, a, press("G"))
	// The verses are short: a row each, the last one at the bottom.
	if _, h := a.lyricsSize(); a.lyrics.top == 0 || a.lyrics.top+h-2 != len(verses) {
		t.Errorf("G went to %d", a.lyrics.top)
	}
	a = send(t, a, press("g"))
	if a.lyrics.top != 0 {
		t.Errorf("g went to %d", a.lyrics.top)
	}
}

// Opening a list shows its tracks, and the lyrics stay in place of Up Next.
func TestOpeningAListKeepsTheLyrics(t *testing.T) {
	a := withLyrics(t, filledApp(t), lyrics.FromText(testLRC, "", "x"), nil)
	a = send(t, a, press("1"), press("enter"))
	if !a.lyricsShown() {
		t.Error("the lyrics were hidden")
	}
}

func TestLyricsViewFillsTheTerminal(t *testing.T) {
	synced := withLyrics(t, filledApp(t), lyrics.FromText(testLRC, "", "x"), nil)
	plain := withLyrics(t, filledApp(t), lyrics.FromText("", strings.Repeat("a rather long line of the song that wraps\n", 60), "x"), nil)
	youtube := send(t, synced, press("y"))
	for name, a := range map[string]App{"synced": synced, "plain": plain, "youtube": youtube} {
		for _, k := range []string{"4", "5", "1"} {
			a := send(t, a, press(k))
			for w := 20; w <= 200; w += 7 {
				for h := 6; h <= 70; h += 4 {
					a := send(t, a, tea.WindowSizeMsg{Width: w, Height: h})
					lines := strings.Split(a.View(), "\n")
					if len(lines) != h {
						t.Fatalf("%s, key %s, %dx%d: %d lines", name, k, w, h, len(lines))
					}
					for i, l := range lines {
						if got := ansi.StringWidth(l); got != w {
							t.Fatalf("%s, key %s, %dx%d: line %d is %d wide: %q", name, k, w, h, i, got, ansi.Strip(l))
						}
					}
				}
			}
		}
	}
}

func TestLyricsCacheIsNeverStale(t *testing.T) {
	a := filledApp(t)
	check := func(name string) {
		t.Helper()
		fresh := a
		fresh.cache = &viewCache{}
		if a.View() != fresh.View() {
			t.Errorf("%s: the cached screen is stale", name)
		}
	}
	a = send(t, a, press("L"))
	check("loading")
	a = send(t, a, lyricsMsg{key: a.lyrics.key, lyrics: lyrics.FromText(testLRC, "", "x")})
	check("received")
	a = send(t, a, nowPlayingMsg{Track: a.nowPlaying.Track, State: a.nowPlaying.State, Position: 45, Volume: 70})
	check("next line")
	a = send(t, a, press("4"))
	check("unfocused")
	a = send(t, a, tea.WindowSizeMsg{Width: 90, Height: 30})
	check("resized")
}
