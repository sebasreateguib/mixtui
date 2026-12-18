package panels

import (
	"hash/fnv"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

const (
	// The ends of the dial, in MHz.
	dialFrom, dialTo = 88.0, 108.0

	// speakerRings is how many rings of the speaker move apart, speakerSteps
	// how many levels each has, and ringDelay how long the sound takes from
	// one to the next, in seconds.
	speakerRings = 12
	speakerSteps = 8
	ringDelay    = 0.03

	needleSpeed = 5 // how fast the needle settles, per second
)

// radioSet is an old radio, drawn in the place of the artwork while a station
// is loaded. Its needle slides to each station, and its speaker moves with the
// bass, from the middle out.
type radioSet struct {
	needle, speed float64 // where the needle is, in MHz, and how fast it goes
	rings         [speakerRings]float64
	level         float64 // of the bass, smoothed
	wait          float64 // until the rings move on
}

func newRadioSet() radioSet { return radioSet{needle: (dialFrom + dialTo) / 2} }

var frequency = regexp.MustCompile(`\b(8[89]|9\d|10[0-7])[.,](\d)\b`)

// dialPosition is where a station is on the dial: at its frequency when its
// name has it, or at a place of its own. Most only exist on the internet.
func dialPosition(station string) float64 {
	if m := frequency.FindStringSubmatch(station); m != nil {
		f, _ := strconv.ParseFloat(m[1]+"."+m[2], 64)
		return f
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(station))
	// Away from the ends, where the needle would look stuck.
	return dialFrom + 1 + float64(h.Sum32()%181)/10
}

// step moves the radio on by dt seconds, towards station.
func (r *radioSet) step(station string, levels []byte, dt float64) {
	// A spring that settles without going past the station, in short steps so
	// that it is as smooth, and as stable, at any frame rate.
	target := dialPosition(station)
	for left := dt; left > 0; left -= 0.01 {
		h := min(left, 0.01)
		r.speed += (needleSpeed*needleSpeed*(target-r.needle) - 2*needleSpeed*r.speed) * h
		r.needle += r.speed * h
	}

	bass := float64(groupLevel(levels, 0, 6)) / 255
	ease := 1 - math.Exp(-dt*12)
	if bass > r.level {
		ease = 1 - math.Exp(-dt*45) // a hit is sudden, its end is not
	}
	r.level += (bass - r.level) * ease
	for r.wait -= dt; r.wait <= 0; r.wait += ringDelay {
		copy(r.rings[1:], r.rings[:speakerRings-1])
		r.rings[0] = r.level
	}
}

// radioLook is everything the drawing depends on, so that it is only drawn
// again when it would change.
type radioLook struct {
	state   models.PlayerState
	needle  int // in thirds of a cell
	volume  int
	bitrate int
	rings   [speakerRings]uint8
	blink   bool
}

// look is the state of the radio in a box width cells wide. The light blinks
// while a station is being tuned.
func (r *radioSet) look(np models.NowPlaying, width, tick int) radioLook {
	l := radioLook{state: np.State, volume: np.Volume, bitrate: np.Track.Bitrate}
	cells := float64(dialCells(width))
	l.needle = clampInt(int((r.needle-dialFrom)/(dialTo-dialFrom)*(cells-1)*3)+1, 0, int(cells)*3-1)
	for i, v := range r.rings {
		l.rings[i] = uint8(clampInt(int(v*speakerSteps), 0, speakerSteps-1))
	}
	l.blink = np.State == models.StateLoading && tick/3%2 == 1
	return l
}

// dialCells is the width of the scale of a radio: without the cabinet, the
// frame of the dial and a space on each side.
func dialCells(width int) int { return max(1, width-6) }

// render draws the radio. What does not fit in a small one is left out: the
// antenna, the frame of the dial, then a knob and the numbers.
func (l radioLook) render(width, height int) string {
	cv := newCanvas(width, height)
	line, shade, accent := theme.Label, theme.Shade, string(theme.Accent)
	on := l.state == models.StatePlaying

	top, bottom := 0, height-1
	if height >= 14 {
		top, bottom = 2, height-2
		// The antenna, pulled out, and the feet.
		cv.dotLine(2*(width-5), 4*top-1, 2*(width-5)-14, 0, line)
		cv.set(width-5-7-1, 0, '●', accent)
		cv.text(3, height-1, "▀▀", line)
		cv.text(width-5, height-1, "▀▀", line)
	}
	box(cv, 0, top, width, bottom-top+1, line)

	// The light, and the quality of the station.
	y := top + 1
	light, label, color := "●", "ON AIR", theme.High
	switch {
	case l.state == models.StateLoading:
		label, color = "TUNING", theme.Mid
		if l.blink {
			color = shade
		}
	case l.state == models.StateStopped:
		light, label, color = "○", "NO SIGNAL", line
	case !on:
		light, label, color = "○", "OFF AIR", line
	}
	cv.text(2, y, light, color)
	if width >= 14 {
		if l.state == models.StateLoading || on {
			cv.text(4, y, label, inkHex())
		} else {
			cv.text(4, y, label, line)
		}
	}
	if rate := strconv.Itoa(l.bitrate) + " kbps"; l.bitrate > 0 && width >= 26 {
		cv.text(width-2-len(rate), y, rate, line)
	}
	y++

	// The dial.
	rows := bottom - top - 1
	framed := rows >= 12
	if framed {
		box(cv, 2, y, width-4, 4, shade)
		y++
	}
	glow := line
	if on {
		glow = theme.Mid
	}
	if rows >= 5 && dialMarks(dialCells(width)) != nil {
		l.numbers(cv, 3, y, dialCells(width), glow)
		y++
	}
	l.scale(cv, 3, y, dialCells(width), line, accent)
	y++
	if framed {
		y++
	}

	// The speaker takes the rest, with the knobs on its right.
	left := bottom - y
	if left < 1 {
		return cv.String()
	}
	if left < 3 || width < 20 {
		for dy := range left {
			for x := 2; x < width-2; x++ {
				cv.set(x, y+dy, '░', l.ringColor((x-2)%speakerRings, shade, accent))
			}
		}
		return cv.String()
	}
	const knobW, knobH = 6, 3
	across := min(2*left, width-knobW-6) // a circle: cells are twice as tall
	x0 := 2 + (width-knobW-6-across)/2
	l.speaker(cv, x0, y, across, left, line, shade, accent)

	knobX := width - knobW - 2
	turn := float64(l.volume) / 100
	switch {
	case left >= 2*knobH+2:
		gap := (left - 2*(knobH+1)) / 2
		knob(cv, knobX, y+gap, knobW, knobH, turn, line)
		cv.text(knobX+1, y+gap+knobH, "VOL", line)
		knob(cv, knobX, y+gap+knobH+1, knobW, knobH, l.tuned(width), line)
		cv.text(knobX+1, y+gap+2*knobH+1, "TUNE", line)
	case left >= 2*knobH:
		knob(cv, knobX, y, knobW, knobH, turn, line)
		knob(cv, knobX, y+left-knobH, knobW, knobH, l.tuned(width), line)
	default:
		knob(cv, knobX, y+(left-knobH)/2, knobW, knobH, turn, line)
	}
	return cv.String()
}

// tuned is how far the needle is along the dial, 0 to 1.
func (l radioLook) tuned(width int) float64 {
	return float64(l.needle) / float64(max(1, 3*dialCells(width)-1))
}

func box(cv *vcanvas, x, y, w, h int, color string) {
	cv.text(x, y, "╭"+strings.Repeat("─", w-2)+"╮", color)
	for dy := 1; dy < h-1; dy++ {
		cv.set(x, y+dy, '│', color)
		cv.set(x+w-1, y+dy, '│', color)
	}
	cv.text(x, y+h-1, "╰"+strings.Repeat("─", w-2)+"╯", color)
}

// dialMarks are the frequencies written on the dial: fewer on a narrow one.
func dialMarks(cells int) []int {
	switch {
	case cells >= 26:
		return []int{88, 92, 96, 100, 104, 108}
	case cells >= 12:
		return []int{88, 98, 108}
	default:
		return nil
	}
}

func dialCell(mhz float64, cells int) int {
	return int(math.Round((mhz - dialFrom) / (dialTo - dialFrom) * float64(cells-1)))
}

func (l radioLook) numbers(cv *vcanvas, x, y, cells int, color string) {
	for _, m := range dialMarks(cells) {
		s := strconv.Itoa(m)
		// Centered on its mark, inside the dial.
		at := clampInt(dialCell(float64(m), cells)-(len(s)-1)/2, 0, cells-len(s))
		cv.text(x+at, y, s, color)
	}
}

// scale draws the marks and the needle over them.
func (l radioLook) scale(cv *vcanvas, x, y, cells int, color, accent string) {
	for c := range cells {
		cv.set(x+c, y, '╵', color)
	}
	for _, m := range dialMarks(cells) {
		cv.set(x+dialCell(float64(m), cells), y, '╿', color)
	}
	// A bar on the left, in the middle or on the right of its cell.
	cv.set(x+l.needle/3, y, []rune("▎┃▐")[l.needle%3], accent)
}

// ringColor goes from shade to accent with the level of ring i.
func (l radioLook) ringColor(i int, shade, accent string) string {
	return gradient([]string{shade, accent}, float64(l.rings[i])/(speakerSteps-1))
}

// speaker draws the cone as rings that spread and light up with the sound,
// around a solid cap.
func (l radioLook) speaker(cv *vcanvas, x, y, w, h int, line, shade, accent string) {
	const spacing = 3.0 // dots from a ring to the next
	r := float64(min(2*w, 4*h))/2 - 0.5
	cx, cy := float64(2*x)+float64(2*w-1)/2, float64(4*y)+float64(4*h-1)/2
	for py := 4 * y; py < 4*(y+h); py++ {
		for px := 2 * x; px < 2*(x+w); px++ {
			d := math.Hypot(float64(px)-cx, float64(py)-cy)
			if d > r {
				continue
			}
			if d > r-1 {
				cv.setDot(px, py, line) // the rim
				continue
			}
			ring := clampInt(int(d/r*speakerRings), 0, speakerRings-1)
			push := float64(l.rings[ring]) / (speakerSteps - 1) * spacing / 2
			if d < r/5+push/2 || d < r-2.5 && math.Mod(d-push+spacing, spacing) < 1 {
				cv.setDot(px, py, l.ringColor(ring, shade, accent))
			}
		}
	}
}

// knob draws a solid knob with a notch, turned from 0, at the bottom left, to
// 1, at the bottom right. It has a single color, as a cell cannot have two, and
// the notch stays inside the edge: the knob is round wherever it points.
func knob(cv *vcanvas, x, y, w, h int, turn float64, color string) {
	const halfNotch = 0.75 // dots
	r := float64(min(2*w, 4*h)) / 2
	cx, cy := float64(2*x)+float64(2*w-1)/2, float64(4*y)+float64(4*h-1)/2
	sin, cos := math.Sincos((-225 + 270*max(0, min(1, turn))) * math.Pi / 180)
	for py := 4 * y; py < 4*(y+h); py++ {
		for px := 2 * x; px < 2*(x+w); px++ {
			dx, dy := float64(px)-cx, float64(py)-cy
			d := math.Hypot(dx, dy)
			along, off := dx*cos+dy*sin, math.Abs(dy*cos-dx*sin)
			notch := d < r-1 && along > 0.5 && off < halfNotch
			if d <= r && !notch {
				cv.setDot(px, py, color)
			}
		}
	}
}
