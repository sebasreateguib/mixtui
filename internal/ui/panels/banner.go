package panels

import (
	"strings"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// banner is the name of the app in the figlet font "ANSI Shadow", shown at the
// top of the track list, except in YouTube, when there is room for it, and while Music opens.
var banner = []string{
	"███╗   ███╗██╗██╗  ██╗████████╗██╗   ██╗██╗",
	"████╗ ████║██║╚██╗██╔╝╚══██╔══╝██║   ██║██║",
	"██╔████╔██║██║ ╚███╔╝    ██║   ██║   ██║██║",
	"██║╚██╔╝██║██║ ██╔██╗    ██║   ██║   ██║██║",
	"██║ ╚═╝ ██║██║██╔╝ ██╗   ██║   ╚██████╔╝██║",
	"╚═╝     ╚═╝╚═╝╚═╝  ╚═╝   ╚═╝    ╚═════╝ ╚═╝",
}

const (
	// bannerWidth is the width of the widest line of banner, in cells.
	bannerWidth = 43
	// bannerPadding is the room left on each side of the banner.
	bannerPadding = 1
	// bannerTop is the blank lines between the frame and the banner.
	bannerTop = 1
	// bannerRows is what the banner takes: its lines, the blank ones above and
	// a blank one below.
	bannerRows = bannerTop + 6 + 1
	// minRowsWithBanner is the fewest tracks that must still fit, even with
	// the line of the filter, for the banner to be shown.
	minRowsWithBanner = 6
)

// bannerHeight returns the rows the banner takes in a track list of
// width x height cells, frame included: bannerRows, or 0 when it is hidden
// because the panel is too narrow or too short. The line of the filter is
// always counted, so that filtering does not make the banner come and go.
func bannerHeight(width, height int) int {
	inner := width - 2
	// The frame, the column titles and the line of the filter.
	rows := height - 2 - 1 - 1 - bannerRows
	if inner < bannerWidth+2*bannerPadding || rows < minRowsWithBanner {
		return 0
	}
	return bannerRows
}

// Banner returns the lines of the banner, all as wide: the blocks in the accent
// color and their shadow dim.
func Banner() []string {
	lines := make([]string, len(banner))
	for i, l := range banner {
		lines[i] = Fit(shade(l), bannerWidth)
	}
	return lines
}

// renderBanner returns the lines of the banner centered in width cells, with
// the blank ones around it.
func renderBanner(width int) []string {
	lines := make([]string, bannerTop, bannerRows)
	for _, l := range Banner() {
		lines = append(lines, Center(l, width))
	}
	for len(lines) < bannerRows {
		lines = append(lines, "")
	}
	return lines
}

// shade colors a line of the banner: the blocks in the accent color and the
// lines of their shadow dim. Each run of one kind of character is styled once,
// so that the line needs few escape codes.
func shade(line string) string {
	var sb strings.Builder
	runes := []rune(line)
	for i := 0; i < len(runes); {
		kind := shadeKind(runes[i])
		j := i + 1
		for j < len(runes) && shadeKind(runes[j]) == kind {
			j++
		}
		text := string(runes[i:j])
		switch kind {
		case 0:
			sb.WriteString(text)
		case 1:
			sb.WriteString(theme.Red.Render(text))
		default:
			sb.WriteString(theme.Dim.Render(text))
		}
		i = j
	}
	return sb.String()
}

// shadeKind is 0 for a space, 1 for a block and 2 for a line of the shadow.
func shadeKind(r rune) int {
	switch r {
	case ' ':
		return 0
	case '█':
		return 1
	default:
		return 2
	}
}
