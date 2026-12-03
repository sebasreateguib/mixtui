package panels

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func checkBlock(t *testing.T, block string, width, height int) []string {
	t.Helper()
	lines := strings.Split(block, "\n")
	if len(lines) != height {
		t.Fatalf("%d lines, want %d", len(lines), height)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != width {
			t.Fatalf("line %d is %d cells wide, want %d: %q", i, w, width, ansi.Strip(l))
		}
		lines[i] = ansi.Strip(l)
	}
	return lines
}

// The picture is centered in a frame of its own.
func TestVideoScreen(t *testing.T) {
	v := VideoView{Title: "Song", Channel: "Chan", ImageID: 0x123456, Cols: 32, Rows: 9}
	lines := checkBlock(t, v.Render(60, 13), 60, 13)

	gap := strings.Repeat(" ", (58-34)/2)
	edge := strings.Repeat("─", 32)
	if lines[1] != "│"+gap+"╭"+edge+"╮"+gap+"│" || lines[11] != "│"+gap+"╰"+edge+"╯"+gap+"│" {
		t.Fatalf("no frame centered around the picture:\n%s\n%s", lines[1], lines[11])
	}
	for _, l := range lines[2:11] {
		if strings.Count(l, "│") != 4 || !strings.ContainsRune(l, 0x10EEEE) {
			t.Fatalf("picture row without its frame or its cells: %q", l)
		}
	}

	v.ImageID, v.Message = 0, "Loading…"
	lines = checkBlock(t, v.Render(60, 13), 60, 13)
	if !strings.Contains(lines[1], "╭") || !strings.Contains(strings.Join(lines, "\n"), "Loading…") {
		t.Fatal("loading does not show the empty frame with its message")
	}

	// No room for the frame: the message alone.
	v.Cols, v.Rows = 0, 0
	lines = checkBlock(t, v.Render(60, 13), 60, 13)
	if strings.Contains(strings.Join(lines[1:12], ""), "╭") {
		t.Fatal("a frame without a picture size")
	}
}
