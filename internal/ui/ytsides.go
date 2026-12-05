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
// played. The searches and the videos are kept in the config between runs.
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

func newYTSides(cfg config.Config) [sideLists]panels.SideList {
	sides := [sideLists]panels.SideList{
		panels.NewSideList("1", "Searches"),
		panels.NewSideList("2", "Channels"),
		panels.NewSideList("3", "History"),
	}
	sides[ytSearches].SetEmpty("Press / to search")
	sides[ytChannels].SetEmpty("No results")
	sides[ytHistory].SetEmpty("Nothing played yet")
	sides[ytSearches].SetItems(searchItems(cfg.YouTubeSearches))
	sides[ytChannels].SetItems(nil)
	sides[ytHistory].SetItems(historyItems(cfg.YouTubeHistory))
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
	for _, q := range a.config.YouTubeSearches {
		if !strings.EqualFold(q, query) && len(searches) < maxYTSearches {
			searches = append(searches, q)
		}
	}
	a.config.YouTubeSearches = searches
	a.yt.sides[ytSearches].SetItems(searchItems(searches))
	a.yt.sides[ytSearches].Select(query)
	return a.saveConfig()
}

// rememberVideo puts a video first in the history, once, and selects it.
func (a *App) rememberVideo(v youtube.Video) tea.Cmd {
	history := []config.Video{{ID: v.ID, Title: v.Title, Channel: v.Channel, Duration: v.Duration, Verified: v.Verified}}
	for _, h := range a.config.YouTubeHistory {
		if h.ID != v.ID && len(history) < maxYTHistory {
			history = append(history, h)
		}
	}
	a.config.YouTubeHistory = history
	a.yt.sides[ytHistory].SetItems(historyItems(history))
	a.yt.sides[ytHistory].Select(v.ID)
	return a.saveConfig()
}

func (a *App) saveConfig() tea.Cmd {
	cfg := a.config
	return func() tea.Msg { return configSavedMsg{config.Save(cfg)} }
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
		history := make([]youtube.Video, len(a.config.YouTubeHistory))
		for i, h := range a.config.YouTubeHistory {
			history[i] = youtube.Video{ID: h.ID, Title: h.Title, Channel: h.Channel, Duration: h.Duration, Verified: h.Verified}
		}
		i := slices.IndexFunc(history, func(v youtube.Video) bool { return v.ID == it.Value })
		return a.playVideo(history, i)
	}
}
