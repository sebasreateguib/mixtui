package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/youtube"
)

// While YouTube is shown, the lists on the left are its own: the latest
// searches, the channels of the results, which filter them, and the videos
// played. The searches and the videos are kept between runs, in the history.
const (
	ytSearches = panelPlaylists
	ytChannels = panelArtists
	ytHistory  = panelAlbums

	maxYTSearches = 50
	maxYTHistory  = 100

	// maxVisibleSearches is the most rows the searches take; the list
	// scrolls through the others.
	maxVisibleSearches = 5
)

func newYTSides(h config.History) [sideLists]panels.SideList {
	sides := [sideLists]panels.SideList{
		panels.NewSideList("1", "Searches"),
		panels.NewSideList("2", "Channels"),
		panels.NewSideList("3", "History"),
	}
	sides[ytSearches].SetEmpty("Press / to search")
	sides[ytChannels].SetEmpty("No results")
	sides[ytHistory].SetEmpty("Nothing played yet")
	sides[ytSearches].SetItems(searchItems(h.Searches))
	sides[ytChannels].SetItems(nil)
	sides[ytHistory].SetItems(historyItems(h.Videos))
	return sides
}

// leftLists are the lists shown on the left.
func (a *App) leftLists() *[sideLists]panels.SideList {
	switch a.source() {
	case srcYouTube:
		return &a.yt.sides
	case srcRadio:
		return &a.radio.sides
	case srcDJ:
		return &a.dj.sides
	}
	return &a.sides
}

func searchItems(queries []string) []panels.SideItem {
	items := make([]panels.SideItem, len(queries))
	for i, q := range queries {
		items[i] = panels.SideItem{Label: q, Value: q}
	}
	return items
}

func historyItems(videos []config.Video) []panels.SideItem {
	items := make([]panels.SideItem, len(videos))
	for i, v := range videos {
		items[i] = panels.SideItem{Label: v.Title, Value: v.ID}
	}
	return items
}

// rememberSearch puts a query first in the searches, once, and selects it.
func (a *App) rememberSearch(query string) tea.Cmd {
	searches := []string{query}
	for _, q := range a.yt.history.Searches {
		if !strings.EqualFold(q, query) && len(searches) < maxYTSearches {
			searches = append(searches, q)
		}
	}
	a.yt.history.Searches = searches
	a.yt.sides[ytSearches].SetItems(searchItems(searches))
	a.yt.sides[ytSearches].Select(query)
	return a.saveHistory()
}

// rememberVideo puts a video first in the history, once, and selects it.
func (a *App) rememberVideo(v youtube.Video) tea.Cmd {
	history := []config.Video{{ID: v.ID, Title: v.Title, Channel: v.Channel, Duration: v.Duration, Verified: v.Verified}}
	for _, h := range a.yt.history.Videos {
		if h.ID != v.ID && len(history) < maxYTHistory {
			history = append(history, h)
		}
	}
	a.yt.history.Videos = history
	a.yt.sides[ytHistory].SetItems(historyItems(history))
	a.yt.sides[ytHistory].Select(v.ID)
	return a.saveHistory()
}

// saveConfig writes the preferences, and saveHistory the history, off the UI.
// What they write is taken now, so that saves finishing out of order do not
// bring back an older state (see config.Pending).
func (a *App) saveConfig() tea.Cmd {
	save := config.SaveLater(a.config)
	return func() tea.Msg { return configSavedMsg{save()} }
}

func (a *App) saveHistory() tea.Cmd {
	save := config.SaveHistoryLater(a.yt.history)
	return func() tea.Msg { return configSavedMsg{save()} }
}

// setChannels lists the channels of the results, in the order they first
// appear, after a row for all of them.
func (a *App) setChannels() {
	a.yt.sides[ytChannels].SetItems(nil) // a new search starts on all of them
	var items []panels.SideItem
	if len(a.yt.results) > 0 {
		items = append(items, panels.SideItem{Label: "All channels", Count: len(a.yt.results)})
	}
	index := map[string]int{}
	for _, v := range a.yt.results {
		if i, ok := index[v.Channel]; ok {
			items[i].Count++
			continue
		}
		index[v.Channel] = len(items)
		items = append(items, panels.SideItem{Label: videoTrack(v).Artist, Value: v.Channel, Count: 1})
	}
	a.yt.sides[ytChannels].SetItems(items)
}

// showResults lists the results of the selected channel, or all of them.
func (a *App) showResults() {
	channel := ""
	if it := a.yt.sides[ytChannels].Selected(); it != nil {
		channel = it.Value
	}
	a.yt.shown = a.yt.results
	title := a.yt.query
	if channel != "" {
		a.yt.shown = slices.DeleteFunc(slices.Clone(a.yt.results), func(v youtube.Video) bool { return v.Channel != channel })
		title += " · " + channel
	}
	tracks := make([]models.Track, len(a.yt.shown))
	for i, v := range a.yt.shown {
		tracks[i] = videoTrack(v)
	}
	a.yt.list.SetTracks(kindYouTube, title, tracks, a.yt.empty)
	a.markCurrentVideo()
}

// ytPreview filters the results when the selected channel changes.
func (a *App) ytPreview() tea.Cmd {
	if a.activeSide == ytChannels {
		a.showResults()
	}
	return nil
}

// ytOpen searches again, goes to the results of a channel, or plays a video
// of the history and those played before it.
func (a *App) ytOpen() tea.Cmd {
	it := a.yt.sides[a.focus].Selected()
	if it == nil {
		return nil
	}
	switch a.focus {
	case ytSearches:
		return a.searchYouTube(it.Value)
	case ytChannels:
		return a.focusPanel(panelTracks)
	default:
		history := make([]youtube.Video, len(a.yt.history.Videos))
		for i, h := range a.yt.history.Videos {
			history[i] = youtube.Video{ID: h.ID, Title: h.Title, Channel: h.Channel, Duration: h.Duration, Verified: h.Verified}
		}
		i := slices.IndexFunc(history, func(v youtube.Video) bool { return v.ID == it.Value })
		return a.playVideo(history, i)
	}
}

// filterableSide is the focused list on the left, if it can be filtered: the
// searches of YouTube, or the countries and genres of the radio.
func (a *App) filterableSide() *panels.SideList {
	switch {
	case a.yt.on && a.focus == ytSearches:
		return &a.yt.sides[ytSearches]
	case a.radio.on && (a.focus == radioCountries || a.focus == radioGenres):
		return &a.radio.sides[a.focus]
	}
	return nil
}

// filteringSide reports whether the filter of a list on the left is being
// typed.
func (a *App) filteringSide() bool {
	list := a.filterableSide()
	if list == nil {
		return false
	}
	_, typing := list.Filter()
	return typing
}

// filterSide starts typing the filter of the focused list, from the one there
// is.
func (a *App) filterSide() {
	list := a.filterableSide()
	text, _ := list.Filter()
	list.SetFilter(text, true)
	a.relayout()
}

// clearSideFilter lists all the rows of the focused list again.
func (a *App) clearSideFilter() {
	a.filterableSide().SetFilter("", false)
	a.relayout()
}

// handleSideFilterKey types the filter of a list on the left. The arrows move
// through the rows that match, enter opens the selected one, and esc clears
// the filter.
func (a *App) handleSideFilterKey(msg tea.KeyMsg) tea.Cmd {
	list := a.filterableSide()
	text, _ := list.Filter()
	switch msg.Type {
	case tea.KeyEsc:
		a.clearSideFilter()
		return nil
	case tea.KeyEnter:
		if a.radio.on {
			return a.openFilteredRadio(list, text)
		}
		return a.openFilteredSearch(list, text)
	case tea.KeyBackspace:
		if r := []rune(text); len(r) > 0 {
			list.SetFilter(string(r[:len(r)-1]), true)
		}
	case tea.KeySpace:
		list.SetFilter(text+" ", true)
	case tea.KeyRunes:
		list.SetFilter(text+string(msg.Runes), true)
	case tea.KeyUp, tea.KeyDown:
		list.HandleKey(msg.String())
	}
	return nil
}

// openFilteredSearch searches the selected search again, or the filter itself
// when none matches.
func (a *App) openFilteredSearch(list *panels.SideList, text string) tea.Cmd {
	if list.Len() == 0 {
		if query := strings.TrimSpace(text); query != "" {
			a.clearSideFilter()
			return a.searchYouTube(query)
		}
	}
	list.SetFilter(text, false)
	a.relayout()
	return a.ytOpen()
}
