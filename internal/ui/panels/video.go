package panels

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// ScreenBorder is the room the frame around the picture takes on each side.
const ScreenBorder = 1

// VideoView is the panel of the YouTube video: the picture, centered in a
// frame of its own that sets it apart from the panels, or a message.
type VideoView struct {
	Title, Channel string
	Message        string  // shown instead of the picture
	Quality        string  // shown in the title, such as "720p"
	Loader         *Loader // shown instead of Message

	// The picture takes Cols x Rows cells, inside its frame. ImageID is its
	// image in the terminal, 0 while there is none: Message is then shown
	// in the frame. Without Cols and Rows there is no frame.
	ImageID    uint32
	Cols, Rows int

	Faded bool // behind a popup, where the picture is hidden
}

func (v VideoView) Render(width, height int) string {
	inner := width - 2
	frame := Frame{Title: "Video", Faded: v.Faded}
	if v.Quality != "" {
		frame.Title += " · " + v.Quality
	}
	if v.Title != "" {
		footer := v.Title
		if v.Channel != "" {
			footer += " · " + v.Channel
		}
		frame.Footer = footer
	}
	rows := height - 2

	screenW, screenH := v.Cols+2*ScreenBorder, v.Rows+2*ScreenBorder
	if v.Cols <= 0 || v.Rows <= 0 || screenW > inner || screenH > rows {
		text := v.Message
		if v.Faded && text == "" {
			text = v.Title
		}
		lines := message(text, inner, rows)
		if v.Loader != nil && !v.Faded {
			lines = v.Loader.Lines(inner, rows)
		}
		if v.Faded {
			lines = Fade(lines)
		}
		return frame.Render(width, height, lines)
	}

	var picture []string
	if v.ImageID != 0 && !v.Faded {
		picture = strings.Split(artwork.Cells(v.ImageID, v.Cols, v.Rows), "\n")
	} else {
		text := v.Message
		if v.Faded {
			text = ""
		}
		picture = message(text, v.Cols, v.Rows)
		if v.Loader != nil && !v.Faded {
			picture = v.Loader.Lines(v.Cols, v.Rows)
		}
	}
	border := theme.Dim
	if v.Faded {
		border = theme.Backdrop
	}
	screen := screenLines(picture, v.Cols, border)

	pad := strings.Repeat(" ", (inner-screenW)/2)
	top := (rows - screenH) / 2
	lines := make([]string, rows)
	for i, l := range screen {
		lines[top+i] = pad + l
	}
	return frame.Render(width, height, lines)
}

// screenLines draws a rounded frame around a picture cols cells wide.
func screenLines(picture []string, cols int, border lipgloss.Style) []string {
	line := strings.Repeat("─", cols)
	side := border.Render("│")
	out := make([]string, 0, len(picture)+2)
	out = append(out, border.Render("╭"+line+"╮"))
	for _, p := range picture {
		out = append(out, side+Fit(p, cols)+side)
	}
	return append(out, border.Render("╰"+line+"╯"))
}
