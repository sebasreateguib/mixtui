// Package theme holds the colors shared by the whole UI. With the default
// theme, ordinary text uses the terminal's own foreground and background, so
// light and dark terminals both stay readable. The others paint their own.
package theme

import "github.com/charmbracelet/lipgloss"

// The colors of the current theme. Apply changes them, so they have to be read
// when rendering, not kept.
var (
	Accent     lipgloss.Color
	AccentSoft lipgloss.TerminalColor
	DimColor   lipgloss.TerminalColor
	FaintColor lipgloss.TerminalColor
	// Selection backgrounds, for the focused panel and for the others.
	SelectedBg lipgloss.TerminalColor
	ActiveBg   lipgloss.TerminalColor
	// Popups: their own background, and what is left of the screen behind them.
	PopupBg       lipgloss.TerminalColor
	BackdropColor lipgloss.TerminalColor

	// Spectrum colors the bar graph, from quiet to loud, and Label the text
	// under it. The visualizer needs them in hex. Shade is a fainter Label.
	Spectrum []string
	Label    string
	Shade    string
	// Low, Mid and High are the quiet, middle and loud parts of the spectrum
	// for the other styles, and Ink what is the color of the text in them.
	Low, Mid, High string
	Ink            lipgloss.AdaptiveColor
	// Base is the background in hex, empty in the default theme, which has none.
	Base string
)

var (
	// Canvas is under everything: it has no colors in the default theme.
	Canvas lipgloss.Style

	Text     = lipgloss.NewStyle()
	Bold     = lipgloss.NewStyle().Bold(true)
	Backdrop lipgloss.Style

	Dim    lipgloss.Style
	Faint  lipgloss.Style
	Red    lipgloss.Style // the accent, which is red in the default theme
	Artist lipgloss.Style
	Active lipgloss.Style
)

func init() { Apply(Default()) }

// Apply makes t the current theme. Whatever was rendered before has to be
// rendered again.
func Apply(t Theme) {
	if t.IsDefault() {
		Accent = lipgloss.Color("#FA243C")
		AccentSoft = lipgloss.AdaptiveColor{Light: "#D7142E", Dark: "#FF4D67"}
		DimColor = lipgloss.AdaptiveColor{Light: "#6B7077", Dark: "#7D838B"}
		FaintColor = lipgloss.AdaptiveColor{Light: "#C9CDD2", Dark: "#3A3F46"}
		SelectedBg = lipgloss.AdaptiveColor{Light: "#FFD3DA", Dark: "#5A1623"}
		ActiveBg = lipgloss.AdaptiveColor{Light: "#ECEDEF", Dark: "#26292E"}
		PopupBg = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#15171B"}
		BackdropColor = lipgloss.AdaptiveColor{Light: "#CDD1D6", Dark: "#474B53"}
		Spectrum = defaultSpectrum
		Label, Shade = "#7D838B", "#565C64"
		Low, Mid, High = "#3FB97C", "#F4C95D", "#FA243C"
		Ink = lipgloss.AdaptiveColor{Light: "#2B2E33", Dark: "#ECEDEF"}
		Base = ""
		Canvas = lipgloss.NewStyle()
	} else {
		Accent = lipgloss.Color(t.Accent)
		AccentSoft = Accent
		DimColor = lipgloss.Color(t.FG)
		FaintColor = lipgloss.Color(mix(t.BG, t.FG, 0.35))
		SelectedBg = lipgloss.Color(mix(t.BG, t.Accent, 0.22))
		ActiveBg = lipgloss.Color(mix(t.BG, t.FG, 0.15))
		PopupBg = lipgloss.Color(mix(t.BG, t.BrightFG, 0.04))
		BackdropColor = lipgloss.Color(mix(t.BG, t.FG, 0.45))
		Low, Mid, High = t.Green, t.Yellow, t.Red
		Spectrum = []string{Low, Mid, High}
		Ink = lipgloss.AdaptiveColor{Light: t.BrightFG, Dark: t.BrightFG}
		Label, Shade = t.FG, mix(t.BG, t.FG, 0.45)
		Base = t.BG
		Canvas = lipgloss.NewStyle().
			Foreground(lipgloss.Color(t.BrightFG)).
			Background(lipgloss.Color(t.BG))
	}

	Backdrop = lipgloss.NewStyle().Foreground(BackdropColor)
	Dim = lipgloss.NewStyle().Foreground(DimColor)
	Faint = lipgloss.NewStyle().Foreground(FaintColor)
	Red = lipgloss.NewStyle().Foreground(Accent)
	Artist = lipgloss.NewStyle().Foreground(AccentSoft)
	Active = lipgloss.NewStyle().Foreground(AccentSoft).Bold(true)
}
