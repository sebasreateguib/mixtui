package panels

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// DJSong is a row of a set.
type DJSong struct{ Title, Artist, Time string }

// DJSet is a set that the Super DJ made, shown as a card.
type DJSet struct {
	Name, Info string
	Songs      []DJSong
	Playing    int  // the song that plays, from 1, or 0
	Last       bool // the latest one: the keys act on it
	Saved      bool // as a playlist
}

// DJStep is something the DJ does before it answers.
type DJStep struct {
	Text, Detail string
	Done         bool
}

// DJMessage is a message of the conversation.
type DJMessage struct {
	You    bool
	Text   string
	Failed bool
	Set    *DJSet
	Steps  []DJStep
	Left   string // below the steps
}

// DJChat is the conversation with the Super DJ, and the box to write to it.
type DJChat struct {
	Messages []DJMessage
	Ideas    []string
	Idea     int    // the one in the box, -1 if none
	Input    string // the text in the box, already drawn
	Writing  bool   // the keys go to the box
	Focused  bool
	Info     string
	Scroll   int     // lines up from the end
	Time     float64 // in seconds, for what moves
}

const (
	djBoxRows   = 3
	djIdeasRows = 2
	// djCardRows is the fewest songs that a card shows, if it has them.
	djCardRows = 6
	// The logo is shown from this size on.
	djLogoWidth, djLogoHeight = 60, 34
)

// DJInputWidth is the room for the text in the box of a chat that wide.
func DJInputWidth(width int) int { return max(1, width-10) }

// layout returns the lines of the logo and those of the conversation, and how
// many of the latter fit.
func (c DJChat) layout(width, height int) (logo, talk []string, rows int) {
	inner := width - 2
	if width >= djLogoWidth && height >= djLogoHeight {
		logo = append(logo, "")
		for _, l := range Banner() {
			logo = append(logo, Center(l, inner))
		}
		logo = append(logo, Center(theme.Active.Render("S U P E R   D J"), inner), "")
	}
	rows = max(0, height-2-djBoxRows-djIdeasRows-len(logo))
	for i, m := range c.Messages {
		if i > 0 {
			talk = append(talk, "")
		}
		talk = append(talk, c.message(m, inner, rows)...)
	}
	return logo, talk, rows
}

// MaxScroll is how many lines up the conversation goes.
func (c DJChat) MaxScroll(width, height int) int {
	_, talk, rows := c.layout(width, height)
	return max(0, len(talk)-rows)
}

func (c DJChat) Render(width, height int) string {
	inner := width - 2
	logo, talk, rows := c.layout(width, height)
	total := len(talk)
	top := max(0, total-rows-max(0, c.Scroll))
	talk = talk[top:min(total, top+rows)]

	lines := append(logo, talk...)
	for len(lines) < len(logo)+rows {
		lines = append(lines, "")
	}
	lines = append(lines, c.ideas(inner), "")
	lines = append(lines, c.box(inner)...)
	return Frame{
		Key: "4", Title: "Super DJ", Info: c.Info, Focused: c.Focused,
		Top: top, Visible: rows, Total: total,
	}.Render(width, height, lines)
}

func (c DJChat) message(m DJMessage, inner, rows int) []string {
	if m.You {
		lines := strings.Split(ansi.Wrap(m.Text, max(10, min(inner*2/3, 60)), ""), "\n")
		w := 0
		for _, l := range lines {
			w = max(w, ansi.StringWidth(l))
		}
		bubble := theme.Text.Background(theme.SelectedBg)
		for i, l := range lines {
			lines[i] = strings.Repeat(" ", max(0, inner-w-4)) + bubble.Render(" "+Fit(l, w)+" ")
		}
		return lines
	}

	const margin = "    "
	lines := []string{"  " + theme.Red.Render("◉") + " " + theme.Active.Render("Super DJ")}
	if m.Text != "" {
		style := theme.Text
		if m.Failed {
			style = theme.Dim
		}
		for _, l := range strings.Split(ansi.Wrap(m.Text, max(10, min(inner-6, 84)), ""), "\n") {
			lines = append(lines, margin+style.Render(l))
		}
	}
	for _, s := range m.Steps {
		mark, text := theme.Red.Render("✓"), theme.Dim.Render(s.Text)
		if !s.Done {
			mark = theme.Red.Render(string(spinnerFrames[int(c.Time*spinnerFPS)%len(spinnerFrames)]))
			text = shimmer(s.Text, c.Time)
		}
		if s.Detail != "" {
			text += theme.Faint.Render(" · ") + theme.Dim.Render(s.Detail)
		}
		lines = append(lines, margin+mark+" "+text)
	}
	if m.Left != "" {
		lines = append(lines, "", margin+theme.Dim.Render(m.Left))
	}
	if m.Set != nil {
		// The latest card takes what is left of the panel after its message.
		songs := djCardRows
		if m.Set.Last {
			songs = max(songs, rows-len(lines)-7)
		}
		lines = append(lines, "")
		for _, l := range m.Set.card(min(inner-8, 84), songs, c.Time) {
			lines = append(lines, margin+l)
		}
	}
	return lines
}

// shimmer is a text with a light that goes along it.
func shimmer(s string, t float64) string {
	text := []rune(s)
	at := math.Mod(t/1.4, 1)*float64(len(text)+12) - 6
	var sb strings.Builder
	for i, r := range text {
		d := (float64(i) - at) / 4
		color := blend(theme.Label, theme.Ink.Dark, math.Exp(-d*d))
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(string(r)))
	}
	return sb.String()
}

// card draws the set with at most songs of its songs, the one that plays among
// them.
func (s DJSet) card(width, songs int, t float64) []string {
	border, inner := theme.Faint, width-2
	if inner < 20 {
		return nil
	}
	info := " " + s.Info + " "
	name := " " + ansi.Truncate(s.Name, max(0, inner-6-ansi.StringWidth(info)), "…") + " "
	fill := max(0, inner-2-ansi.StringWidth(name)-ansi.StringWidth(info))
	lines := []string{border.Render("╭─") + theme.Bold.Render(name) + border.Render(strings.Repeat("─", fill)) +
		theme.Dim.Render(info) + border.Render("─╮")}
	side := border.Render("│")
	row := func(text string) { lines = append(lines, side+Fit(text, inner)+side) }

	from, to := 0, len(s.Songs)
	if to > songs {
		from = clampInt(s.Playing-1-songs/2, 0, len(s.Songs)-songs)
		to = from + songs
	}
	const numW, timeW = 5, 6
	artistW := (inner - numW - timeW - 1) * 2 / 5
	titleW := inner - numW - timeW - 1 - artistW
	for i := from; i < to; i++ {
		song := s.Songs[i]
		number := theme.Dim.Render(fmt.Sprintf(" %2d  ", i+1))
		title, artist := theme.Text, theme.Dim
		if i+1 == s.Playing {
			number = theme.Red.Render("  " + equalizer(t) + "  ")
			title, artist = theme.Active, theme.Artist
		}
		row(number + title.Render(Fit(song.Title, titleW-1)) + " " + artist.Render(Fit(song.Artist, artistW)) +
			theme.Dim.Render(fmt.Sprintf("%*s ", timeW, song.Time)))
	}
	if more := len(s.Songs) - (to - from); more > 0 {
		row(theme.Dim.Render(fmt.Sprintf("     + %d more", more)))
	}
	if s.Last {
		keys := "  " + theme.Active.Render("enter") + theme.Dim.Render(" play   ") +
			theme.Active.Render("^A") + theme.Dim.Render(" add to Up Next   ")
		if s.Saved {
			keys += theme.Dim.Render("✓ saved as playlist")
		} else {
			keys += theme.Active.Render("^S") + theme.Dim.Render(" save as playlist")
		}
		lines = append(lines, border.Render("├"+strings.Repeat("─", inner)+"┤"))
		row(keys)
	}
	return append(lines, border.Render("╰"+strings.Repeat("─", inner)+"╯"))
}

// equalizer is a bar that jumps, for the song that plays.
func equalizer(t float64) string {
	v := 0.5 + 0.28*math.Sin(t*9) + 0.2*math.Sin(t*14.3+1)
	return string(eighthBlocks[clampInt(int(v*8)+1, 1, 8)])
}

func (c DJChat) ideas(inner int) string {
	line := "  "
	for i, idea := range c.Ideas {
		style := lipgloss.NewStyle().Foreground(theme.DimColor).Background(theme.ActiveBg)
		if i == c.Idea {
			style = theme.Active.Background(theme.SelectedBg)
		}
		if ansi.StringWidth(line)+ansi.StringWidth(idea)+3 > inner-1 {
			break
		}
		line += style.Render(" "+idea+" ") + " "
	}
	return line
}

func (c DJChat) box(inner int) []string {
	border, prompt := theme.Faint, theme.Dim
	if c.Writing {
		border, prompt = theme.Red, theme.Red
	}
	w := inner - 4
	return []string{
		" " + border.Render("╭"+strings.Repeat("─", w)+"╮"),
		" " + border.Render("│") + Fit(prompt.Render(" › ")+c.Input, w) + border.Render("│"),
		" " + border.Render("╰"+strings.Repeat("─", w)+"╯"),
	}
}

// DJBrain is an AI that can be the DJ.
type DJBrain struct {
	Name, Title string
	Models      []string
	Model       int
	Installed   bool
	Install     string // where to get it
}

func (b DJBrain) model() string {
	if m := b.Models[b.Model]; m != "" {
		return m
	}
	return "default"
}

// DJPicker is the popup that asks which AI chooses the music.
type DJPicker struct {
	brains []DJBrain
	cursor int
}

// Open lists the brains, with the one called name selected, or else the first
// one that is installed.
func (p *DJPicker) Open(brains []DJBrain, name string) {
	p.brains, p.cursor = brains, 0
	for i := len(brains) - 1; i >= 0; i-- {
		if brains[i].Installed {
			p.cursor = i
		}
	}
	for i, b := range brains {
		if b.Name == name {
			p.cursor = i
		}
	}
}

func (p *DJPicker) Selected() DJBrain { return p.brains[p.cursor] }

// SelectedModel is the name of the model chosen for the selected one.
func (p *DJPicker) SelectedModel() string {
	b := p.Selected()
	return b.Models[b.Model]
}

func (p *DJPicker) HandleKey(key string) {
	b := &p.brains[p.cursor]
	switch key {
	case "up", "k":
		p.cursor = (p.cursor + len(p.brains) - 1) % len(p.brains)
	case "down", "j", "tab":
		p.cursor = (p.cursor + 1) % len(p.brains)
	case "m", "right", "l":
		b.Model = (b.Model + 1) % len(b.Models)
	case "left", "h":
		b.Model = (b.Model + len(b.Models) - 1) % len(b.Models)
	}
}

func (p *DJPicker) View(screenW int) string {
	width := max(44, min(64, screenW-4))
	inner := width - 2
	lines := []string{"", "  " + theme.Bold.Render("Who should choose the music?"), ""}
	for i, b := range p.brains {
		mark, name := "  ", theme.Text
		if i == p.cursor {
			mark, name = theme.Red.Render("▸ "), theme.Active
		}
		state := theme.Red.Render("● ") + theme.Dim.Render("uses your account")
		if !b.Installed {
			state = theme.Dim.Render("○ " + b.Install)
		}
		lines = append(lines, "  "+mark+name.Render(Fit(b.Title, 9))+theme.Artist.Render(Fit(b.model(), 9))+state)
	}
	lines = append(lines, "")
	note := "It gets the list of your library (titles, artists, plays) and what you write here, only when you ask for something. It has no access to your files."
	for _, l := range strings.Split(ansi.Wrap(note, inner-4, ""), "\n") {
		lines = append(lines, "  "+theme.Dim.Render(l))
	}
	keys := theme.Active.Render("↑↓") + theme.Dim.Render(" choose   ")
	if len(p.Selected().Models) > 1 {
		keys += theme.Active.Render("m") + theme.Dim.Render(" model   ")
	}
	keys += theme.Active.Render("enter") + theme.Dim.Render(" keep   ") + theme.Active.Render("esc") + theme.Dim.Render(" not now")
	lines = append(lines, "", Center(keys, inner))
	return fill(Frame{Title: "Super DJ", Focused: true}.Render(width, len(lines)+2, lines), theme.PopupBg)
}
