package panels

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// lyricsPause stands for a line without words, a pause in the singing.
const lyricsPause = "♪"

// LyricsView is the lyrics of the track that plays, shown in place of the
// tracks. Synced lyrics follow the song: the line being sung is highlighted in
// the middle of the panel. Plain lyrics scroll from Top.
type LyricsView struct {
	Track   string // name of the track, in the title
	Lines   []string
	Synced  bool
	Current int    // line being sung, -1 before the first; for synced lyrics
	Top     int    // first row shown; for plain lyrics
	Message string // shown instead of the lines, when set
	Source  string // where the lyrics come from, in the bottom border
	Focused bool
}

// lyricsRow is a row of the panel: a part of a line, wrapped to its width.
type lyricsRow struct {
	text string
	line int
}

// lyricsWrapWidth is the width the lines are wrapped to: the inside of the
// frame, with a space on each side.
func lyricsWrapWidth(width int) int { return max(1, width-4) }

// wrapLyrics splits the lines in the rows they take at width cells.
func wrapLyrics(lines []string, width int) []lyricsRow {
	var rows []lyricsRow
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			rows = append(rows, lyricsRow{"", i})
			continue
		}
		for _, part := range strings.Split(ansi.Wrap(line, width, ""), "\n") {
			rows = append(rows, lyricsRow{strings.TrimSpace(part), i})
		}
	}
	return rows
}

// LyricsMaxTop returns how far plain lyrics scroll in a panel of width x
// height cells: the first row shown when the last one is at the bottom.
func LyricsMaxTop(lines []string, width, height int) int {
	return max(0, len(wrapLyrics(lines, lyricsWrapWidth(width)))-(height-2))
}

// Render draws the panel with exactly width x height cells.
func (v LyricsView) Render(width, height int) string {
	frame := Frame{Key: "4", Title: "Lyrics", Focused: v.Focused}
	if v.Track != "" {
		frame.Title += " · " + v.Track
	}
	if v.Source != "" && v.Message == "" {
		frame.Footer = v.Source
		if v.Synced {
			frame.Footer = "synced · " + v.Source
		}
	}
	inner, visible := max(0, width-2), max(0, height-2)
	if v.Message != "" || len(v.Lines) == 0 {
		text := v.Message
		if text == "" {
			text = "No lyrics found"
		}
		return frame.Render(width, height, message(text, inner, visible))
	}

	rows := wrapLyrics(v.Lines, lyricsWrapWidth(width))
	top := 0
	if v.Synced {
		// The first row of the line being sung, in the middle.
		current := 0
		for i, r := range rows {
			if r.line == v.Current {
				current = i
				break
			}
		}
		top = current - (visible-1)/2
	} else {
		top = max(0, min(v.Top, len(rows)-visible))
		frame.Top, frame.Visible, frame.Total = top, visible, len(rows)
	}

	lines := make([]string, visible)
	for i := range lines {
		r := top + i
		if r < 0 || r >= len(rows) {
			continue
		}
		lines[i] = Center(v.style(rows[r]), inner)
	}
	return frame.Render(width, height, lines)
}

// style colors a row: the line being sung stands out, the ones already sung
// fade, and those to come are dim.
func (v LyricsView) style(r lyricsRow) string {
	text := r.text
	if text == "" {
		text = lyricsPause
	}
	if !v.Synced {
		if r.text == "" {
			return "" // a gap between verses
		}
		return theme.Text.Render(text)
	}
	switch {
	case r.line == v.Current:
		return theme.Active.Render(text)
	case r.line < v.Current:
		return theme.Faint.Render(text)
	default:
		return theme.Dim.Render(text)
	}
}
