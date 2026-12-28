package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

var helpBindings = []panels.Binding{
	{Text: "Panels"},
	{Key: "1 - 5", Text: "Focus a panel"},
	{Key: "h l ← → tab", Text: "Previous / next panel"},
	{Key: "enter", Text: "Open the selection / play the track"},
	{Key: "esc", Text: "Back to the list on the left"},
	{},
	{Text: "Lists"},
	{Key: "j k ↓ ↑", Text: "Move"},
	{Key: "pgdn pgup", Text: "Move a page (also ctrl+d, ctrl+u)"},
	{Key: "g G", Text: "First / last"},
	{Key: "c", Text: "Go to the track that is playing"},
	{Key: "f", Text: "Filter the tracks (in Tracks)"},
	{},
	{Text: "Playback"},
	{Key: "space", Text: "Play / pause"},
	{Key: "n p", Text: "Next / previous track"},
	{Key: "F7 F9", Text: "The same, from any app (media keys)"},
	{Key: "mouse", Text: "Click or drag the progress bar"},
	{Key: "+ -", Text: "Volume"},
	{Key: "s", Text: "Shuffle"},
	{Key: "r", Text: "Repeat"},
	{},
	{Text: "YouTube"},
	{Key: "y", Text: "Show YouTube / back to Apple Music"},
	{Key: "/", Text: "Search YouTube (while it is shown)"},
	{Key: "enter", Text: "Play the video and the ones after it"},
	{Key: "1 2 3", Text: "Searches, channels of the results, history"},
	{Key: "f", Text: "Filter the searches (in Searches)"},
	{Key: "x", Text: "Stop the video"},
	{Key: "o", Text: "Video quality: auto, 360p, 540p, 720p"},
	{Key: "z", Text: "Video full screen / back (also esc)"},
	{Key: "space n p + -", Text: "Act on the video while one is loaded"},
	{Key: "r", Text: "Repeat the video / off (or click ↺)"},
	{},
	{Text: "Radio"},
	{Key: "b", Text: "Show the radio / back to Apple Music"},
	{Key: "/", Text: "Search stations by name (while it is shown)"},
	{Key: "enter", Text: "Play the station"},
	{Key: "1 2 3", Text: "Favorites, countries, genres"},
	{Key: "f", Text: "Add to favorites / remove"},
	{Key: "f", Text: "Filter the list (in Countries and Genres)"},
	{Key: "x", Text: "Stop the radio"},
	{Key: "R", Text: "Refresh the stations"},
	{Key: "space n p + -", Text: "Act on the station while one is loaded"},
	{},
	{Text: "Super DJ"},
	{Key: "d", Text: "Show the Super DJ / back to Apple Music"},
	{Key: "enter", Text: "Send what you wrote / play the set"},
	{Key: "tab", Text: "Ideas to ask for"},
	{Key: "ctrl+a", Text: "Add the set to Up Next"},
	{Key: "ctrl+s", Text: "Save the set as a playlist"},
	{Key: "ctrl+g", Text: "Choose the AI"},
	{Key: "esc", Text: "Cancel / leave the box, to use the other keys"},
	{Key: "/", Text: "Write again"},
	{Key: "1 2 3", Text: "Vibes, past sets, your taste"},
	{Key: "x", Text: "Delete the set (in Past sets)"},
	{},
	{Text: "Other"},
	{Key: "/", Text: "Search the library"},
	{Key: "L", Text: "Lyrics in place of Up Next / back"},
	{Key: "i", Text: "Artwork: pixelated / photo / animated"},
	{Key: "v / V", Text: "Next visualizer style"},
	{Key: "z", Text: "Visualizer full screen / back (also esc)"},
	{Key: "t", Text: "Choose the theme"},
	{Key: "m", Text: "Choose what mixtui opens with"},
	{Key: "R", Text: "Refresh the library"},
	{Key: "?", Text: "This help"},
	{Key: "q", Text: "Quit (asks first)"},
}

func (a *App) handleKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	if key == "ctrl+c" {
		return a.quit()
	}
	switch a.popup {
	case popupSearch:
		return a.handleSearchKey(msg)
	case popupHelp:
		switch key {
		case "esc", "q", "?", "enter":
			a.popup = popupNone
		default:
			a.help.HandleKey(key)
		}
		return nil
	case popupQuit:
		switch key {
		case "y", "Y":
			return a.quit()
		case "n", "N":
			a.popup = popupNone
		}
		return nil
	case popupTheme:
		return a.handleThemeKey(key)
	case popupDJ:
		return a.handleDJPickerKey(key)
	case popupDeleteSet:
		return a.handleDeleteSetKey(key)
	case popupStart:
		return a.handleStartKey(key)
	}
	if a.djWriting() {
		return a.handleDJWriting(msg)
	}
	if a.filteringSide() {
		return a.handleSideFilterKey(msg)
	}
	if a.filteringTracks() {
		return a.handleTrackFilterKey(msg)
	}
	if a.dj.on {
		if cmd, ok := a.handleDJKey(key); ok {
			return cmd
		}
	}

	switch key {
	case "q", "Q":
		a.popup = popupQuit
		return nil
	case "?":
		a.popup = popupHelp
		a.help.Open()
		return nil
	case "t":
		a.popup = popupTheme
		a.themes.Open(a.config.Theme)
		return nil
	case "m":
		a.openStartPicker()
		return nil
	case "/":
		a.popup = popupSearch
		switch a.source() {
		case srcYouTube:
			a.search.SetLabels("Search YouTube", "Video, song or channel…")
		case srcRadio:
			a.search.SetLabels("Search stations", "Name of the station…")
		default:
			a.search.SetLabels("Search library", "Song, artist or album…")
		}
		return a.search.Open()
	case "y":
		if a.visFull {
			a.toggleFullVisualizer(false)
		}
		return a.toggleYouTube()
	case "b":
		if a.visFull {
			a.toggleFullVisualizer(false)
		}
		return a.toggleRadio()
	case "d":
		if a.visFull {
			a.toggleFullVisualizer(false)
		}
		return a.toggleDJ()
	case "z":
		if a.yt.on {
			return a.toggleFullVideo(true)
		}
		return a.toggleFullVisualizer(true)
	case "L":
		return a.toggleLyrics()
	case "f":
		switch {
		case a.filterableSide() != nil:
			a.filterSide()
		case a.radio.on:
			return a.toggleFavorite()
		case !a.yt.on && a.focus == panelTracks:
			a.filterTracks()
		}
		return nil
	case "x":
		return a.stopOthers()

	case "1", "2", "3", "4", "5":
		return a.focusPanel(panel(key[0] - '1'))
	case "right", "l", "tab":
		return a.focusPanel((a.focus + 1) % panelCount)
	case "left", "h", "shift+tab":
		return a.focusPanel((a.focus + panelCount - 1) % panelCount)
	case "esc":
		if a.fullVideo() {
			return a.toggleFullVideo(true)
		}
		if a.visFull {
			return a.toggleFullVisualizer(true)
		}
		if list := a.filterableSide(); list != nil && list.Filtered() {
			a.clearSideFilter()
			return nil
		}
		if a.yt.on && a.focus == panelTracks {
			return nil // the results stay: y goes back
		}
		if a.radio.on {
			if a.focus >= sideLists || a.radio.query.Name != "" {
				return a.focusPanel(a.activeSide)
			}
			return nil
		}
		if a.focus == panelTracks && a.tracks.Filtered() {
			a.tracks.SetFilter("", false)
			return nil
		}
		if a.focus >= sideLists || a.context.kind == kindSearch {
			return a.focusPanel(a.activeSide)
		}
		return nil
	case "enter":
		return a.open()
	case "c":
		if a.radio.on {
			if a.radio.list.SelectCurrent() {
				return a.focusPanel(panelTracks)
			}
			a.setNotice("The current station is not in this list")
			return nil
		}
		if a.yt.on {
			if a.yt.list.SelectCurrent() {
				return a.focusPanel(panelTracks)
			}
			a.setNotice("The current video is not in these results")
			return nil
		}
		if a.tracks.SelectCurrent() {
			return a.focusPanel(panelTracks)
		}
		if filter, _ := a.tracks.Filter(); filter != "" {
			// The filter may leave it out: it goes if the list has it.
			a.tracks.SetFilter("", false)
			if a.tracks.SelectCurrent() {
				return a.focusPanel(panelTracks)
			}
			a.tracks.SetFilter(filter, false)
		}
		a.setNotice("The current track is not in this list")
		return nil

	case " ":
		if a.radioActive() {
			return a.radioTogglePause()
		}
		if a.ytActive() {
			return a.ytTogglePause()
		}
		if a.withoutMusic() {
			return nil
		}
		return doPlayPause()
	case "n":
		return a.skip(1)
	case "p":
		return a.skip(-1)
	case "+", "=":
		if a.radioActive() {
			return a.radioChangeVolume(5)
		}
		if a.ytActive() {
			return a.ytChangeVolume(5)
		}
		return a.changeVolume(5)
	case "-":
		if a.radioActive() {
			return a.radioChangeVolume(-5)
		}
		if a.ytActive() {
			return a.ytChangeVolume(-5)
		}
		return a.changeVolume(-5)
	case "s":
		if a.withoutMusic() {
			return nil
		}
		return a.toggleShuffle()
	case "r":
		return a.toggleRepeat()
	case "i":
		return a.toggleArtwork()
	case "R":
		if a.radio.on {
			return a.refreshRadioLists()
		}
		if a.yt.on && a.music != musicOpen {
			return nil // it would open Music
		}
		if a.music != musicOpen {
			return a.openMusic()
		}
		return a.refresh()
	case "v", "V", "shift+v":
		return a.cycleVisualizer()
	case "o":
		if a.yt.on {
			return a.cycleVideoQuality()
		}
	}

	switch a.focus {
	case panelTracks:
		if a.yt.on {
			a.yt.list.HandleKey(key)
			return nil
		}
		if a.radio.on {
			a.radio.list.HandleKey(key)
			return nil
		}
		if a.dj.on {
			a.scrollDJ(key)
			return nil
		}
		a.tracks.HandleKey(key)
	case panelQueue:
		if a.lyricsShown() {
			a.scrollLyrics(key)
			return nil
		}
		a.upNext().HandleKey(key)
	default:
		if a.yt.on {
			if a.yt.sides[a.focus].HandleKey(key) {
				return a.ytPreview()
			}
			return nil
		}
		if a.radio.on {
			if a.radio.sides[a.focus].HandleKey(key) {
				return a.radioPreview()
			}
			return nil
		}
		if a.dj.on {
			a.dj.sides[a.focus].HandleKey(key)
			return nil
		}
		if a.sides[a.focus].HandleKey(key) {
			return a.preview()
		}
	}
	return nil
}

// handleThemeKey moves through the themes, showing each one. Enter keeps the
// selected one, and esc goes back to the one there was.
func (a *App) handleThemeKey(key string) tea.Cmd {
	switch key {
	case "esc", "q", "t":
		a.popup = popupNone
		a.applyTheme(theme.Find(a.config.Theme))
	case "enter":
		a.popup = popupNone
		t := a.themes.Selected()
		a.setNotice("Theme: " + t.Title)
		if t.Name == a.config.Theme {
			return nil
		}
		a.config.Theme = t.Name
		return a.saveConfig()
	default:
		if a.themes.HandleKey(key) {
			a.applyTheme(a.themes.Selected())
		}
	}
	return nil
}

func (a *App) handleSearchKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		a.popup = popupNone
		a.search.Close()
		return nil
	case "enter":
		query := a.search.Query()
		if query == "" {
			return nil
		}
		a.popup = popupNone
		a.search.Close()
		if a.yt.on {
			return a.searchYouTube(query)
		}
		if a.radio.on {
			return a.searchRadio(query)
		}
		a.focus = panelTracks
		cmd := a.showContext(trackContext{kindSearch, query})
		a.relayout()
		return cmd
	default:
		return a.search.Update(msg)
	}
}

// open enters the selected list, or plays the selected track.
func (a *App) open() tea.Cmd {
	switch {
	case a.focus < sideLists && a.yt.on:
		return a.ytOpen()

	case a.focus < sideLists && a.radio.on:
		return a.radioOpen()

	case a.focus < sideLists:
		ctx, ok := a.selectedContext()
		if !ok {
			return nil
		}
		// Do not wait for the preview: the tracks must match the selection.
		cmd := a.showContext(ctx)
		return tea.Batch(cmd, a.focusPanel(panelTracks))

	case a.focus == panelTracks && a.yt.on:
		return a.playSelectedVideo()

	case a.focus == panelTracks && a.radio.on:
		return a.playSelectedStation()

	case a.focus == panelTracks:
		return tea.Batch(a.stopOthers(), a.playSelected())

	case a.focus == panelQueue && a.lyricsShown():
		return nil // Up Next is hidden

	case a.focus == panelQueue && a.radioActive():
		return a.playQueuedStation()

	case a.focus == panelQueue && a.ytActive():
		return a.playQueuedVideo()

	case a.focus == panelQueue:
		return a.playQueued()

	default:
		return nil
	}
}

func (a *App) playSelected() tea.Cmd {
	track := a.tracks.Selected()
	if track == nil {
		return nil
	}
	if a.context.kind == kindSearch {
		// Found again in the library once it plays, see locatePlaying.
		a.setPlaybackContext(trackContext{kind: kindLibrary}, 0)
		a.expected = *track
		return doPlayLibraryTrack(*track)
	}
	a.setPlaybackContext(a.context, 0)
	return a.playIndex(a.tracks.SelectedIndex())
}

// playQueued jumps to the selected track of Up Next.
func (a *App) playQueued() tea.Cmd {
	qt := a.queue.Selected()
	if qt == nil || qt.Index < 1 {
		return nil
	}
	if a.hasContextualPlayback() {
		return a.playIndex(qt.Index)
	}
	// Up Next shows Music's playlist. Music would go on with Autoplay after a
	// track started by a script, so the app takes the playlist over.
	return fetchCurrentContext(currentContextMsg{play: qt})
}

// toggleRepeat changes the repeat mode of what the player bar shows.
func (a *App) toggleRepeat() tea.Cmd {
	if a.ytActive() && !a.radioActive() {
		return a.ytToggleLoop()
	}
	if a.withoutMusic() {
		return nil
	}
	return doToggleRepeat()
}

func (a *App) quit() tea.Cmd {
	// Before leaving the alternate screen, which owns the images.
	artwork.Delete(a.imageID)
	a.yt.player.Stop()
	a.radio.player.Close()
	a.stopAsking()
	if a.yt.video != nil {
		a.yt.video.Clear()
	}
	a.stopCover()
	return tea.Quit
}

// filteringTracks reports whether a filter of the tracks is being typed.
func (a *App) filteringTracks() bool {
	_, typing := a.tracks.Filter()
	return a.source() == srcMusic && typing
}

// filterTracks starts typing a filter of the tracks, from the one there is.
func (a *App) filterTracks() {
	text, _ := a.tracks.Filter()
	a.tracks.SetFilter(text, true)
}

// handleTrackFilterKey types the filter of the tracks. The arrows move through
// the tracks that match, enter plays the selected one, in its place in the
// whole list, and esc clears the filter.
func (a *App) handleTrackFilterKey(msg tea.KeyMsg) tea.Cmd {
	text, _ := a.tracks.Filter()
	switch msg.Type {
	case tea.KeyEsc:
		a.tracks.SetFilter("", false)
	case tea.KeyEnter:
		a.tracks.SetFilter(text, false)
		if a.tracks.Selected() == nil {
			return nil
		}
		return a.open()
	case tea.KeyBackspace:
		if r := []rune(text); len(r) > 0 {
			a.tracks.SetFilter(string(r[:len(r)-1]), true)
		}
	case tea.KeySpace:
		a.tracks.SetFilter(text+" ", true)
	case tea.KeyRunes:
		a.tracks.SetFilter(text+string(msg.Runes), true)
	case tea.KeyUp, tea.KeyDown, tea.KeyPgUp, tea.KeyPgDown:
		a.tracks.HandleKey(msg.String())
	}
	return nil
}
