package panels

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

func TestVisualizerStylesRenderPanelAtRequestedSize(t *testing.T) {
	levels := []byte{10, 70, 180, 255, 120, 35, 200, 80}

	for _, style := range visualizerStyles {
		t.Run(string(style), func(t *testing.T) {
			got := RenderVisualizerPanel(64, 8, levels, "", style, NewMotion(), false, 0)
			lines := strings.Split(got, "\n")
			if len(lines) != 8 {
				t.Fatalf("got %d rows, want 8", len(lines))
			}
			for i, line := range lines {
				if width := ansi.StringWidth(line); width != 64 {
					t.Errorf("row %d has width %d, want 64", i, width)
				}
			}
			if !strings.Contains(got, string(style)) {
				t.Errorf("panel does not identify style %q", style)
			}
		})
	}
}

func TestVisualizerStyleCycle(t *testing.T) {
	if got := NextVisualizerStyle(string(VisualizerCava)); got != VisualizerBarGraph {
		t.Fatalf("next style after Cava = %q, want %q", got, VisualizerBarGraph)
	}
	if got := NextVisualizerStyle(string(VisualizerYinYang)); got != VisualizerCava {
		t.Fatalf("next style after YinYang = %q, want %q", got, VisualizerCava)
	}
	if got := NextVisualizerStyle("invalid"); got != VisualizerBarGraph {
		t.Fatalf("next style after invalid value = %q, want %q", got, VisualizerBarGraph)
	}
}

// Every style must draw its own shape: if two only differ by colour, cycling
// through them looks like nothing changed.
func TestVisualizerStylesLookDifferent(t *testing.T) {
	levels := []byte{10, 70, 180, 255, 120, 35, 200, 80, 140, 20, 220, 90}
	for _, size := range []struct{ w, h int }{{60, 4}, {60, 6}, {60, 10}, {120, 8}} {
		seen := map[string]VisualizerStyle{}
		for _, style := range visualizerStyles {
			body := renderStyle(style, levels, size.w, size.h, NewMotion(), 0)
			lines := strings.Split(body, "\n")
			if len(lines) != size.h {
				t.Fatalf("%s %dx%d: got %d rows", style, size.w, size.h, len(lines))
			}
			for i, line := range lines {
				if w := ansi.StringWidth(line); w != size.w {
					t.Errorf("%s %dx%d row %d has width %d", style, size.w, size.h, i, w)
				}
			}
			shape := ansi.Strip(body)
			if other, ok := seen[shape]; ok {
				t.Errorf("%s and %s draw the same shape at %dx%d", style, other, size.w, size.h)
			}
			seen[shape] = style
		}
	}
}

// Cava draws the bar graph's wide bars, without its frequency labels.
func TestCavaLooksLikeBarGraphWithoutNumbers(t *testing.T) {
	levels := []byte{10, 70, 180, 255, 120, 35, 200, 80, 140, 20, 220, 90}
	const w, h = 60, 8
	cava := renderStyle(VisualizerCava, levels, w, h, NewMotion(), 0)
	lines := strings.Split(cava, "\n")
	if len(lines) != h {
		t.Fatalf("got %d rows, want %d", len(lines), h)
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got != w {
			t.Errorf("row %d has width %d, want %d", i, got, w)
		}
	}
	plain := ansi.Strip(cava)
	if strings.ContainsAny(plain, "0123456789k") {
		t.Errorf("cava shows labels:\n%s", plain)
	}
	if !strings.Contains(plain, "████") {
		t.Errorf("cava does not draw wide bars:\n%s", plain)
	}

	// Same bars as the bar graph: its rows above the labels match cava's
	// once both have the same height for the bars.
	graph := strings.Split(ansi.Strip(renderStyle(VisualizerBarGraph, levels, w, h+1, NewMotion(), 0)), "\n")
	if got := strings.Join(graph[:h], "\n"); got != plain {
		t.Errorf("cava bars differ from the bar graph's:\ncava:\n%s\nbar graph:\n%s", plain, got)
	}
	if !strings.ContainsAny(graph[h], "0123456789") {
		t.Errorf("bar graph lost its frequency labels: %q", graph[h])
	}
}

func TestVisualizerStylesHandleNoAudioAndTinySizes(t *testing.T) {
	for _, style := range visualizerStyles {
		for _, levels := range [][]byte{nil, {0, 0, 0}, {255}} {
			for _, size := range []struct{ w, h int }{{1, 1}, {5, 2}, {12, 3}, {30, 4}} {
				body := renderStyle(style, levels, size.w, size.h, NewMotion(), 0)
				if got := strings.Count(body, "\n") + 1; got != size.h {
					t.Errorf("%s %dx%d levels=%v: got %d rows", style, size.w, size.h, levels, got)
				}
			}
		}
	}
}

// barRuns counts the bars in the bottom row of a drawing: runs of blocks.
func barRuns(body string) int {
	rows := strings.Split(ansi.Strip(body), "\n")
	runs, in := 0, false
	for _, r := range rows[len(rows)-1] {
		block := r != ' '
		if block && !in {
			runs++
		}
		in = block
	}
	return runs
}

// While a panel grows, a fixed count of bars stretches with it: the same bars,
// each on the same frequencies, in the same order, never laid out again.
func TestStretchedBarsKeepTheirCount(t *testing.T) {
	levels := make([]byte, 120)
	for i := range levels {
		levels[i] = 255
	}
	const bars, h = 14, 6
	for w := 69; w <= 290; w += 3 {
		body := renderStyle(VisualizerCava, levels, w, h, NewMotion(), bars)
		lines := strings.Split(body, "\n")
		if len(lines) != h {
			t.Fatalf("width %d: %d rows", w, len(lines))
		}
		for i, l := range lines {
			if got := ansi.StringWidth(l); got != w {
				t.Fatalf("width %d: row %d is %d wide", w, i, got)
			}
		}
		if got := barRuns(body); got != bars {
			t.Fatalf("width %d: %d bars, want %d", w, got, bars)
		}
	}
}

// Where the box reaches its size, the stretched bars are those drawn at rest:
// the end of the transition does not jump.
func TestStretchedBarsEndAsTheyRest(t *testing.T) {
	levels := []byte{10, 70, 180, 255, 120, 35, 200, 80, 140, 20, 220, 90}
	for _, style := range []VisualizerStyle{VisualizerCava, VisualizerBarGraph} {
		for _, w := range []int{70, 100, 289} {
			rest := RenderVisualizerPanel(w, 12, levels, "", style, NewMotion(), false, 0)
			moving := RenderVisualizerPanel(w, 12, levels, "", style, NewMotion(), false, WideBars(w))
			if rest != moving {
				t.Errorf("%s at %d: the last frame differs from the panel at rest", style, w)
			}
		}
	}
}

// Every style takes its colors from the theme. The default one has none of its
// own, and there each style keeps those it was designed with.
func TestVisualizerStylesFollowTheTheme(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(profile)
	defer theme.Apply(theme.Default())

	levels := []byte{10, 70, 180, 255, 120, 35, 200, 80, 140, 20, 220, 90}
	colors := regexp.MustCompile(`[34]8;2;\d+;\d+;\d+`)
	for _, style := range visualizerStyles {
		draw := func(th theme.Theme) []string {
			theme.Apply(th)
			motion := NewMotion()
			for range 20 {
				motion.Step(style, levels, 0.05, true)
			}
			return colors.FindAllString(renderStyle(style, levels, 80, 14, motion, 0), -1)
		}
		original := draw(theme.Default())
		seen := map[string]string{}
		for _, th := range theme.All() {
			used := draw(th)
			if len(used) == 0 {
				t.Fatalf("%s has no colors in %s", style, th.Title)
			}
			key := strings.Join(used, " ")
			if other, ok := seen[key]; ok {
				t.Errorf("%s looks the same in %s and %s", style, th.Title, other)
			}
			seen[key] = th.Title
			if th.IsDefault() {
				continue
			}
			for _, c := range used {
				if slices.Contains(original, c) {
					t.Errorf("%s keeps %s in %s", style, c, th.Title)
					break
				}
			}
		}
	}
}
