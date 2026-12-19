package panels

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// SearchPrompt is the popup that asks what to search for.
type SearchPrompt struct {
	input textinput.Model
	title string
}

func NewSearchPrompt() SearchPrompt {
	ti := textinput.New()
	ti.Prompt = "❯ "
	ti.Placeholder = "Song, artist or album…"
	ti.CharLimit = 100
	return SearchPrompt{input: ti, title: "Search library"}
}

// SetLabels changes what the prompt searches, for the next time it opens.
func (s *SearchPrompt) SetLabels(title, placeholder string) {
	s.title = title
	s.input.Placeholder = placeholder
}

// Open empties and focuses the prompt.
func (s *SearchPrompt) Open() tea.Cmd {
	s.input.SetValue("")
	return s.input.Focus()
}

func (s *SearchPrompt) Close() { s.input.Blur() }

func (s *SearchPrompt) Query() string { return strings.TrimSpace(s.input.Value()) }

func (s *SearchPrompt) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	s.input, cmd = s.input.Update(msg)
	return cmd
}

func (s *SearchPrompt) View(screenW int) string {
	width := max(44, min(84, screenW*60/100))
	inner := width - 2
	const margin = "   "
	s.input.Width = inner - 2*len(margin) - 3 // prompt and cursor
	// Here because the theme may change.
	s.input.PromptStyle = theme.Active
	s.input.TextStyle = theme.Bold
	s.input.PlaceholderStyle = theme.Dim
	s.input.Cursor.Style = theme.Red

	keys := theme.Active.Render("enter") + theme.Dim.Render(" search   ") +
		theme.Active.Render("esc") + theme.Dim.Render(" cancel")
	frame := Frame{Title: s.title, Focused: true}
	return fill(frame.Render(width, 7, []string{
		"",
		margin + s.input.View(),
		margin + theme.Red.Render(strings.Repeat("━", inner-2*len(margin))),
		"",
		Center(keys, inner),
	}), theme.PopupBg)
}

// Binding is a line of the help popup. An empty Key makes it a section title.
type Binding struct {
	Key, Text string
}

// Help is the popup that lists every key.
type Help struct {
	bindings []Binding
	top      int
	rows     int
}

func NewHelp(bindings []Binding) Help { return Help{bindings: bindings} }

func (h *Help) Open() { h.top = 0 }

func (h *Help) HandleKey(key string) {
	switch key {
	case "up", "k":
		h.top--
	case "down", "j":
		h.top++
	}
	h.top = max(0, min(h.top, len(h.bindings)-h.rows))
}

func (h *Help) View(screenW, screenH int) string {
	width := max(30, min(56, screenW-4))
	h.rows = max(1, min(len(h.bindings), screenH-6))
	h.top = max(0, min(h.top, len(h.bindings)-h.rows))

	lines := make([]string, 0, h.rows)
	for _, b := range h.bindings[h.top : h.top+h.rows] {
		if b.Key == "" {
			lines = append(lines, " "+theme.Bold.Render(b.Text))
			continue
		}
		key := strings.Repeat(" ", max(0, 14-ansi.StringWidth(b.Key))) + b.Key
		lines = append(lines, theme.Active.Render(key)+"  "+b.Text)
	}
	frame := Frame{
		Title: "Keybindings", Footer: "esc close", Focused: true,
		Top: h.top, Visible: h.rows, Total: len(h.bindings),
	}
	return fill(frame.Render(width, h.rows+2, lines), theme.PopupBg)
}

// ConfirmQuit is the popup that asks whether to leave.
type ConfirmQuit struct{}

func (ConfirmQuit) View(screenW int) string {
	return confirm(screenW, "Quit", "Do you really want to quit?")
}

// ConfirmDeleteSet is the popup that asks whether to delete a set of the Super
// DJ.
type ConfirmDeleteSet struct {
	Name  string
	Saved bool // as a playlist, which stays
}

func (c ConfirmDeleteSet) View(screenW int) string {
	note := "It cannot be undone."
	if c.Saved {
		note = "Its playlist in Music stays."
	}
	return confirm(screenW, "Delete set", "Delete "+c.Name+"?", note)
}

// confirm is a popup with a question, notes below it and a yes or no.
func confirm(screenW int, title, question string, notes ...string) string {
	width := max(40, min(52, screenW*60/100))
	inner := width - 2
	keys := theme.Active.Render("y") + theme.Dim.Render(" yes   ") +
		theme.Active.Render("n") + theme.Dim.Render(" no")
	lines := []string{"", Center(theme.Bold.Render(ansi.Truncate(question, inner-4, "…?")), inner)}
	for _, n := range notes {
		lines = append(lines, Center(theme.Dim.Render(n), inner))
	}
	lines = append(lines, "", Center(keys, inner))
	frame := Frame{Title: title, Focused: true}
	return fill(frame.Render(width, len(lines)+2, lines), theme.PopupBg)
}
