package ui

import (
	"strings"

	"github.com/sebasreateguib/mixtui/internal/ui/panels"
)

const (
	minWidth  = 60
	minHeight = 16

	// wideWidth is the width from which Now Playing and Up Next get a column.
	wideWidth = 100

	playerHeight = 3
	bottomHeight = 1
	sideLists    = 3
	minQueueRows = 6

	// shortBody is the height of the body below which the artwork is small with
	// the text under it.
	shortBody = 28

	// minStripBody is the height of the body from which a terminal too narrow
	// for that column gets a strip with both below the others: the lists and
	// the visualizer still fit above it.
	minStripBody               = 28
	minStripRows, maxStripRows = 8, 16
)

// Layout is the size of every panel for a given terminal size.
type Layout struct {
	width, height int
	bodyH         int
	colsH, stripH int // the columns, and the strip below them if there is one

	leftW, mainW, rightW int // rightW is 0 on narrow terminals

	tracksH, visH            int
	nowPlayingW, nowPlayingH int  // 0 when it is not shown
	nowPlayingBeside         bool // the text goes next to the artwork
	queueW, queueH           int
	sideH                    [sideLists]int
}

// newLayout computes the layout. activeSide is the list on the left that gets
// the most room, and playlists the number of rows of the first one.
func newLayout(width, height, activeSide, playlists int) Layout {
	l := Layout{width: width, height: height}
	l.bodyH = max(0, height-playerHeight-bottomHeight)

	l.leftW = clamp(width*24/100, 22, 38)
	if width >= wideWidth {
		l.rightW = clamp(width*27/100, 28, 44)
		if l.bodyH < shortBody {
			l.rightW = clamp(width*27/100, 28, 48) // for the text next to the artwork
		}
	}
	l.mainW = width - l.leftW - l.rightW

	if !l.wide() && l.bodyH >= minStripBody {
		l.stripH = clamp(l.bodyH*30/100, minStripRows, maxStripRows)
	}
	l.colsH = l.bodyH - l.stripH

	if l.colsH >= 20 {
		l.visH = clamp(l.colsH/3, 8, 16)
	}
	l.tracksH = l.colsH - l.visH

	switch {
	case l.wide():
		l.nowPlayingW, l.queueW = l.rightW, l.rightW
		l.nowPlayingH, l.nowPlayingBeside = panels.NowPlayingHeight(l.rightW, l.bodyH, minQueueRows)
		l.queueH = l.bodyH - l.nowPlayingH
	case l.stripH > 0:
		l.nowPlayingW = width * 55 / 100
		l.queueW = width - l.nowPlayingW
		l.nowPlayingH, l.queueH = l.stripH, l.stripH
		l.nowPlayingBeside = true
	default: // Up Next takes the place of the main column
		l.queueW, l.queueH = l.mainW, l.bodyH
	}
	l.sideH = sideHeights(l.colsH, activeSide, playlists)
	return l
}

// sideHeights splits the left column. The active list grows; on short
// terminals the others shrink to their selected row.
func sideHeights(height, active, playlists int) [sideLists]int {
	var h [sideLists]int
	if height < 18 {
		for i := range h {
			h[i] = 3
		}
		h[active] = height - 3*(sideLists-1)
		return h
	}

	limit := height / 4
	if active == 0 {
		limit = height / 2
	}
	h[0] = clamp(playlists+2, 4, limit)
	rest := height - h[0]
	switch active {
	case 1:
		h[1] = rest * 2 / 3
	case 2:
		h[1] = rest / 3
	default:
		h[1] = rest / 2
	}
	h[2] = rest - h[1]
	return h
}

// wide reports whether Now Playing and Up Next have a column.
func (l Layout) wide() bool { return l.rightW > 0 }

// complete reports whether Now Playing and Up Next are on screen next to the
// rest, in their column or in the strip.
func (l Layout) complete() bool { return l.wide() || l.stripH > 0 }

func (l Layout) tooSmall() bool { return l.width < minWidth || l.height < minHeight }

// queueSize returns the size of the Up Next panel.
func (l Layout) queueSize() (width, height int) { return l.queueW, l.queueH }

// joinColumns puts columns with the same number of lines side by side.
func joinColumns(columns ...[]string) []string {
	lines := make([]string, len(columns[0]))
	var sb strings.Builder
	for i := range lines {
		sb.Reset()
		for _, c := range columns {
			sb.WriteString(c[i])
		}
		lines[i] = sb.String()
	}
	return lines
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }
