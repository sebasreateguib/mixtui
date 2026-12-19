package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// tall is a window half the width of the screen, and as high.
var tall = tea.WindowSizeMsg{Width: 88, Height: 52}

// A narrow window that is tall enough shows everything, in a strip below.
func TestTallWindowShowsEverything(t *testing.T) {
	a := send(t, filledApp(t), tall)
	wantOn(t, a, "[1]", "[2]", "[3]", "[4]", "Visualizer", "Now Playing", "[5]─Up Next", "Standard")
	if a.layout.wide() || a.playerHasTrack() {
		t.Fatal("the player bar repeats the track")
	}

	// Up Next has its place: focusing it does not hide the tracks.
	a = send(t, a, press("5"))
	wantOn(t, a, "[4]", "Visualizer", "Up Next")
	a = send(t, a, press("L"))
	wantOn(t, a, "[4]", "Lyrics")
	if !a.lyricsShown() {
		t.Fatal("the lyrics are not shown")
	}

	// Shorter or wider, it is what it was.
	if b := send(t, a, tea.WindowSizeMsg{Width: 80, Height: 24}); b.layout.complete() || !b.playerHasTrack() {
		t.Fatal("a small window has a strip")
	}
	if b := send(t, a, tea.WindowSizeMsg{Width: 100, Height: 52}); !b.layout.wide() || b.layout.stripH != 0 {
		t.Fatal("a wide window has a strip")
	}
}

func TestLayoutAddsUp(t *testing.T) {
	for w := minWidth; w <= 240; w++ {
		for h := minHeight; h <= 100; h++ {
			l := newLayout(w, h, 0, 5)
			sides := l.sideH[0] + l.sideH[1] + l.sideH[2]
			if l.colsH+l.stripH != l.bodyH || l.tracksH+l.visH != l.colsH || sides != l.colsH || l.leftW+l.mainW+l.rightW != w {
				t.Fatalf("%dx%d: %+v", w, h, l)
			}
			if l.stripH > 0 && (l.wide() || l.nowPlayingW+l.queueW != w || l.visH == 0) {
				t.Fatalf("strip at %dx%d: %+v", w, h, l)
			}
		}
	}
}

// Every mode fills a tall window, with its panels above the strip.
func TestTallWindowInEveryMode(t *testing.T) {
	for name, a := range map[string]App{"radio": radioApp(t), "dj": djOn(t, filledApp(t)), "youtube": send(t, filledApp(t), press("y"))} {
		for _, size := range []tea.WindowSizeMsg{tall, {Width: 60, Height: 32}, {Width: 99, Height: 90}, {Width: 72, Height: 40}} {
			a := send(t, a, size)
			lines := strings.Split(checkScreen(t, a), "\n")
			if top := lines[a.layout.colsH]; !strings.Contains(top, "Now Playing") || !strings.Contains(top, "Up Next") {
				t.Errorf("%s at %dx%d: the strip starts with %q", name, size.Width, size.Height, ansi.Strip(top))
			}
		}
	}
}

// In a wide window with little height, things go side by side to be larger.
func TestShortWindowUsesItsWidth(t *testing.T) {
	short := tea.WindowSizeMsg{Width: 180, Height: 25}
	a := send(t, onAir(radioApp(t), "Artist - Song"), short)
	if !a.layout.nowPlayingBeside {
		t.Fatal("the text of Now Playing is below the artwork")
	}
	wantOn(t, a, "ON AIR", "VOL", "TUNE", "Song", "Up Next") // the whole radio

	a = send(t, loadingVideo(t), short)
	if s := a.videoSpace(); !s.beside || s.rows < 12 || s.h != a.layout.colsH {
		t.Fatalf("video %+v", s)
	}
	wantOn(t, a, "Video", "[4]─YouTube", "Second video", "Now Playing")

	// With height to spare, everything is where it was.
	a = send(t, a, tea.WindowSizeMsg{Width: 140, Height: 45})
	if a.videoSpace().beside || a.layout.nowPlayingBeside {
		t.Fatal("a large window is laid out as a short one")
	}
}

func TestVideoFitsAtEverySize(t *testing.T) {
	a := loadingVideo(t)
	for w := minWidth; w <= 240; w += 5 {
		for h := minHeight; h <= 80; h += 3 {
			a := send(t, a, tea.WindowSizeMsg{Width: w, Height: h})
			checkScreen(t, a)
			s := a.videoSpace()
			if s.h == 0 {
				continue
			}
			box, pic := a.videoTarget()
			if pic.x <= box.x || pic.y <= box.y || pic.x+pic.w >= box.x+box.w || pic.y+pic.h >= box.y+box.h {
				t.Fatalf("%dx%d: picture %+v out of its panel %+v", w, h, pic, box)
			}
			if lw, lh := a.ytListSize(); lw < minListWidth || lh < minQueueRows {
				t.Fatalf("%dx%d: the results get %dx%d", w, h, lw, lh)
			}
		}
	}
}
