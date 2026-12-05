package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/applemusictui/internal/config"
	"github.com/sebasreateguib/applemusictui/internal/models"
	"github.com/sebasreateguib/applemusictui/internal/ui/panels"
	"github.com/sebasreateguib/applemusictui/internal/youtube"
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
	if a.yt.on {
		return &a.yt.sides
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

// filteringSearches reports whether a filter of the searches is being typed.
func (a *App) filteringSearches() bool {
	_, typing := a.yt.sides[ytSearches].Filter()
	return a.yt.on && typing
}

// filterSearches starts typing a filter of the searches, from the one there is.
func (a *App) filterSearches() tea.Cmd {
	text, _ := a.yt.sides[ytSearches].Filter()
	a.yt.sides[ytSearches].SetFilter(text, true)
	a.relayout()
	return nil
}

// clearSearchFilter lists all the searches again.
func (a *App) clearSearchFilter() {
	a.yt.sides[ytSearches].SetFilter("", false)
	a.relayout()
}

// handleSearchFilterKey types the filter of the searches. The arrows move
// through the searches that match, enter searches the selected one again, or
// the filter itself on YouTube when none matches, and esc clears it.
func (a *App) handleSearchFilterKey(msg tea.KeyMsg) tea.Cmd {
	list := &a.yt.sides[ytSearches]
	text, _ := list.Filter()
	switch msg.Type {
	case tea.KeyEsc:
		a.clearSearchFilter()
		return nil
	case tea.KeyEnter:
		if list.Len() == 0 {
			if query := strings.TrimSpace(text); query != "" {
				a.clearSearchFilter()
				return a.searchYouTube(query)
			}
		}
		list.SetFilter(text, false)
		a.relayout()
		return a.ytOpen()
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
