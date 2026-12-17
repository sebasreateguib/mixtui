package panels

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// ThemePicker is the popup that lists the themes.
type ThemePicker struct {
	cursor int
	saved  string // name of the theme in use when it opened
}

// Open shows the list with the theme saved as name selected.
func (p *ThemePicker) Open(name string) {
	p.cursor, p.saved = 0, name
	for i, t := range theme.All() {
		if t.Name == name {
			p.cursor = i
		}
	}
}

// Selected returns the theme under the cursor.
func (p *ThemePicker) Selected() theme.Theme { return theme.All()[p.cursor] }

// HandleKey moves the cursor, and reports whether it did.
func (p *ThemePicker) HandleKey(key string) bool {
	n, before := len(theme.All()), p.cursor
	switch key {
	case "up", "k":
		p.cursor = (p.cursor + n - 1) % n
	case "down", "j":
		p.cursor = (p.cursor + 1) % n
	case "home", "g":
		p.cursor = 0
	case "end", "G":
		p.cursor = n - 1
	}
	return p.cursor != before
}

func (p *ThemePicker) View() string {
	const width = 40
	inner := width - 2

	lines := []string{""}
	for i, t := range theme.All() {
		lines = append(lines, p.row(t, i == p.cursor, inner))
	}
	keys := theme.Active.Render("enter") + theme.Dim.Render(" apply   ") +
		theme.Active.Render("esc") + theme.Dim.Render(" cancel")
	lines = append(lines, "", Center(keys, inner))

	frame := Frame{Title: "Theme", Focused: true}
	return fill(frame.Render(width, len(lines)+2, lines), theme.PopupBg)
}

// row draws a theme: a mark on the one in use, its title and its colors.
func (p *ThemePicker) row(t theme.Theme, selected bool, width int) string {
	base, title := theme.Text, theme.Text
	if selected {
		base = base.Background(theme.SelectedBg)
		title = theme.Active.Background(theme.SelectedBg)
	}
	mark := "   "
	if t.Name == p.saved {
		mark = " ✓ "
	}

	var swatch strings.Builder
	colors := t.Swatch()
	for _, c := range colors {
		swatch.WriteString(base.Foreground(lipgloss.Color(c)).Render("● "))
	}
	swatchW := 2*len(colors) + 1
	return title.Render(Fit(mark+t.Title, width-swatchW)) + swatch.String() + base.Render(" ")
}
