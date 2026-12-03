package panels

import (
	"strings"

	"github.com/sebasreateguib/applemusictui/internal/artwork"
)

// VideoView is the panel of the YouTube video: the picture, centered, or a
// message in its place.
type VideoView struct {
	Title, Channel string
	Message        string // shown instead of the picture

	// ImageID is the video's image in the terminal, 0 for none, placed on
	// Cols x Rows cells.
	ImageID    uint32
	Cols, Rows int

	Faded bool // behind a popup, where the picture is hidden
}

func (v VideoView) Render(width, height int) string {
	inner := width - 2
	frame := Frame{Title: "Video", Faded: v.Faded}
	if v.Title != "" {
		footer := v.Title
		if v.Channel != "" {
			footer += " · " + v.Channel
		}
		frame.Footer = footer
	}
	rows := height - 2

	if v.ImageID == 0 || v.Faded || v.Cols <= 0 {
		text := v.Message
		if v.Faded && text == "" {
			text = v.Title
		}
		lines := message(text, inner, rows)
		if v.Faded {
			lines = Fade(lines)
		}
		return frame.Render(width, height, lines)
	}

	cells := strings.Split(artwork.Cells(v.ImageID, v.Cols, v.Rows), "\n")
	pad := strings.Repeat(" ", max(0, (inner-v.Cols)/2))
	top := max(0, (rows-len(cells))/2)
	lines := make([]string, rows)
	for i, c := range cells {
		if top+i < rows {
			lines[top+i] = pad + c
		}
	}
	return frame.Render(width, height, lines)
}
