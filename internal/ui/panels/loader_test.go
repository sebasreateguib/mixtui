package panels

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestLoaderFits(t *testing.T) {
	for w := 0; w <= 120; w += 3 {
		for h := 0; h <= 12; h++ {
			for _, p := range []float64{0, 0.013, 0.5, 0.99, 1} {
				l := Loader{Label: "Waiting for YouTube to let it play · try 3", Left: "about 3 s left", Progress: p, Time: p * 7}
				lines := l.Lines(w, h)
				if len(lines) != h {
					t.Fatalf("%dx%d: %d lines", w, h, len(lines))
				}
				for _, line := range lines {
					if got := ansi.StringWidth(line); got > w || (line != "" && got != w) {
						t.Fatalf("%dx%d: a line is %d wide: %q", w, h, got, ansi.Strip(line))
					}
				}
			}
		}
	}
}

func TestLoaderBarFills(t *testing.T) {
	cells := func(p float64) float64 {
		s := ansi.Strip(Loader{Progress: p, Time: 1}.bar(40))
		if ansi.StringWidth(s) != 40 {
			t.Fatalf("at %v the bar is %q", p, s)
		}
		return float64(strings.Count(s, "━")) + float64(strings.Count(s, "╸"))/2
	}
	for _, tc := range []struct{ p, want float64 }{{-1, 0}, {0, 0}, {0.5, 20}, {0.5125, 20.5}, {1, 40}, {2, 40}} {
		if got := cells(tc.p); got != tc.want {
			t.Errorf("at %v: %v cells, want %v", tc.p, got, tc.want)
		}
	}
}
