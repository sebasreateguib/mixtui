package applescript

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// openTimeout is how long Music may take to open its library.
const openTimeout = 20 * time.Second

// ErrNotOpen is the answer to everything until Open.
var ErrNotOpen = errors.New("Apple Music is not open")

// Any question to a closed Music opens it, with its window, and makes macOS ask
// for permission. So nothing is sent until Open: who only wants YouTube or the
// radio never sees Music.
var (
	opened  atomic.Bool
	opening sync.Mutex
)

// osascript runs a script and returns what it prints. Everything that talks to
// Music goes through it, or through GetNowPlaying.
func osascript(args ...string) ([]byte, error) {
	if !opened.Load() {
		return nil, ErrNotOpen
	}
	return exec.Command("osascript", args...).Output()
}

// Running reports whether Music is open, without asking it.
func Running() bool {
	return exec.Command("pgrep", "-x", "Music").Run() == nil
}

// Open opens Music, unless it is, and waits for its library. After that, the
// other functions work. It can be called again, also after a failure.
func Open(ctx context.Context) error {
	opening.Lock()
	defer opening.Unlock()
	if opened.Load() {
		return nil
	}
	if !Running() {
		// -g: without taking the focus; -j: hidden, so no window shows up.
		if err := exec.CommandContext(ctx, "open", "-g", "-j", "-a", "Music").Run(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("could not open Apple Music")
		}
		if err := waitForLibrary(ctx); err != nil {
			return err
		}
	}
	opened.Store(true)
	return nil
}

// waitForLibrary waits until Music has its library, because the player asks for
// it only once.
func waitForLibrary(ctx context.Context) error {
	wait, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	for {
		if Running() && libraryReady(wait) {
			return nil
		}
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !Running() {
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
