package panels

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sebasreateguib/mixtui/internal/models"
)

func onAir(state models.PlayerState) models.NowPlaying {
	return models.NowPlaying{
		Track: models.Track{Name: "Africa", Artist: "Toto", Format: "Radio", Bitrate: 128},
		State: state, Volume: 80, Live: true, Station: "Radio Uno",
	}
}

func TestDialPosition(t *testing.T) {
	for name, want := range map[string]float64{
		"Radio Corazón (94.3 FM Lima)": 94.3,
		"Радио 100,7":                  100.7,
		"88.0":                         88,
	} {
		if got := dialPosition(name); got != want {
			t.Errorf("%q is at %v, want %v", name, got, want)
		}
	}
	// Without a frequency, or with one that is not on the dial.
	seen := map[float64]bool{}
	for _, name := range []string{"", "Lofi 24/7", "REYFM - #lofi", "AM 870", "Radio 120.5", "Rock 192.168", ".977 Hitz"} {
		at := dialPosition(name)
		if at <= dialFrom || at >= dialTo || at != dialPosition(name) {
			t.Errorf("%q is at %v", name, at)
		}
		seen[at] = true
	}
	if len(seen) < 5 {
		t.Errorf("the stations share places: %v", seen)
	}
}

// The needle gets to the station without going past it, as fast at any frame
// rate.
func TestNeedleSettles(t *testing.T) {
	run := func(fps int) (after float64, r radioSet) {
		r = newRadioSet()
		for i := range 3 * fps {
			r.step("Up 104.5 FM", nil, 1/float64(fps))
			if r.needle > 104.5+0.01 {
				t.Fatalf("at %d fps it goes past: %v", fps, r.needle)
			}
			if i == fps/3 {
				after = r.needle
			}
		}
		return after, r
	}
	a, r := run(60)
	b, _ := run(20)
	if want := dialPosition("Up 104.5 FM"); math.Abs(r.needle-want) > 0.05 {
		t.Errorf("the needle is at %v, want %v", r.needle, want)
	}
	if math.Abs(a-b) > 0.6 {
		t.Errorf("after a third of a second: %v at 60 fps, %v at 20", a, b)
	}
}

func TestSpeakerFollowsTheBass(t *testing.T) {
	r := newRadioSet()
	r.step("x", []byte{255, 255, 255, 255, 255, 255}, ringDelay*2)
	if r.rings[0] < 0.5 || r.rings[speakerRings-1] != 0 {
		t.Fatalf("the sound does not start in the middle: %v", r.rings)
	}
	for range 60 {
		r.step("x", []byte{255, 255, 255, 255, 255, 255}, 1.0/60)
	}
	if r.rings[speakerRings-1] < 0.5 {
		t.Fatalf("the sound does not reach the rim: %v", r.rings)
	}
	loud := r.look(onAir(models.StatePlaying), 36, 0)
	for range 120 {
		r.step("x", nil, 1.0/60)
	}
	quiet := r.look(onAir(models.StatePlaying), 36, 0)
	if quiet.rings != [speakerRings]uint8{} || loud.render(36, 18) == quiet.render(36, 18) {
		t.Fatalf("the speaker goes on in silence: %v", quiet.rings)
	}
}

// The edge of a knob is the same circle wherever it points, the notch can be
// seen, and it moves.
func TestKnobStaysRound(t *testing.T) {
	const w, h = 6, 3
	dots := func(turn float64) (edge, inside string) {
		cv := newCanvas(w, h)
		knob(cv, 0, 0, w, h, turn, "#ffffff")
		for py := range 4 * h {
			for px := range 2 * w {
				bit := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}[py%4][px%2]
				c := cv.cells[py/4][px/2]
				lit := "0"
				if c.r >= 0x2800 && c.r&bit != 0 {
					lit = "1"
				}
				if math.Hypot(float64(px)-5.5, float64(py)-5.5) >= 5 {
					edge += lit
				} else {
					inside += lit
				}
			}
		}
		return edge, inside
	}
	round, _ := dots(0)
	seen := map[string]bool{}
	for v := 0; v <= 100; v += 5 {
		edge, inside := dots(float64(v) / 100)
		if edge != round {
			t.Errorf("at %d%% its edge is another one", v)
		}
		if n := strings.Count(inside, "0"); n < 3 || n > 12 {
			t.Errorf("at %d%% the notch has %d dots", v, n)
		}
		seen[inside] = true
	}
	if len(seen) < 15 {
		t.Errorf("only %d positions of 21 look different", len(seen))
	}
}

func TestRadioSetFits(t *testing.T) {
	r := newRadioSet()
	for _, needle := range []float64{dialFrom - 1, dialFrom, 97, dialTo, dialTo + 1} {
		r.needle = needle
		for width := 2 * minArtRows; width <= 2*maxArtRows; width += 2 {
			height := artworkRows(width)
			lines := strings.Split(r.look(onAir(models.StatePlaying), width, 0).render(width, height), "\n")
			if len(lines) != height {
				t.Fatalf("%d wide: %d lines, want %d", width, len(lines), height)
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w != width {
					t.Fatalf("%d wide: a line of %d: %q", width, w, ansi.Strip(l))
				}
			}
			if all := ansi.Strip(strings.Join(lines, "\n")); !strings.ContainsAny(all, "▎┃▐") {
				t.Fatalf("%d wide, at %v: no needle:\n%s", width, needle, all)
			}
		}
	}
}

func TestNowPlayingShowsTheRadio(t *testing.T) {
	n := NewNowPlayingPanel()
	n.SetSize(40, 30, false)
	for state, want := range map[models.PlayerState]string{
		models.StatePlaying: "ON AIR", models.StateLoading: "TUNING", models.StatePaused: "OFF AIR", models.StateStopped: "NO SIGNAL",
	} {
		n.SetNowPlaying(onAir(state))
		for _, faded := range []bool{false, true} {
			view := ansi.Strip(n.View(0, faded))
			if !strings.Contains(view, want) || !strings.Contains(view, "128 kbps") || strings.Contains(view, "No Artwork") {
				t.Errorf("%s:\n%s", state, view)
			}
		}
	}

	// It is drawn again when it moves, and only then.
	n.SetNowPlaying(onAir(models.StatePlaying))
	for range 300 {
		n.MoveRadio(nil, 1.0/60)
	}
	key := n.ViewKey(0, false)
	n.MoveRadio(nil, 1.0/60)
	if n.ViewKey(0, false) != key {
		t.Error("drawn again while it is still")
	}
	n.MoveRadio([]byte{255, 255}, 0.1)
	if n.ViewKey(0, false) == key {
		t.Error("not drawn again when the speaker moves")
	}

	// A track of Apple Music has its artwork.
	n.SetNowPlaying(models.NowPlaying{Track: models.Track{Name: "One"}, State: models.StatePlaying})
	if view := ansi.Strip(n.View(0, false)); strings.Contains(view, "ON AIR") {
		t.Errorf("a radio for a track:\n%s", view)
	}
}

func BenchmarkRadioSet(b *testing.B) {
	r := newRadioSet()
	for i := range b.N {
		r.rings[i%speakerRings] = float64(i%speakerSteps) / speakerSteps
		r.look(onAir(models.StatePlaying), 40, 0).render(40, 20)
	}
}
