package panels

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func renderedRows(t *testing.T, v LyricsView, width, height int) []string {
	t.Helper()
	rows := strings.Split(v.Render(width, height), "\n")
	if len(rows) != height {
		t.Fatalf("%d rows, want %d", len(rows), height)
	}
	for i, r := range rows {
		if w := ansi.StringWidth(r); w != width {
			t.Fatalf("row %d is %d wide, want %d", i, w, width)
		}
		rows[i] = strings.TrimSpace(strings.Trim(ansi.Strip(r), "│▐"))
	}
	return rows
}

func TestSyncedLyricsKeepTheCurrentLineInTheMiddle(t *testing.T) {
	lines := []string{"one", "two", "", "four", "five", "six", "seven"}
	const height = 9 // 7 rows inside the frame: the middle one is 1+3
	for current := range lines {
		rows := renderedRows(t, LyricsView{Lines: lines, Synced: true, Current: current}, 30, height)
		want := lines[current]
		if want == "" {
			want = lyricsPause
		}
		if rows[1+3] != want {
			t.Errorf("current %d: middle row %q, want %q", current, rows[4], want)
		}
	}
	// Before the first line, it waits in the middle.
	rows := renderedRows(t, LyricsView{Lines: lines, Synced: true, Current: -1}, 30, height)
	if rows[4] != "one" {
		t.Errorf("before the first line: middle row %q", rows[4])
	}
}

func TestLyricsWrap(t *testing.T) {
	long := "a line far too long to fit in such a narrow panel"
	rows := wrapLyrics([]string{long, "short"}, 16)
	if len(rows) < 4 || rows[len(rows)-1] != (lyricsRow{"short", 1}) {
		t.Fatalf("rows: %+v", rows)
	}
	for _, r := range rows {
		if ansi.StringWidth(r.text) > 16 {
			t.Errorf("row %q is wider than 16", r.text)
		}
	}
	// Each wrapped row of the current line is highlighted, the first in the middle.
	v := LyricsView{Lines: []string{"x", long, "y"}, Synced: true, Current: 1}
	got := renderedRows(t, v, 20, 12)
	if !strings.HasPrefix(long, got[1+4]) {
		t.Errorf("middle row %q is not the start of the current line", got[5])
	}
}

func TestPlainLyricsScroll(t *testing.T) {
	var lines []string
	for range 30 {
		lines = append(lines, "verse")
	}
	lines[29] = "the end"
	if got := LyricsMaxTop(lines, 30, 12); got != 20 {
		t.Errorf("LyricsMaxTop = %d, want 20", got)
	}
	// Past the end, it stops at the last line.
	rows := renderedRows(t, LyricsView{Lines: lines, Top: 100}, 30, 12)
	if rows[10] != "the end" {
		t.Errorf("last row %q", rows[10])
	}
}

func TestLyricsMessage(t *testing.T) {
	rows := renderedRows(t, LyricsView{Message: "No lyrics found"}, 30, 7)
	if !strings.Contains(strings.Join(rows, "\n"), "No lyrics found") {
		t.Errorf("no message: %q", rows)
	}
	for _, size := range [][2]int{{0, 0}, {3, 1}, {5, 2}, {10, 3}} {
		v := LyricsView{Lines: []string{"a"}, Synced: true}
		if out := v.Render(size[0], size[1]); size[1] > 0 && len(strings.Split(out, "\n")) != size[1] {
			t.Errorf("%v: %q", size, out)
		}
	}
}
