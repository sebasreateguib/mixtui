package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/unix"

	"github.com/sebasreateguib/mixtui/internal/applescript"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// bannerLineDelay draws the banner line by line.
const bannerLineDelay = 40 * time.Millisecond

// openMusic opens Music if it is closed, showing the banner meanwhile. Its
// error is context.Canceled if the user gives up.
func openMusic() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !applescript.Running() {
		// The alternate screen, so that what the terminal had comes back.
		fmt.Print("\033[?1049h\033[?25l\033[2J")
		defer fmt.Print("\033[?25h\033[?1049l")
		printSplash("Starting Apple Music…")
	}
	return applescript.Open(ctx)
}

// printSplash draws the banner and status in the middle of the screen, in the
// colors of the theme.
func printSplash(status string) {
	cols, rows := 80, 24
	if ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil && ws.Col > 0 && ws.Row > 0 {
		cols, rows = int(ws.Col), int(ws.Row)
	}
	fmt.Print("\033[H" + panels.Canvas(panels.Blank(cols, rows)))

	banner := panels.Banner()
	bannerW := ansi.StringWidth(banner[0])
	if cols < bannerW || rows < len(banner)+2 {
		banner = nil // only the status
	}
	height := 1
	if banner != nil {
		height += len(banner) + 1
	}
	row := max(1, (rows-height)/2+1)
	// put writes text, already styled, centered in the next row.
	put := func(text string) {
		text = ansi.Truncate(text, cols, "…")
		fmt.Printf("\033[%d;%dH%s", row, (cols-ansi.StringWidth(text))/2+1, panels.Canvas(text))
		row++
	}

	for _, l := range banner {
		put(l)
		time.Sleep(bannerLineDelay)
	}
	if banner != nil {
		row++
	}
	put(theme.Dim.Render(status))
}
