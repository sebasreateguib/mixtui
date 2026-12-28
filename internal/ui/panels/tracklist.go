package panels

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// TrackList is the main panel: the tracks of the selected playlist, artist or
// album, or the results of a search.
//
// It can be filtered like a SideList: only the tracks whose title, artist or
// album has the filter are listed, below a line with the filter. They keep
// their number in the whole list.
type TrackList struct {
	title         string
	kind          string // "playlist", "artist", "album", "library", "search", "youtube" or a radio one
	tracks        []models.Track
	shown         []int // the index in tracks of each row, those that match the filter
	filter        string
	typing        bool // the filter is being typed
	current       models.Track
	cur           cursor
	width, height int
	focused       bool
	loading       bool
	empty         string
	revision      int // grows with every change to what View shows
}

func NewTrackList() TrackList { return TrackList{loading: true} }

// SetLoading empties the list until SetTracks is called. The filter is
// cleared: it belonged to the tracks that were there.
func (t *TrackList) SetLoading(kind, title string) {
	t.kind, t.title = kind, title
	t.tracks, t.loading = nil, true
	t.filter, t.typing = "", false
	t.cur = cursor{rows: t.cur.rows}
	t.apply()
}

// SetTracks fills the list; empty is shown when there are no tracks. The
// filter stays only if the list is the same one.
func (t *TrackList) SetTracks(kind, title string, tracks []models.Track, empty string) {
	if kind != t.kind || title != t.title {
		t.filter, t.typing = "", false
	}
	t.kind, t.title = kind, title
	t.tracks, t.loading, t.empty = tracks, false, empty
	t.cur = cursor{rows: t.cur.rows}
	t.apply()
}

// Update changes the details of the tracks listed, which are the same ones in
// the same order: the selection and the filter stay.
func (t *TrackList) Update(tracks []models.Track) {
	if len(tracks) == len(t.tracks) {
		t.tracks = tracks
		t.revision++
	}
}

// SetFilter lists only the tracks whose title, artist or album has text,
// ignoring case. Typing shows a cursor after the filter.
func (t *TrackList) SetFilter(text string, typing bool) {
	selected := t.SelectedIndex()
	t.filter, t.typing = text, typing
	t.apply()
	if !t.selectIndex(selected - 1) {
		t.cur.set(0) // the first match
	}
}

// Filter returns the filter, and whether it is being typed.
func (t *TrackList) Filter() (text string, typing bool) { return t.filter, t.typing }

// Filtered reports whether the line of the filter is shown.
func (t *TrackList) Filtered() bool { return t.typing || t.filter != "" }

// apply lists the tracks that match the filter.
func (t *TrackList) apply() {
	t.shown = t.shown[:0]
	want := strings.ToLower(t.filter)
	for i, tr := range t.tracks {
		if want == "" || matches(tr, want) {
			t.shown = append(t.shown, i)
		}
	}
	t.cur.setTotal(len(t.shown))
	t.setRows()
	t.revision++
}

func matches(tr models.Track, want string) bool {
	for _, field := range []string{tr.Name, tr.Artist, tr.Album} {
		if strings.Contains(strings.ToLower(field), want) {
			return true
		}
	}
	return false
}

// selectIndex selects the row of tracks[index], if it is listed.
func (t *TrackList) selectIndex(index int) bool {
	for row, i := range t.shown {
		if i == index {
			t.cur.set(row)
			t.revision++
			return true
		}
	}
	return false
}

// setRows leaves out the frame, the banner, the column titles and the line of
// the filter.
func (t *TrackList) setRows() {
	rows := t.height - 3 - t.banner()
	if t.Filtered() {
		rows--
	}
	t.cur.setRows(rows)
}

// banner is the rows the banner takes. The videos go without it: the picture
// already takes most of their column.
func (t *TrackList) banner() int {
	if t.kind == "youtube" {
		return 0
	}
	return bannerHeight(t.width, t.height)
}

// SetCurrent marks the track that is playing.
func (t *TrackList) SetCurrent(track models.Track) {
	if !t.current.Same(track) {
		t.current = track
		t.revision++
	}
}

// Len is the number of tracks listed, those that match the filter.
func (t *TrackList) Len() int { return len(t.shown) }

// Total is the number of tracks, whatever the filter.
func (t *TrackList) Total() int { return len(t.tracks) }

// SelectedIndex returns the 1-based position of the selected track in the
// whole list, whatever the filter, 0 if none.
func (t *TrackList) SelectedIndex() int {
	if len(t.shown) == 0 {
		return 0
	}
	return t.shown[t.cur.index] + 1
}

// Selected returns the selected track, or nil if no track is listed.
func (t *TrackList) Selected() *models.Track {
	if len(t.shown) == 0 {
		return nil
	}
	tr := t.tracks[t.shown[t.cur.index]]
	return &tr
}

// SelectCurrent selects the track that is playing, if it is listed.
func (t *TrackList) SelectCurrent() bool {
	if t.current.Name == "" {
		return false
	}
	for _, i := range t.shown {
		if t.tracks[i].Same(t.current) {
			t.selectIndex(i)
			t.cur.center()
			return true
		}
	}
	return false
}

func (t *TrackList) SetSize(width, height int) {
	t.width, t.height = width, height
	t.setRows()
	t.revision++
}

func (t *TrackList) SetFocused(focused bool) {
	if t.focused != focused {
		t.focused = focused
		t.revision++
	}
}

// HandleKey reports whether the selection changed.
func (t *TrackList) HandleKey(key string) bool {
	moved := t.cur.handleKey(key)
	if moved {
		t.revision++
	}
	return moved
}

// Revision changes whenever View would render something else.
func (t *TrackList) Revision() int { return t.revision }

func (t *TrackList) View() string {
	inner := t.width - 2
	name := "Tracks"
	switch {
	case t.kind == "youtube":
		name = "YouTube"
	case t.radio():
		name = "Radio"
	}
	frame := Frame{
		Key: "4", Title: name, Focused: t.focused,
		Footer: position(t.cur.index, len(t.shown)),
		Top:    t.cur.top, Visible: t.cur.rows, Total: len(t.shown),
	}
	if t.title != "" {
		frame.Title += " - " + t.title
	}
	if total := totalDuration(t.tracks); total != "" {
		frame.Info = theme.Dim.Render(" " + total + " ")
	}
	var lines []string
	rows := t.height - 2
	if b := t.banner(); b > 0 {
		lines = append(lines, renderBanner(inner)...)
		rows -= b
	}
	if t.Filtered() {
		lines = append(lines, FilterLine(t.filter, t.typing, inner))
		rows--
	}
	if len(t.shown) == 0 {
		text := t.empty
		switch {
		case t.loading:
			text = "Loading…"
		case len(t.tracks) > 0:
			text = "No match"
		}
		return frame.Render(t.width, t.height, append(lines, message(text, inner, rows)...))
	}

	cols := t.columns(inner)
	from, to := t.cur.window()
	titles := []string{"", "#", "Title", "Artist", "Album", "Time"}
	switch {
	case t.kind == "youtube":
		titles[4] = fmt.Sprintf("%*s", cols[4], "Views")
	case t.radio():
		titles = []string{"", "#", "Station", "Country", "Genre", "kbps"}
	}
	lines = append(lines, cols.render(titles, func(int) lipgloss.Style { return theme.Dim }, theme.Dim))
	for row := from; row < to; row++ {
		lines = append(lines, t.row(row, cols))
	}
	return frame.Render(t.width, t.height, lines)
}

func (t *TrackList) row(row int, cols trackColumns) string {
	i := t.shown[row]
	tr := t.tracks[i]
	playing := t.current.Name != "" && tr.Same(t.current)

	styles := [6]lipgloss.Style{theme.Active, theme.Dim, theme.Text, theme.Dim, theme.Dim, theme.Dim}
	marker := ""
	if playing {
		marker = "▶"
		styles[1], styles[2] = theme.Active, theme.Active
	}
	gap := theme.Text
	if row == t.cur.index {
		bg := theme.ActiveBg
		if t.focused {
			bg = theme.SelectedBg
			styles[2] = styles[2].Bold(true)
			styles[3] = theme.Text
		}
		gap = gap.Background(bg)
		for j := range styles {
			styles[j] = styles[j].Background(bg)
		}
	}

	title, duration := tr.Name, ""
	switch {
	case tr.Duration > 0:
		duration = formatTrackDuration(tr.Duration)
	case tr.Bitrate > 0:
		duration = strconv.Itoa(tr.Bitrate)
	}
	if tr.Favorite {
		title = "♥ " + title
	}
	fourth := tr.Album
	if t.kind == "youtube" {
		fourth = ""
		if tr.Views > 0 {
			fourth = fmt.Sprintf("%*s", cols[4], CompactCount(tr.Views)) // aligned right
		}
	}
	cells := []string{marker, strconv.Itoa(i + 1), title, tr.Artist, fourth, duration}
	return cols.render(cells, func(c int) lipgloss.Style { return styles[c] }, gap)
}

// The kinds of list of radio stations. Those of a country leave it out.
const (
	KindRadio        = "radio"
	KindRadioCountry = "radio-country"
)

func (t *TrackList) radio() bool { return t.kind == KindRadio || t.kind == KindRadioCountry }

// trackColumns holds the width of each column, 0 for the hidden ones. The
// fourth one is the album, the views of a video or the genre of a station, and
// the last one the length, or the quality of a station.
type trackColumns [6]int

// viewsWidth fits the longest count CompactCount writes, such as 99.9M.
const viewsWidth = 5

func (t *TrackList) columns(width int) trackColumns {
	const gaps = 2
	cols := trackColumns{1, max(2, len(strconv.Itoa(len(t.tracks)))), 0, 0, 0, 5}

	// The column every row would repeat is left out, and so is the album when
	// there is no room for it.
	artist := t.kind != "artist" && t.kind != KindRadioCountry && width >= 40
	album := t.kind != "album" && t.kind != "youtube" && width >= 62
	views := t.kind == "youtube" && width >= 50

	if t.radio() {
		cols[5] = 4
	}
	flex := width - 1 - cols[0] - 1 - cols[1] - gaps - gaps - cols[5] - 1
	if totalDuration(t.tracks) == "" && !t.radio() { // search results have no duration
		flex += cols[5] + 1
		cols[5] = 0
	}
	if artist {
		flex -= gaps
	}
	if album {
		flex -= gaps
	}
	if views {
		flex -= gaps + viewsWidth
	}
	flex = max(4, flex)
	switch {
	case artist && album:
		cols[3], cols[4] = flex*28/100, flex*28/100
	case artist:
		cols[3] = flex * 40 / 100
	case album:
		cols[4] = flex * 42 / 100
	}
	cols[2] = flex - cols[3] - cols[4]
	if views {
		cols[4] = viewsWidth
	}
	return cols
}

func (c trackColumns) render(cells []string, style func(int) lipgloss.Style, gap lipgloss.Style) string {
	var sb strings.Builder
	sb.WriteString(gap.Render(" "))
	for i, w := range c {
		if w == 0 {
			continue
		}
		text := ansi.Truncate(cells[i], w, "…")
		pad := strings.Repeat(" ", max(0, w-ansi.StringWidth(text)))
		if i == 1 || i == 5 {
			text = pad + text
		} else {
			text += pad
		}
		sb.WriteString(style(i).Render(text))
		switch i {
		case 0, 5:
			sb.WriteString(gap.Render(" "))
		default:
			sb.WriteString(gap.Render("  "))
		}
	}
	return sb.String()
}

func formatTrackDuration(secs float64) string {
	total := int(math.Round(secs))
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// totalDuration formats the length of all tracks, or "" if it is unknown.
func totalDuration(tracks []models.Track) string {
	var secs float64
	for _, t := range tracks {
		secs += t.Duration
	}
	minutes := int(math.Round(secs / 60))
	switch {
	case minutes <= 0:
		return ""
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	default:
		return fmt.Sprintf("%d h %02d min", minutes/60, minutes%60)
	}
}
