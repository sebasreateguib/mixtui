package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/artwork"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/musicwatch"
	"github.com/sebasreateguib/mixtui/internal/ui"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// version is set by the release build.
var version = "dev"

// The main goroutine stays in the main thread, for musicwatch.
func init() { runtime.LockOSThread() }

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println("mixtui", version)
		return
	}

	cfg := config.Load()
	theme.Apply(theme.Find(cfg.Theme)) // for the question and the splash
	if !ui.IsStartMode(cfg.StartMode) {
		mode, err := ui.AskStartMode()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error running mixtui: %v\n", err)
			os.Exit(1)
		}
		if mode == "" {
			return
		}
		cfg.StartMode = mode
		_ = config.Save(cfg) // if it fails, it is asked again
	}
	var musicErr error
	if cfg.StartMode == config.StartMusic {
		if musicErr = openMusic(); errors.Is(musicErr, context.Canceled) {
			os.Exit(130) // Ctrl+C
		}
	}

	// Use alternate screen and mouse support (clicks and drags)
	images := artwork.Supported()
	app := ui.NewApp(0, 0, cfg, config.LoadHistory(), config.LoadFavorites(), config.LoadDJSets(), images, images && artwork.FilesSupported())
	app.KeepVideos()
	if musicErr != nil {
		app.MusicFailed(musicErr)
	}
	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
		// Twice the visualizer rate: at 60 the renderer's clock would drift
		// against cava's 60 fps and drop frames.
		tea.WithFPS(120),
	)

	var err error
	musicwatch.Run(func() { _, err = p.Run() })
	app.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running mixtui: %v\n", err)
		os.Exit(1)
	}
}
