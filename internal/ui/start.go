package ui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/applescript"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
)

var startOptions = []panels.StartOption{
	{Mode: config.StartMusic, Title: "Apple Music", Text: "your library and playlists"},
	{Mode: config.StartYouTube, Title: "YouTube", Text: "search and watch videos"},
	{Mode: config.StartRadio, Title: "Radio", Text: "stations from all over the world"},
}

// IsStartMode reports whether mode is one the player can open with.
func IsStartMode(mode string) bool {
	for _, o := range startOptions {
		if o.Mode == mode {
			return true
		}
	}
	return false
}

// --- The question of the first time ---

// startScreen asks what to open with, before the player.
type startScreen struct {
	picker        panels.StartPicker
	width, height int
	chosen        string
}

func newStartScreen() startScreen { return startScreen{picker: panels.NewStartPicker(startOptions)} }

// AskStartMode asks what to open with. It returns "" if the user leaves.
func AskStartMode() (string, error) {
	m, err := tea.NewProgram(newStartScreen(), tea.WithAltScreen()).Run()
	if err != nil {
		return "", err
	}
	return m.(startScreen).chosen, nil
}

func (s startScreen) Init() tea.Cmd { return nil }

func (s startScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch key := msg.String(); key {
		case "ctrl+c", "esc", "q":
			return s, tea.Quit
		case "enter":
			s.chosen = s.picker.Selected().Mode
			return s, tea.Quit
		default:
			s.picker.HandleKey(key)
		}
	}
	return s, nil
}

func (s startScreen) View() string {
	if s.width == 0 || s.height == 0 {
		return ""
	}
	return panels.Canvas(s.picker.Screen(s.width, s.height))
}

// --- The popup ---

func (a *App) openStartPicker() {
	a.popup = popupStart
	mode := a.config.StartMode
	if mode == "" {
		mode = config.StartMusic
	}
	a.start.Open(mode)
}

func (a *App) handleStartKey(key string) tea.Cmd {
	switch key {
	case "esc", "q", "m":
		a.popup = popupNone
	case "enter":
		a.popup = popupNone
		o := a.start.Selected()
		a.setNotice("mixtui will open with " + o.Title)
		if o.Mode == a.config.StartMode {
			return nil
		}
		a.config.StartMode = o.Mode
		return a.saveConfig()
	default:
		a.start.HandleKey(key)
	}
	return nil
}

// --- Opening Music ---

// otherModes goes with the messages of a library with nothing to show.
const otherModes = "y for YouTube, b for the radio"

// musicState is whether the app talks to Music. It does not until its library
// is wanted: who only uses YouTube or the radio may not even have one.
type musicState int

const (
	musicOpen musicState = iota
	musicClosed
	musicOpening
	musicFailed
)

type musicOpenedMsg struct{ err error }

// openMusic opens Music, unless it is, to show the library.
func (a *App) openMusic() tea.Cmd {
	if a.music == musicOpen || a.music == musicOpening {
		return nil
	}
	a.music = musicOpening
	a.setNotice("Starting Apple Music…")
	a.loaded = false
	a.tracks.SetLoading(a.context.kind, a.context.title())
	return func() tea.Msg { return musicOpenedMsg{applescript.Open(context.Background())} }
}

func (a *App) receiveMusicOpened(msg musicOpenedMsg) tea.Cmd {
	if msg.err != nil {
		a.MusicFailed(msg.err)
		return nil
	}
	a.music = musicOpen
	a.notice = ""
	return a.fetchMusic()
}

// MusicFailed shows that Music could not be opened. The rest of the player
// works without it.
func (a *App) MusicFailed(err error) {
	a.music = musicFailed
	a.loaded = true
	a.tracks.SetTracks(a.context.kind, a.context.title(), nil, err.Error()+" - R to retry\n"+otherModes)
	for i := range a.sides {
		a.sides[i].SetItems(nil)
	}
}

// fetchMusic asks Music for everything the player shows.
func (a App) fetchMusic() tea.Cmd {
	return tea.Batch(
		fetchNowPlaying(),
		fetchPlaylists(),
		fetchUniqueStrings("artists"),
		fetchUniqueStrings("albums"),
		a.fetchContext(),
		fetchQueue(a.queueSeq),
	)
}

// fetchContext asks for the tracks of the list on screen.
func (a App) fetchContext() tea.Cmd {
	if a.context.kind == kindSearch {
		return searchLibrary(a.context.value)
	}
	return fetchTracks(a.context)
}

// withoutMusic reports whether Music is not open, and tells it: the keys of the
// playback have nothing to act on.
func (a *App) withoutMusic() bool {
	switch a.music {
	case musicOpen:
		return false
	case musicOpening:
		a.setNotice("Starting Apple Music…")
	default:
		a.setNotice("Nothing is playing")
	}
	return true
}
