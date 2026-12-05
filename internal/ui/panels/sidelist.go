package panels

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/applemusictui/internal/ui/theme"
)

// SideItem is a row of a SideList.
type SideItem struct {
	Label string
	Value string // what the app identifies the row with
	Count int    // shown on the right when positive
}

// SideList is one of the stacked lists on the left: playlists, artists, albums.
//
// It can be filtered: only the rows whose label has the filter are listed,
// below a line with the filter.
type SideList struct {
	key, title    string
	all           []SideItem // every row
	items         []SideItem // the rows that match the filter
	filter        string
	typing        bool // the filter is being typed
	cur           cursor
	width, height int
	focused       bool
	active        bool // its selection is the one shown in the tracks panel
	loading       bool
	empty         string // shown when there are no rows
	revision      int    // grows with every change to what View shows
}

func NewSideList(key, title string) SideList {
	return SideList{key: key, title: title, loading: true, empty: "Empty"}
}

// SetEmpty sets the text shown when there are no rows.
func (s *SideList) SetEmpty(text string) {
	s.empty = text
	s.revision++
}

// SetItems replaces the rows, keeping the selected one if it still exists.
func (s *SideList) SetItems(items []SideItem) {
	s.all = items
	s.loading = false
	s.apply()
}

// SetFilter lists only the rows whose label has text, ignoring case. Typing
// shows a cursor after the filter.
func (s *SideList) SetFilter(text string, typing bool) {
	s.filter, s.typing = text, typing
	s.apply()
}

// Filter returns the filter, and whether it is being typed.
func (s *SideList) Filter() (text string, typing bool) { return s.filter, s.typing }

// Filtered reports whether the line of the filter is shown.
func (s *SideList) Filtered() bool { return s.typing || s.filter != "" }

// apply lists the rows that match the filter, keeping the selected one if it
// is still there.
func (s *SideList) apply() {
	selected := s.Selected()
	s.items = s.all
	if s.filter != "" {
		s.items = nil
		want := strings.ToLower(s.filter)
		for _, it := range s.all {
			if strings.Contains(strings.ToLower(it.Label), want) {
				s.items = append(s.items, it)
			}
		}
	}
	s.cur.setTotal(len(s.items))
	s.setRows()
	for i, it := range s.items {
		if selected != nil && it.Value == selected.Value {
			s.cur.set(i)
			break
		}
	}
	s.revision++
}

// setRows leaves the first row to the filter while it is shown.
func (s *SideList) setRows() {
	rows := s.height - 2
	if s.Filtered() {
		rows--
	}
	s.cur.setRows(rows)
}

// Select selects the row with that value, if there is one.
func (s *SideList) Select(value string) {
	for i, it := range s.items {
		if it.Value == value {
			s.cur.set(i)
			s.revision++
			return
		}
	}
}

// SetCount changes the number next to the row with that value.
func (s *SideList) SetCount(value string, count int) {
	for _, items := range [][]SideItem{s.all, s.items} {
		for i := range items {
			if items[i].Value == value {
				items[i].Count = count
				s.revision++
			}
		}
	}
}

// Len is the number of rows listed, those that match the filter.
func (s *SideList) Len() int { return len(s.items) }

// Total is the number of rows, whatever the filter.
func (s *SideList) Total() int { return len(s.all) }

// Selected returns the selected row, or nil if the list is empty.
func (s *SideList) Selected() *SideItem {
	if s.cur.index < 0 || s.cur.index >= len(s.items) {
		return nil
	}
	it := s.items[s.cur.index]
	return &it
}

func (s *SideList) SetSize(width, height int) {
	s.width, s.height = width, height
	s.setRows()
	s.revision++
}

func (s *SideList) SetState(focused, active bool) {
	if s.focused != focused || s.active != active {
		s.focused, s.active = focused, active
		s.revision++
	}
}

// HandleKey reports whether the selection changed.
func (s *SideList) HandleKey(key string) bool {
	moved := s.cur.handleKey(key)
	if moved {
		s.revision++
	}
	return moved
}

// Revision changes whenever View would render something else.
func (s *SideList) Revision() int { return s.revision }

func (s *SideList) View() string {
	inner := s.width - 2
	frame := Frame{
		Key: s.key, Title: s.title, Focused: s.focused,
		Footer: position(s.cur.index, len(s.items)),
		Top:    s.cur.top, Visible: s.cur.rows, Total: len(s.items),
	}
	var lines []string
	rows := s.height - 2
	if s.Filtered() {
		lines = append(lines, FilterLine(s.filter, s.typing, inner))
		rows--
	}
	if len(s.items) == 0 {
		text := s.empty
		switch {
		case s.loading:
			text = "Loading…"
		case len(s.all) > 0:
			text = "No match"
		}
		return frame.Render(s.width, s.height, append(lines, message(text, inner, rows)...))
	}

	from, to := s.cur.window()
	for i := from; i < to; i++ {
		lines = append(lines, s.row(i, inner))
	}
	return frame.Render(s.width, s.height, lines)
}

// FilterLine shows the filter of a list, with a cursor while it is typed.
func FilterLine(text string, typing bool, width int) string {
	cursor := ""
	if typing {
		cursor = "▏"
	}
	// The end of a long filter, where it is being typed.
	room := max(0, width-3-ansi.StringWidth(cursor))
	if ansi.StringWidth(text) > room {
		text = "…" + ansi.TruncateLeft(text, ansi.StringWidth(text)-room+1, "")
	}
	return Fit(theme.Active.Render(" / ")+theme.Text.Render(text)+theme.Active.Render(cursor), width)
}

func (s *SideList) row(i, width int) string {
	it := s.items[i]
	label, count := theme.Text, theme.Dim
	if i == s.cur.index && (s.focused || s.active) {
		bg := theme.ActiveBg
		if s.focused {
			bg = theme.SelectedBg
			label = label.Bold(true)
		}
		label, count = label.Background(bg), count.Background(bg)
	}

	right := ""
	if it.Count > 0 {
		right = strconv.Itoa(it.Count) + " "
	}
	labelW := max(0, width-ansi.StringWidth(right))
	return label.Render(Fit(" "+ansi.Truncate(it.Label, max(0, labelW-2), "…"), labelW)) + count.Render(right)
}
