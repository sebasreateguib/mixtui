package theme

import (
	"math"
	"regexp"
	"testing"
)

func luminance(hex string) float64 {
	c := channels(hex)
	for i, v := range c {
		v /= 255
		if v <= 0.04045 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func TestThemesAreComplete(t *testing.T) {
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	names := map[string]bool{}
	for _, th := range All() {
		if names[th.Name] || th.Title == "" {
			t.Errorf("%q: repeated name, or no title", th.Name)
		}
		names[th.Name] = true
		if th.IsDefault() {
			continue
		}
		for _, c := range []string{th.BG, th.Accent, th.BrightFG, th.FG, th.Green, th.Yellow, th.Red} {
			if !hex.MatchString(c) {
				t.Errorf("%s: bad color %q", th.Name, c)
			}
		}
	}
	if !Default().IsDefault() || Find("no such theme") != Default() {
		t.Error("an unknown name is not the default theme")
	}
}

// Text has to be readable on the background, and on the selected row.
func TestThemesAreReadable(t *testing.T) {
	for _, th := range All()[1:] {
		selected := mix(th.BG, th.Accent, 0.22)
		for _, c := range []struct {
			what, fg, bg string
			least        float64
		}{
			{"text", th.BrightFG, th.BG, 7},
			{"dim text", th.FG, th.BG, 4.5},
			{"accent", th.Accent, th.BG, 4.5},
			{"selected text", th.BrightFG, selected, 4.5},
			{"selected dim text", th.FG, selected, 3},
			{"selected accent", th.Accent, selected, 3},
		} {
			if got := contrast(c.fg, c.bg); got < c.least {
				t.Errorf("%s: %s has a contrast of %.1f, want %.1f", th.Name, c.what, got, c.least)
			}
		}
	}
}
