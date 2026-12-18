package panels

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// Loader is a progress bar for something that takes a while, with what is being
// done above it and how long is left under it.
type Loader struct {
	Label    string
	Left     string
	Progress float64 // 0 to 1
	Time     float64 // seconds it has been on, which move the light on the bar
}

var spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

const (
	spinnerFPS               = 12
	loaderMinBar, loaderMaxW = 8, 56
	// The light goes along the bar once every lightPeriod seconds.
	lightPeriod = 1.6
	lightWidth  = 5 // cells
)

// Lines draws the loader in the middle of width x height cells: all of it, or
// what fits.
func (l Loader) Lines(width, height int) []string {
	lines := make([]string, max(0, height))
	if width <= 0 || height <= 0 {
		return lines
	}
	spinner := spinnerFrames[int(l.Time*spinnerFPS)%len(spinnerFrames)]
	label := theme.Red.Render(string(spinner)) + " " + theme.Text.Render(l.Label)
	percent := fmt.Sprintf(" %3d%%", int(l.Progress*100))

	var rows []string
	barW := min(loaderMaxW, width*2/3) - len(percent)
	if barW < loaderMinBar || height < 2 {
		rows = []string{label + theme.Dim.Render(percent)}
	} else {
		rows = []string{label, l.bar(barW) + theme.Dim.Render(percent)}
		if height >= 3 {
			rows = append(rows, theme.Dim.Render(l.Left))
		}
		if height >= 7 { // room to breathe
			rows = []string{rows[0], "", rows[1], "", rows[2]}
		}
	}
	top := (height - len(rows)) / 2
	for i, r := range rows {
		lines[top+i] = Center(ansi.Truncate(r, width, "…"), width)
	}
	return lines
}

// bar draws the progress in half cells, with a light that goes along it.
func (l Loader) bar(width int) string {
	halves := int(math.Round(max(0, min(1, l.Progress)) * float64(width*2)))
	light := math.Mod(l.Time/lightPeriod, 1)*float64(width+4*lightWidth) - 2*lightWidth
	accent, bright := string(theme.Accent), theme.Ink.Dark
	if !lipgloss.HasDarkBackground() && theme.Base == "" {
		bright = theme.Ink.Light
	}
	var sb strings.Builder
	for x := range width {
		ch := "━"
		switch {
		case halves >= (x+1)*2:
		case halves == x*2+1:
			ch = "╸"
		default:
			sb.WriteString(theme.Faint.Render(strings.Repeat("─", width-x)))
			return sb.String()
		}
		d := (float64(x) - light) / lightWidth
		color := blend(accent, bright, 0.7*math.Exp(-d*d))
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(ch))
	}
	return sb.String()
}
