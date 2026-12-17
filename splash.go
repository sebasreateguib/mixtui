package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/unix"

	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

const (
	// bannerLineDelay draws the banner line by line.
	bannerLineDelay = 40 * time.Millisecond

	// musicTimeout is how long Music may take to open its library.
	musicTimeout = 20 * time.Second
)

func musicRunning() bool {
	return exec.Command("pgrep", "-x", "Music").Run() == nil
}

// ensureMusic opens Music if it is closed, showing the banner meanwhile.
func ensureMusic() error {
	if musicRunning() {
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The alternate screen, so that what the terminal had comes back.
	fmt.Print("\033[?1049h\033[?25l\033[2J")
	defer fmt.Print("\033[?25h\033[?1049l")
	printSplash("Starting Apple Music…")

	// -g: without taking the focus; -j: hidden, so no window shows up.
	if err := exec.CommandContext(ctx, "open", "-g", "-j", "-a", "Music").Run(); err != nil {
		if ctx.Err() != nil {
			return context.Canceled
		}
		return errors.New("could not open Apple Music")
	}
	return waitForMusic(ctx)
}

// waitForMusic waits until Music has its library, because the player asks for
// it only once, when it starts.
func waitForMusic(ctx context.Context) error {
	wait, cancel := context.WithTimeout(ctx, musicTimeout)
	defer cancel()
	for {
		// Asking a closed Music would open it, with its window.
		if musicRunning() && libraryReady(wait) {
			return nil
		}
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return context.Canceled
			}
			if !musicRunning() {
				return errors.New("Apple Music did not start")
			}
			return nil // slow, or waiting for a permission: the player can retry
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func libraryReady(ctx context.Context) bool {
	out, err := exec.CommandContext(ctx, "osascript", "-e", `tell application "Music" to (count of playlists) > 0`).Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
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
