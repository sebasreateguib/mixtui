package panels

import (
	"strings"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// StartOption is something the player can show when it opens.
type StartOption struct {
	Mode, Title, Text string
}

// StartPicker asks what the player opens with: on the whole screen the first
// time, and in a popup later.
type StartPicker struct {
	options []StartOption
	cursor  int
	saved   string // mode in use when it opened, empty the first time
}

func NewStartPicker(options []StartOption) StartPicker { return StartPicker{options: options} }

// Open shows the list with the mode in use selected.
func (p *StartPicker) Open(mode string) {
	p.cursor, p.saved = 0, mode
	for i, o := range p.options {
		if o.Mode == mode {
			p.cursor = i
		}
	}
}

// Selected returns the option under the cursor.
func (p *StartPicker) Selected() StartOption { return p.options[p.cursor] }

func (p *StartPicker) HandleKey(key string) {
	n := len(p.options)
	switch key {
	case "up", "k", "shift+tab":
		p.cursor = (p.cursor + n - 1) % n
	case "down", "j", "tab":
		p.cursor = (p.cursor + 1) % n
	}
}

const startPickerWidth = 56

// View renders the popup.
func (p *StartPicker) View() string {
	inner := startPickerWidth - 2
	lines := append([]string{""}, p.rows(inner)...)
	keys := theme.Active.Render("enter") + theme.Dim.Render(" save   ") +
		theme.Active.Render("esc") + theme.Dim.Render(" cancel")
	lines = append(lines, "", Center(keys, inner))
	frame := Frame{Title: "Open mixtui with", Focused: true}
	return fill(frame.Render(startPickerWidth, len(lines)+2, lines), theme.PopupBg)
}

// Screen renders the question on the whole screen, under the banner when it
// fits.
func (p *StartPicker) Screen(width, height int) string {
	rowsW := min(startPickerWidth, width)
	block := []string{Center(theme.Bold.Render("What do you want to start with?"), width), ""}
	for _, r := range p.rows(rowsW) {
		block = append(block, Center(r, width))
	}
	keys := theme.Active.Render("↑↓") + theme.Dim.Render(" move   ") +
		theme.Active.Render("enter") + theme.Dim.Render(" choose   ") +
		theme.Active.Render("esc") + theme.Dim.Render(" quit")
	block = append(block, "", Center(keys, width), "",
		Center(theme.Dim.Render("You can change it later with m"), width))

	if b := Banner(); width >= bannerWidth && height >= len(b)+2+len(block) {
		top := make([]string, 0, len(b)+2+len(block))
		for _, l := range b {
			top = append(top, Center(l, width))
		}
		block = append(append(top, "", ""), block...)
	}
	lines := make([]string, max(0, (height-len(block))/2), height)
	lines = append(lines, block...)
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i, l := range lines {
		lines[i] = Fit(l, width)
	}
	return strings.Join(lines[:height], "\n")
}

// rows draws the options, width cells each.
func (p *StartPicker) rows(width int) []string {
	const titleW = 13
	rows := make([]string, len(p.options))
	for i, o := range p.options {
		title, text := theme.Text, theme.Dim
		mark := "   "
		if o.Mode == p.saved {
			mark = " ✓ "
		}
		if i == p.cursor {
			title, text = theme.Active.Background(theme.SelectedBg), theme.Text.Background(theme.SelectedBg)
			if p.saved == "" {
				mark = " ❯ "
			}
		}
		head := min(3+titleW, width) // with the mark
		rows[i] = title.Render(Fit(mark+o.Title, head)) + text.Render(Fit(" "+o.Text, width-head))
	}
	return rows
}
