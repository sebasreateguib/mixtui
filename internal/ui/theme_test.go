package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

func trueColor(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		theme.Apply(theme.Default())
	})
}

// Moving through the themes shows them; only enter keeps one.
func TestThemePicker(t *testing.T) {
	trueColor(t)
	a := filledApp(t)
	before := a.View()

	a = send(t, a, press("t"), press("down"))
	first := theme.All()[1]
	if string(theme.Accent) != first.Accent || a.config.Theme != "" {
		t.Fatalf("accent = %v, saved theme = %q", theme.Accent, a.config.Theme)
	}
	if a = send(t, a, press("esc")); a.View() != before {
		t.Fatal("esc did not bring the previous theme back")
	}

	a = send(t, a, press("t"), press("down"), press("enter"))
	if a.config.Theme != first.Name || a.popup != popupNone || string(theme.Accent) != first.Accent {
		t.Fatalf("saved theme = %q, popup = %v, accent = %v", a.config.Theme, a.popup, theme.Accent)
	}

	// It opens on the theme in use, and goes round.
	a = send(t, a, press("t"))
	if a.themes.Selected() != first {
		t.Fatalf("opened on %q", a.themes.Selected().Name)
	}
	if a = send(t, a, press("k"), press("k")); a.themes.Selected() != theme.All()[len(theme.All())-1] {
		t.Fatalf("went round to %q", a.themes.Selected().Name)
	}
}

func TestSavedTheme(t *testing.T) {
	t.Setenv("PATH", "")
	t.Cleanup(func() { theme.Apply(theme.Default()) })
	for saved, want := range map[string]string{"tokyo-night": "tokyo-night", "gone": ""} {
		a := NewApp(0, 0, config.Config{Theme: saved}, config.History{}, nil, nil, false, false)
		a.Close()
		if a.config.Theme != want || string(theme.Accent) == "#7aa2f7" != (want != "") {
			t.Errorf("%q: theme = %q, accent = %v", saved, a.config.Theme, theme.Accent)
		}
	}
}

// The terminal's background never shows through: each line starts with the
// theme's colors, and they come back after every reset.
func TestThemeCoversTheScreen(t *testing.T) {
	trueColor(t)
	a := send(t, filledApp(t), press("t"), press("down"), press("enter"))
	canvas, _, _ := strings.Cut(theme.Canvas.Render("x"), "x")
	const reset = "\x1b[0m"

	for _, k := range []string{"4", "5", "z", "/", "?", "q", "t"} {
		b := send(t, a, press(k))
		for i, l := range strings.Split(b.View(), "\n") {
			l, ok := strings.CutSuffix(l, reset)
			if !ok || !strings.HasPrefix(l, canvas) {
				t.Fatalf("key %s: line %d does not have the background", k, i)
			}
			if strings.Count(l, reset) != strings.Count(l, reset+canvas) {
				t.Fatalf("key %s: line %d loses the background", k, i)
			}
		}
	}
	small := send(t, a, tea.WindowSizeMsg{Width: 30, Height: 8})
	if !strings.HasPrefix(small.View(), canvas) {
		t.Fatal("no background when the terminal is too small")
	}
}
