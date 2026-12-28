package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

const (
	brand      = "Apple Music TUI"
	ytBrand    = "Youtube TUI"
	radioBrand = "Radio TUI"
	djBrand    = "Super DJ"
)

func (s source) brand() string {
	switch s {
	case srcYouTube:
		return ytBrand
	case srcRadio:
		return radioBrand
	case srcDJ:
		return djBrand
	}
	return brand
}

// playerLine is the line of the playback bar, and where its progress bar goes.
type playerLine struct {
	before, after string
	barX, barW    int
}

func newPlayerLine(np models.NowPlaying, width int, withTrack bool) playerLine {
	inner := width - 2
	before := " "
	if withTrack && np.Track.Name != "" {
		name := ansi.Truncate(np.Track.Name, inner/4, "…")
		artist := ansi.Truncate(np.Track.Artist, inner/6, "…")
		before += theme.Bold.Render(name) + theme.Dim.Render(" "+artist) + "  "
	}
	total := formatTime(np.Track.Duration)
	// As wide as the total, so that the bar does not move while it is dragged.
	elapsed := fmt.Sprintf("%*s", len(total), formatTime(np.Position))
	before += theme.Text.Render(elapsed) + " "
	after := " " + theme.Dim.Render(total)
	if np.Live {
		style := theme.Dim
		if np.State == models.StatePlaying {
			style = theme.Red
		}
		after = " " + style.Render("● LIVE")
	}

	barX := ansi.StringWidth(before)
	return playerLine{before, after, barX, inner - barX - ansi.StringWidth(after) - 1}
}

// renderPlayer draws the playback bar. withTrack adds the track's name, for
// when the Now Playing panel is not on screen, and quality, unless it is empty,
// the one of the video, for when its panel is not.
func renderPlayer(np models.NowPlaying, width int, withTrack bool, quality string) string {
	title := "■ Stopped"
	switch np.State {
	case models.StatePlaying:
		title = "▶ Playing"
	case models.StatePaused:
		title = "‖ Paused"
	case models.StateLoading:
		title = "◌ Loading"
	}
	// Next to the state, where it is seen: for a video there is nothing else to
	// tell that it will not go on to the next one.
	if np.Track.Format == "YouTube" && np.RepeatMode == models.RepeatOne {
		title += " · On repeat"
	}
	if quality != "" {
		title += " · " + quality
	}

	l := newPlayerLine(np, width, withTrack)
	line := l.before + renderProgressBar(np.Position, np.Track.Duration, l.barW, np.Video.Heatmap) + l.after

	frame := panels.Frame{Title: title, Info: playerInfo(np), Focused: np.State == models.StatePlaying}
	return frame.Render(width, playerHeight, []string{line})
}

func playerInfo(np models.NowPlaying) string {
	mode := func(icon, value string, on bool) string {
		style := theme.Dim
		if on {
			style = theme.Active
		}
		return style.Render(" " + icon + " " + value + " ")
	}

	shuffle := "off"
	if np.ShuffleEnabled {
		shuffle = "on"
	}
	repeat := np.RepeatMode
	if repeat == "" {
		repeat = models.RepeatOff
	}

	const steps = 8
	filled := clamp(int(math.Round(float64(np.Volume)/100*steps)), 0, steps)
	volume := theme.Dim.Render(" vol ") + theme.Red.Render(strings.Repeat("━", filled)) +
		theme.Faint.Render(strings.Repeat("━", steps-filled)) + theme.Dim.Render(fmt.Sprintf(" %3d%% ", np.Volume))

	return mode("⇄", shuffle, np.ShuffleEnabled) +
		mode("↺", string(repeat), repeat != models.RepeatOff) + volume
}

// renderProgressBar draws the progress bar, as the heatmap of a video when it
// has one.
func renderProgressBar(elapsed, total float64, width int, heat models.Heatmap) string {
	if width <= 0 {
		return ""
	}
	if total <= 0 {
		return theme.Faint.Render(strings.Repeat("━", width))
	}
	ratio := max(0, min(1, elapsed/total))
	// The head is always visible: it is what the mouse moves, see App.seekTo.
	head := int(math.Round(ratio * float64(width-1)))
	if heat.Known() {
		return renderHeatBar(heat, head, width)
	}
	return theme.Red.Render(strings.Repeat("━", head)+"●") + theme.Faint.Render(strings.Repeat("━", width-1-head))
}

// heatBlocks draw the heatmap, from the parts least replayed to the most.
var heatBlocks = []rune("▁▂▃▄▅▆▇█")

// renderHeatBar draws the heatmap as bars, red up to the head.
func renderHeatBar(heat models.Heatmap, head, width int) string {
	var played, rest strings.Builder
	for c := range width {
		if c == head {
			continue
		}
		// The most replayed of the parts under the cell, so that a narrow
		// peak is not lost on a short bar.
		from := c * models.HeatmapParts / width
		to := max(from+1, (c+1)*models.HeatmapParts/width)
		var v uint8
		for _, x := range heat[from:to] {
			v = max(v, x)
		}
		block := heatBlocks[int(v)*(len(heatBlocks)-1)/255]
		if c < head {
			played.WriteRune(block)
		} else {
			rest.WriteRune(block)
		}
	}
	return theme.Red.Render(played.String()+"●") + theme.Dim.Render(rest.String())
}

// hint is an action offered in the bottom line.
type hint struct{ action, key string }

// hintsFor returns the hints for the focused panel. lyrics is whether the
// focused panel is the lyrics, in place of Up Next.
func hintsFor(focus panel, src source, filtering, lyrics bool) []hint {
	if src == srcDJ {
		if filtering { // writing to it
			return []hint{{"Send", "enter"}, {"Ideas", "tab"}, {"AI", "ctrl+g"}, {"Scroll", "↑/↓"}, {"Leave the box", "esc"}}
		}
		var hints []hint
		switch {
		case lyrics:
			hints = []hint{{"Hide lyrics", "L"}, {"Scroll", "↑/↓"}}
		case focus < sideLists:
			hints = []hint{{"Ask", "enter"}}
			if focus == djSets {
				hints = []hint{{"Open", "enter"}, {"Delete", "x"}}
			}
		default:
			hints = []hint{{"Play", "enter"}}
		}
		return append(hints, hint{"Write", "/"}, hint{"Pause", "space"}, hint{"Next/Prev", "n/p"}, hint{"AI", "ctrl+g"},
			hint{"Apple Music", "d"}, hint{"Keybindings", "?"}, hint{"Quit", "q"})
	}
	if filtering {
		first := hint{"Play", "enter"}
		switch src {
		case srcYouTube:
			first = hint{"Search again", "enter"}
		case srcRadio:
			first = hint{"Open", "enter"}
		}
		return []hint{first, {"Move", "↑/↓"}, {"Clear filter", "esc"}}
	}
	var hints []hint
	if lyrics {
		hints = append(hints, hint{"Hide lyrics", "L"}, hint{"Scroll", "↑/↓"})
	}
	if src == srcRadio {
		switch {
		case lyrics:
		case focus == radioCountries, focus == radioGenres:
			hints = append(hints, hint{"Open", "enter"}, hint{"Filter", "f"})
		default:
			hints = append(hints, hint{"Play", "enter"}, hint{"Favorite", "f"})
		}
		return append(hints, hint{"Search stations", "/"}, hint{"Pause", "space"}, hint{"Stop radio", "x"},
			hint{"Next/Prev", "n/p"}, hint{"Apple Music", "b"}, hint{"Keybindings", "?"}, hint{"Quit", "q"})
	}
	if src == srcYouTube {
		switch {
		case lyrics:
		case focus == ytSearches:
			hints = append(hints, hint{"Search again", "enter"}, hint{"Filter", "f"})
		default:
			hints = append(hints, hint{"Play", "enter"})
		}
		hints = append(hints, hint{"Search YouTube", "/"}, hint{"Pause", "space"}, hint{"Repeat", "r"}, hint{"Stop video", "x"})
		if !lyrics {
			hints = append(hints, hint{"Lyrics", "L"})
		}
		return append(hints, hint{"Apple Music", "y"}, hint{"Keybindings", "?"}, hint{"Quit", "q"})
	}
	switch {
	case lyrics:
	case focus == panelTracks:
		hints = append(hints, hint{"Play", "enter"}, hint{"Filter", "f"})
	case focus == panelPlaylists, focus == panelArtists, focus == panelAlbums:
		hints = append(hints, hint{"Open", "enter"})
	}
	hints = append(hints, hint{"Pause", "space"}, hint{"Search", "/"}, hint{"Keybindings", "?"})
	if !lyrics {
		hints = append(hints, hint{"Lyrics", "L"})
	}
	return append(hints, hint{"YouTube", "y"}, hint{"Radio", "b"}, hint{"Super DJ", "d"}, hint{"Next/Prev", "n/p"}, hint{"Panels", "1-5"}, hint{"Quit", "q"})
}

// renderBottom draws the last line: the notice, or the main keys, and the brand.
func renderBottom(width int, focus panel, notice, brandText string, src source, filtering, lyrics bool) string {
	var left string
	switch {
	case notice != "":
		left = " " + theme.Active.Render(notice)
	default:
		room := width - ansi.StringWidth(brandText) - 3
		used := 0
		for i, h := range hintsFor(focus, src, filtering, lyrics) {
			text := h.action + ": " + h.key
			if i > 0 {
				text = " | " + text
			}
			if used+ansi.StringWidth(text) > room {
				break
			}
			used += ansi.StringWidth(text)
			if i > 0 {
				left += theme.Faint.Render(" | ")
			}
			left += theme.Dim.Render(h.action+": ") + theme.Artist.Render(h.key)
		}
		left = " " + left
	}
	brandW := ansi.StringWidth(brandText) + 1
	return panels.Fit(left, max(0, width-brandW)) + theme.Dim.Render(brandText) + " "
}

func formatTime(secs float64) string {
	total := int(math.Round(max(0, secs)))
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// encryptedLabel scrambles base for a moment every ~10 seconds.
func encryptedLabel(base string, tick int) string {
	const periodTicks = 67 // ticks are ~150 ms, see tickCmd
	const activeTicks = 14 // ~2.1 s

	phase := tick % periodTicks
	if tick < 0 || phase >= activeTicks {
		return base
	}

	glyphs := []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%&*+-=?")
	out := []rune(base)
	for i, r := range out {
		// Keep some characters so that the label can still be guessed.
		if r != ' ' && (tick+i)%6 != 0 {
			out[i] = glyphs[(tick*17+i*31+phase*13)%len(glyphs)]
		}
	}
	return string(out)
}
