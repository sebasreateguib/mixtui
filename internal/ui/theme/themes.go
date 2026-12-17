package theme

import (
	"fmt"
	"strconv"
)

// Theme is a named palette, in #RRGGBB. The default one has no colors of its
// own: see Apply.
type Theme struct {
	Name  string // in the preferences, empty for the default one
	Title string // on the screen

	BG       string
	Accent   string // titles, the progress bar, the selection
	BrightFG string // ordinary text
	FG       string // secondary text
	// The spectrum, from quiet to loud.
	Green, Yellow, Red string
}

// themes are the ones to choose from, in order. The palettes, except for the
// default one, are from cliamp (https://github.com/bjarneo/cliamp), MIT
// License, Copyright (c) Bjarne Øverli.
var themes = []Theme{
	{Title: "Default"},
	{
		Name: "catppuccin", Title: "Catppuccin",
		BG: "#1e1e2e", Accent: "#89b4fa", BrightFG: "#cdd6f4", FG: "#9399b2",
		Green: "#a6e3a1", Yellow: "#f9e2af", Red: "#f38ba8",
	},
	{
		Name: "hackerman", Title: "Hackerman",
		BG: "#0b0c16", Accent: "#82fb9c", BrightFG: "#ddf7ff", FG: "#8e95b8",
		Green: "#2ec27e", Yellow: "#f7df50", Red: "#ff5f78",
	},
	{
		Name: "kanagawa", Title: "Kanagawa",
		BG: "#1f1f28", Accent: "#7e9cd8", BrightFG: "#dcd7ba", FG: "#938aa9",
		Green: "#76946a", Yellow: "#c0a36e", Red: "#e46876",
	},
	{
		Name: "matte-black", Title: "Matte Black",
		BG: "#121212", Accent: "#e68e0d", BrightFG: "#bebebe", FG: "#838383",
		Green: "#8faf5f", Yellow: "#ffc107", Red: "#d35f5f",
	},
	{
		Name: "neon-blade-runner", Title: "Neon Blade Runner",
		BG: "#121212", Accent: "#e8609a", BrightFG: "#b8c4d0", FG: "#758494",
		Green: "#4eb8a8", Yellow: "#d4a040", Red: "#d65f7e",
	},
	{
		Name: "tokyo-night", Title: "Tokyo Night",
		BG: "#1a1b26", Accent: "#7aa2f7", BrightFG: "#cfc9c2", FG: "#848cb8",
		Green: "#9ece6a", Yellow: "#e0af68", Red: "#f7768e",
	},
}

// defaultSpectrum is a sunset from violet through pink to the red accent and
// orange peaks.
var defaultSpectrum = []string{"#7B5BE6", "#D6409F", "#FA243C", "#FF9A3D"}

// All returns the themes to choose from.
func All() []Theme { return themes }

// Default returns the theme that follows the terminal.
func Default() Theme { return themes[0] }

// Find returns the theme saved as name, or the default one if there is none.
func Find(name string) Theme {
	for _, t := range themes {
		if t.Name == name {
			return t
		}
	}
	return Default()
}

func (t Theme) IsDefault() bool { return t.Name == "" }

// Swatch returns a few colors that tell the theme from the others.
func (t Theme) Swatch() []string {
	if t.IsDefault() {
		return defaultSpectrum
	}
	return []string{t.Accent, t.Green, t.Yellow, t.Red}
}

// mix returns the color p of the way from one to another, both in #RRGGBB.
func mix(from, to string, p float64) string {
	a, b := channels(from), channels(to)
	var c [3]int
	for i := range c {
		c[i] = int(a[i] + (b[i]-a[i])*p + 0.5)
	}
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}

// channels returns the red, green and blue of a #RRGGBB color, 0 to 255.
func channels(hex string) [3]float64 {
	var c [3]float64
	for i := range c {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c[i] = float64(v)
	}
	return c
}
