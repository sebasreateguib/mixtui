package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/dj"
	"github.com/sebasreateguib/mixtui/internal/radio"
)

func djSongs() []dj.Song {
	var songs []dj.Song
	for i, t := range mixTracks() {
		t.ID = fmt.Sprintf("ID%02d", i+1)
		songs = append(songs, dj.Song{Track: t, Plays: i})
	}
	return songs
}

// djOn opens the DJ over a, with an AI chosen already.
func djOn(t *testing.T, a App) App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	a.config.DJ = config.DJ{Brain: "claude", Model: "haiku"}
	return send(t, a, press("d"), djLibraryMsg{songs: djSongs()})
}

// asked sends text and answers it with the songs at those places, from 1.
func asked(t *testing.T, a App, text, name string, places ...int) App {
	t.Helper()
	a = send(t, a, press(text), press("enter"))
	if a.dj.asking == nil {
		t.Fatal("nothing was asked")
	}
	a = send(t, a, djLibraryMsg{seq: a.dj.seq, songs: djSongs()})
	answer := dj.Answer{Message: "Here you go", Name: name, Ideas: []string{"más lento"}}
	for _, p := range places {
		answer.Songs = append(answer.Songs, p-1)
	}
	return send(t, a, djAnswerMsg{seq: a.dj.seq, songs: djSongs(), answer: answer, took: 4 * time.Second})
}

func TestDJAsksWhichAIFirst(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := send(t, filledApp(t), press("d"))
	if a.popup != popupDJ {
		t.Fatal("it did not ask which AI to use")
	}
	checkScreen(t, a)
	a = send(t, a, press("esc"), press("hola q"), press("enter"))
	if a.popup != popupDJ || a.dj.asking != nil || a.dj.pending == nil {
		t.Fatal("it asked an AI that was not chosen")
	}
	brains := a.djBrains()
	brains[0].Installed, brains[1].Installed = true, false
	a.dj.picker.Open(brains, "")
	a = send(t, a, press("m"), press("enter"))
	if a.config.DJ.Brain != "claude" || a.config.DJ.Model != "sonnet" {
		t.Fatalf("chosen: %+v", a.config.DJ)
	}
	if a.dj.asking == nil || a.dj.asking.request.text != "hola q" || a.popup != popupNone {
		t.Fatal("what was written was not asked")
	}
	a.stopAsking()
}

func TestDJMakesASet(t *testing.T) {
	a := djOn(t, filledApp(t))
	wantOn(t, a, "40 songs", "Vibes", "Past sets", "Your taste", "What are you up to?", "claude · haiku")
	a = send(t, a, press("algo"), press(" "), press("x"), press("enter"))
	if a.dj.asking.request.text != "algo x" {
		t.Fatalf("asked %q", a.dj.asking.request.text)
	}
	wantOn(t, a, "Reading your library")
	a = send(t, a, djLibraryMsg{seq: a.dj.seq, songs: djSongs()})
	wantOn(t, a, "40 songs, 780 plays", "Choosing the songs", "about 8 s left")
	if b := send(t, a, press("más"), press("enter")); len(b.dj.messages) != 1 {
		t.Fatal("two requests at once")
	}
	a = send(t, a, djAnswerMsg{seq: a.dj.seq, songs: djSongs(), took: 4 * time.Second,
		answer: dj.Answer{Message: "Va", Name: "Noche", Songs: []int{4, 2}, Ideas: []string{"más lento"}}})
	wantOn(t, a, "Noche", "2 songs", "Song05", "Song03", "enter play", "más lento", "press enter to play")
	if len(a.dj.sets) != 1 || a.dj.sets[0].Request != "algo x" || a.dj.sets[0].Songs[0].ID != "ID05" {
		t.Fatalf("sets: %+v", a.dj.sets[0])
	}
	if s := a.config.DJ.Seconds["claude · haiku"]; s != 4 {
		t.Fatalf("it learned %v s", s)
	}
	if a.playback.kind == kindSet {
		t.Fatal("the set started by itself")
	}

	// The next request knows what was said.
	r := a.djPrompt(djRequest{asked: "otra"})
	if a.dj.messages = append(a.dj.messages, djMessage{you: true}); len(r.Turns) != 1 {
		t.Fatalf("%d turns", len(r.Turns))
	}
	if r = a.djPrompt(djRequest{asked: "otra"}); len(r.Turns) != 2 || r.Turns[1].Set != "Noche" || len(r.Turns[1].Songs) != 2 {
		t.Fatalf("turns: %+v", r.Turns)
	}
}

func TestDJIdeasAndScroll(t *testing.T) {
	a := djOn(t, filledApp(t))
	a = send(t, a, tea.KeyMsg{Type: tea.KeyTab}, tea.KeyMsg{Type: tea.KeyTab})
	if got := a.dj.input.Value(); got != firstIdeas[1] {
		t.Fatalf("idea %q", got)
	}
	a = send(t, a, press("!"))
	if a.dj.idea != -1 || a.dj.input.Value() != firstIdeas[1]+"!" {
		t.Fatalf("after writing: %d %q", a.dj.idea, a.dj.input.Value())
	}
	a = send(t, a, press("esc"))
	for i := range 4 {
		a = asked(t, a, fmt.Sprint("set ", i), fmt.Sprint("Name", i), 1, 2, 3, 4, 5, 6, 7, 8)
	}
	if strings.Contains(checkScreen(t, a), "Hey!") {
		t.Fatal("the end is not shown")
	}
	for range 200 {
		a = send(t, a, tea.KeyMsg{Type: tea.KeyUp})
	}
	wantOn(t, a, "Hey!")
	a = send(t, a, tea.KeyMsg{Type: tea.KeyDown})
	if strings.Contains(checkScreen(t, a), "◉ Super DJ\n") && a.dj.scroll == 0 {
		t.Fatal("it went past the start")
	}
}

func TestDJCancelAndFailure(t *testing.T) {
	a := djOn(t, filledApp(t))
	a = send(t, a, press("algo"), press("enter"))
	old := a.dj.seq
	a = send(t, a, press("esc"))
	wantOn(t, a, "Canceled")
	a = send(t, a, djLibraryMsg{seq: old, songs: djSongs()}, djAnswerMsg{seq: old, songs: djSongs(), answer: dj.Answer{Name: "Late", Songs: []int{1}}})
	if len(a.dj.sets) != 0 || a.dj.asking != nil {
		t.Fatal("a canceled request made a set")
	}
	a = send(t, a, press("otra"), press("enter"))
	a = send(t, a, djAnswerMsg{seq: a.dj.seq, err: errors.New("Claude: you are not logged in")})
	wantOn(t, a, "you are not logged in.")
	a = send(t, a, press("y"), press("esc"), press("esc"), press("d")) // y goes to the box
	if a.dj.on || a.yt.on {
		t.Fatal("d did not go back to the library")
	}
}

// The songs are most of what a request costs: they do not go with a greeting.
func TestDJSmallTalk(t *testing.T) {
	a := djOn(t, filledApp(t))
	a = send(t, a, press("hola"), press("enter"))
	if !a.dj.asking.chat {
		t.Fatal("the library goes with a greeting")
	}
	wantOn(t, a, "Thinking")
	b := send(t, a, djAnswerMsg{seq: a.dj.seq, took: time.Second, answer: dj.Answer{Message: "Hola, ¿qué ponemos?"}})
	wantOn(t, b, "¿qué ponemos?")
	if b.dj.asking != nil || len(b.dj.sets) != 0 || len(b.config.DJ.Seconds) != 0 {
		t.Fatal("a greeting counted as a set")
	}
	// The DJ can ask for them.
	a = send(t, a, djAnswerMsg{seq: a.dj.seq, answer: dj.Answer{NeedsSongs: true}})
	if a.dj.asking == nil || a.dj.asking.chat {
		t.Fatal("it did not get the library")
	}
	wantOn(t, a, "Reading your library")
	a = send(t, a, djLibraryMsg{seq: a.dj.seq, songs: djSongs()})
	a = send(t, a, djAnswerMsg{seq: a.dj.seq, songs: djSongs(), answer: dj.Answer{Name: "Va", Songs: []int{1}}})
	if len(a.dj.sets) != 1 {
		t.Fatal("no set")
	}
}

// What is known of the song that plays goes with a question about it.
func TestDJKnowsWhatPlays(t *testing.T) {
	songs := djSongs()
	songs[9].Year, songs[9].Genre = 2026, "Pop"
	a := send(t, djOn(t, playingMix(t)), djLibraryMsg{songs: songs})
	if r := a.djPrompt(djRequest{asked: "x"}); r.Playing.Year != 2026 || r.Playing.Name != "Song10" {
		t.Fatalf("playing %+v", r.Playing)
	}
	a = send(t, a, press("esta cancion de que anio es?"), press("enter"))
	if !a.dj.asking.chat {
		t.Fatal("the library goes with a question about a song")
	}
	a = send(t, a, press("esc"))
	a.dj.ideas = []string{"Nocturna"} // not a word it knows
	a = send(t, a, tea.KeyMsg{Type: tea.KeyTab}, press("enter"))
	if a.dj.asking.chat {
		t.Fatal("an idea of the DJ goes without the library")
	}
	a.stopAsking()
}

// The list stays as it was sent while the library has the same songs.
func TestDJKeepsTheList(t *testing.T) {
	a := djOn(t, filledApp(t))
	songs := djSongs()
	first := a.djSongsFrom(songs)
	played := djSongs()
	played[3].Plays = 99
	if got := a.djSongsFrom(played); got[3].Plays != first[3].Plays {
		t.Fatal("a play changed the list")
	}
	if got := a.djSongsFrom(played[1:]); len(got) != len(songs)-1 {
		t.Fatal("the library changed and the list did not")
	}
	a.dj.list.at = time.Now().Add(-2 * djListLife)
	if got := a.djSongsFrom(played[1:]); got[2].Plays != 99 {
		t.Fatal("an old list is still in use")
	}
}

// Out of the box the keys are the ones of always.
func TestDJLeavesTheKeys(t *testing.T) {
	a := djOn(t, filledApp(t))
	a = send(t, a, press("q"), press("?"))
	if a.popup != popupNone || a.dj.input.Value() != "q?" {
		t.Fatal("the box lost a key")
	}
	a = send(t, a, press("esc"), press("esc"))
	if a.djWriting() {
		t.Fatal("esc did not leave the box")
	}
	wantOn(t, a, "Press / to write")
	if b := send(t, a, press("?")); b.popup != popupHelp {
		t.Fatal("no help")
	}
	if b := send(t, a, press("y")); !b.yt.on || b.dj.on {
		t.Fatal("y did not go to YouTube")
	}
	if b := send(t, a, press("b")); !b.radio.on || b.dj.on {
		t.Fatal("b did not go to the radio")
	}
	if b := send(t, a, press("/")); !b.djWriting() {
		t.Fatal("/ did not go to the box")
	}
	a = send(t, a, press("1"), press("down"), press("enter"))
	if a.dj.asking == nil || a.dj.asking.request.asked != vibes[1][1] || !a.dj.asking.request.button {
		t.Fatal("the vibe was not asked for")
	}
	a.stopAsking()
}

func TestPlayASet(t *testing.T) {
	a := send(t, playingMix(t), press("s")) // shuffled
	a = asked(t, djOn(t, a), "algo", "Noche", 30, 5, 20)
	if got := upNext(a); got[0] != "Song10" {
		t.Fatalf("Up Next changed before playing it: %v", got)
	}
	a = send(t, a, press("enter"))
	if got := upNext(a); !slices.Equal(got, []string{"Song30", "Song05", "Song20"}) {
		t.Fatalf("Up Next = %v", got)
	}
	a = send(t, a, playing(mixTracks()[29], 3, false))
	if got := a.setPlaying(a.lastSet()); got != 1 {
		t.Fatalf("playing %d of the set", got)
	}
	// It goes on by itself, in the order of the DJ.
	a = send(t, a, playing(mixTracks()[29], 199.5, false))
	if cmd := a.advanceCmd(time.Now().Add(time.Second)); cmd == nil || a.playbackTrackIndex != 2 {
		t.Fatalf("after the first song, %d", a.playbackTrackIndex)
	}
	a = send(t, a, playing(mixTracks()[4], 3, false))
	before := a.ownAt
	if b := send(t, a, press("enter")); b.playbackTrackIndex != 2 || b.ownAt != before {
		t.Fatal("enter started it over")
	}

	// After a restart it is taken over again.
	if p := a.config.Playing; p == nil || p.Kind != kindSet || p.Name != "Song05" {
		t.Fatalf("remembered %+v", p)
	}
	b := NewApp(140, 45, a.config, config.History{}, nil, []config.DJSet{*a.dj.sets[0]}, false, false)
	b = send(t, b, playing(mixTracks()[4], 30, false))
	if got := upNext(b); !slices.Equal(got, []string{"Song05", "Song20"}) {
		t.Fatalf("Up Next after a restart = %v", got)
	}
	c := NewApp(140, 45, a.config, config.History{}, nil, nil, false, false)
	if c = send(t, c, playing(mixTracks()[4], 30, false)); c.hasContext() {
		t.Fatal("it took over a set that is gone")
	}
}

func TestAddASetToUpNext(t *testing.T) {
	a := asked(t, djOn(t, playingMix(t)), "algo", "Noche", 30, 5)
	a = send(t, a, tea.KeyMsg{Type: tea.KeyCtrlA})
	if got := upNext(a); !slices.Equal(got[:5], []string{"Song10", "Song30", "Song05", "Song11", "Song12"}) {
		t.Fatalf("Up Next = %v", got)
	}
	if a.playbackTrackIndex != 10 {
		t.Fatalf("the current track is at %d", a.playbackTrackIndex)
	}
	// Each one is played from where it is: the set, or the playlist.
	if o := a.originOf(11); o != (origin{trackContext{kindSet, a.lastSet().ID}, 1}) {
		t.Fatalf("the first one of the set is from %+v", o)
	}
	if o := a.originOf(13); o != (origin{mix, 11}) {
		t.Fatalf("what followed is from %+v", o)
	}
	// Another one on top, and the library is read again meanwhile.
	a = send(t, a, tea.KeyMsg{Type: tea.KeyCtrlA})
	if o := a.originOf(15); o != (origin{mix, 11}) || len(a.dj.mixes) != 1 {
		t.Fatalf("after two: %+v, %d mixes", o, len(a.dj.mixes))
	}
	a.refresh()
	if len(a.playbackTracks()) != 44 {
		t.Fatalf("%d tracks after a refresh", len(a.playbackTracks()))
	}
	a = send(t, a, playing(mixTracks()[9], 199.5, false))
	if cmd := a.advanceCmd(time.Now().Add(time.Second)); cmd == nil || a.expected.Name != "Song30" {
		t.Fatalf("then comes %q", a.expected.Name)
	}

	// Over something that Music plays by itself.
	b := asked(t, djOn(t, filledApp(t)), "algo", "Noche", 30, 5)
	b = send(t, b, tea.KeyMsg{Type: tea.KeyCtrlA})
	if got := b.playbackTracks(); len(got) != 3 || !got[0].Same(b.nowPlaying.Track) || b.playbackTrackIndex != 1 {
		t.Fatalf("%d tracks, at %d", len(got), b.playbackTrackIndex)
	}
	// Not over the radio.
	c := asked(t, djOn(t, filledApp(t)), "algo", "Noche", 30)
	c.radio.status.State = radio.Playing
	if c = send(t, c, tea.KeyMsg{Type: tea.KeyCtrlA}); c.hasContext() || c.notice == "" {
		t.Fatal("the set was added to the radio")
	}
}

func TestPastSets(t *testing.T) {
	a := asked(t, djOn(t, filledApp(t)), "uno", "First", 1, 2)
	a = asked(t, a, "dos", "Second", 3)
	a = send(t, a, press("esc"), press("2"), press("down"), press("enter"))
	if a.lastSet().Name != "First" || !a.djWriting() {
		t.Fatalf("shown %s", a.lastSet().Name)
	}
	wantOn(t, a, "First", "Second")
	if a = send(t, a, press("enter")); a.playback != (trackContext{kindSet, a.lastSet().ID}) {
		t.Fatal("it does not play")
	}
	a = send(t, a, djSavedMsg{set: a.lastSet(), name: "First 2", count: 2})
	if a.dj.sets[1].Saved != "First 2" {
		t.Fatal("it forgot that it was saved")
	}
	wantOn(t, a, "✓ saved as playlist")
}

func TestDeleteASet(t *testing.T) {
	a := asked(t, djOn(t, filledApp(t)), "algo uno", "First", 1, 2)
	a = asked(t, a, "algo dos", "Second", 3, 4)
	a = send(t, a, press("enter"), playing(mixTracks()[2], 3, false)) // Second plays
	a = send(t, a, press("esc"), press("2"))
	wantOn(t, a, "Delete: x")

	b := send(t, a, press("x"))
	wantOn(t, b, "Delete Second?", "cannot be undone")
	for _, k := range []string{"n", "esc", "enter"} {
		if c := send(t, b, press(k)); len(c.dj.sets) != 2 {
			t.Fatalf("%s deleted it", k)
		}
	}
	if b = send(t, a, press("1"), press("x")); b.popup != popupNone {
		t.Fatal("x asks to delete out of the list")
	}

	m, cmd := send(t, a, press("x")).Update(press("y"))
	a = m.(App)
	runAll(cmd)
	if got := config.LoadDJSets(); len(got) != 1 || got[0].Name != "First" {
		t.Fatalf("saved sets: %+v", got)
	}
	if a.popup != popupNone || len(a.dj.sets) != 1 || a.lastSet().Name != "First" {
		t.Fatal("it was not deleted")
	}
	if it := a.dj.sides[djSets].Selected(); it == nil || it.Label != "First" {
		t.Fatalf("selected %+v", it)
	}
	// What plays goes on.
	a = send(t, a, playing(mixTracks()[2], 199.5, false))
	if cmd := a.advanceCmd(time.Now().Add(time.Second)); cmd == nil || a.expected.Name != "Song04" {
		t.Fatalf("then comes %q", a.expected.Name)
	}
	wantOn(t, a, "First")

	a = send(t, a, press("x"), press("y"), press("x"))
	if len(a.dj.sets) != 0 || a.popup != popupNone || a.lastSet() != nil {
		t.Fatal("the last one was not deleted")
	}
	wantOn(t, a, "No sets yet")
}

func TestDJFillsTheTerminal(t *testing.T) {
	a := asked(t, djOn(t, filledApp(t)), strings.Repeat("a very long request ", 12), "A name that is rather long for a set 日本語", 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
	asking := send(t, a, press("algo"), press("enter"))
	asking = send(t, asking, djLibraryMsg{seq: asking.dj.seq, songs: djSongs()})
	picking := send(t, a, tea.KeyMsg{Type: tea.KeyCtrlG})
	deleting := send(t, a, press("esc"), press("2"), press("x"))
	for name, a := range map[string]App{"set": a, "asking": asking, "picking": picking, "deleting": deleting} {
		for _, size := range [][2]int{{60, 16}, {61, 17}, {80, 24}, {99, 40}, {100, 30}, {140, 45}, {220, 70}} {
			a = send(t, a, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			lines := strings.Split(a.View(), "\n")
			if len(lines) != size[1] {
				t.Fatalf("%s, %v: %d lines", name, size, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w != size[0] {
					t.Fatalf("%s, %v: line %d is %d wide", name, size, i, w)
				}
			}
		}
	}
	asking.stopAsking()
}
