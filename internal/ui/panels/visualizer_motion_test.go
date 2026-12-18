package panels

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// beat returns the levels of a song at t seconds: a kick twice per second,
// a snare in between and hi-hats.
func beat(t float64) []byte {
	levels := make([]byte, 60)
	hit := func(every, shift, decay float64) float64 {
		return math.Exp(-math.Mod(t+shift, every) * decay)
	}
	for i := range levels {
		v := 0.25 + 0.5*hit(0.25, 0, 14)
		switch {
		case i < 18:
			v = 0.4 + 0.6*hit(0.5, 0, 7)
		case i < 36:
			v = 0.3 + 0.6*hit(1, 0.5, 9)
		}
		levels[i] = byte(v * 255)
	}
	return levels
}

// play runs style for some seconds at fps in a panel of w x h cells.
func play(style VisualizerStyle, w, h int, seconds, fps float64) (*Motion, []byte) {
	m := NewMotion()
	var levels []byte
	for i := range int(seconds * fps) {
		levels = beat(float64(i) / fps)
		m.Step(style, levels, 1/fps, true)
		renderStyle(style, levels, w, h, m, 0)
	}
	return m, levels
}

func TestAnimatedStylesMove(t *testing.T) {
	for _, style := range []VisualizerStyle{VisualizerOutrun, VisualizerRedSector, VisualizerYinYang} {
		for _, size := range [][2]int{{70, 10}, {160, 45}} {
			w, h := size[0], size[1]
			m, levels := play(style, w, h, 3, 60)
			before := renderStyle(style, levels, w, h, m, 0)
			if again := renderStyle(style, levels, w, h, m, 0); again != before {
				t.Errorf("%s %dx%d: drawing it again changes it", style, w, h)
			}
			for range 30 {
				m.Step(style, levels, 1.0/60, true)
			}
			after := renderStyle(style, levels, w, h, m, 0)
			if ansi.Strip(after) == ansi.Strip(before) {
				t.Errorf("%s %dx%d: does not move", style, w, h)
			}
			lines := strings.Split(after, "\n")
			if len(lines) != h {
				t.Fatalf("%s %dx%d: %d rows", style, w, h, len(lines))
			}
			for i, l := range lines {
				if got := ansi.StringWidth(l); got != w {
					t.Errorf("%s %dx%d: row %d is %d wide", style, w, h, i, got)
				}
			}
		}
	}
}

// Once paused, nothing goes on moving.
func TestAnimatedStylesSettle(t *testing.T) {
	silence := make([]byte, 60)
	for _, style := range []VisualizerStyle{VisualizerRedSector, VisualizerYinYang} {
		m, _ := play(style, 160, 45, 3, 60)
		for range 600 {
			m.Step(style, silence, 1.0/60, false)
		}
		before := renderStyle(style, silence, 160, 45, m, 0)
		for range 60 {
			m.Step(style, silence, 1.0/60, false)
		}
		if renderStyle(style, silence, 160, 45, m, 0) != before {
			t.Errorf("%s moves while paused", style)
		}
	}
}

// The koi swim as far in the same time at any frame rate.
func TestKoiPaceDoesNotDependOnTheFrameRate(t *testing.T) {
	slow, _ := play(VisualizerYinYang, 160, 45, 4, 30)
	fast, _ := play(VisualizerYinYang, 160, 45, 4, 120)
	if a, b := slow.koi.angle, fast.koi.angle; a <= 0 || math.Abs(a-b) > 0.1*a {
		t.Errorf("angle after 4 s: %.3f at 30 fps, %.3f at 120 fps", a, b)
	}
}

// The bars of RedSector stand out on a hit and fall after it.
func TestRedSectorFollowsTheBeat(t *testing.T) {
	m := NewMotion()
	low, high := make([]byte, 60), make([]byte, 60)
	for i := range low {
		low[i], high[i] = 150, 200
	}
	run := func(levels []byte, n int) float64 {
		for range n {
			m.Step(VisualizerRedSector, levels, 1.0/60, true)
		}
		return m.bars.heights[0]
	}
	rest := run(low, 60)
	hit := run(high, 10)
	if after := run(low, 60); hit < rest+1 || after > rest+0.3 {
		t.Errorf("height %.2f at rest, %.2f on a hit and %.2f after it", rest, hit, after)
	}
}
