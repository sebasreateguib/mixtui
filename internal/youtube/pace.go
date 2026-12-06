package youtube

import "time"

// ffmpeg reads the stream at its real speed, but hands the frames over up to
// about 15 ms early or late. Shown as they come, some of them stay on screen
// one refresh and others three, which looks choppy. pacer shows them on a
// steady clock instead, a little after they come.
//
// The clock is the line that fits the times the frames came at best (least
// squares): ffmpeg keeps to the times of the stream, catching up after a
// delay, so the frames come around a straight line.
const (
	// paceDelay is how long after the line a frame is shown: more than
	// ffmpeg is late, so that a frame is never due before it comes.
	paceDelay = 25 * time.Millisecond
	// paceSkip frames are shown as they come at the start, and after a
	// stall: ffmpeg sends the first ones in a burst.
	paceSkip = 15
	// paceLearn frames after those place the line, then pacing begins.
	paceLearn = 30
	// paceStall is the longest gap between two frames before the clock
	// starts over: the stream stopped for a while.
	paceStall = 250 * time.Millisecond
	// paceMisses is how many frames in a row may come off the clock, too
	// late or too early, before it starts over: the stream moved.
	paceMisses = 3
)

// pacer tells when to show each frame.
type pacer struct {
	n      int       // frames since the clock started over
	prev   time.Time // when the previous frame came
	zero   time.Time // when frame paceSkip came: the times are from it
	misses int       // frames in a row that came off the clock

	// Sums for the line, of the frame numbers (x) and the times in
	// seconds (y), from frame paceSkip.
	count, sx, sy, sxx, sxy float64
}

// due returns when to show a frame that came at arrived: never before it
// came, and never more than two frames later.
func (pc *pacer) due(arrived time.Time) time.Time {
	if pc.n > 0 && arrived.Sub(pc.prev) > paceStall || pc.misses >= paceMisses {
		*pc = pacer{}
	}
	pc.prev = arrived
	pc.n++
	if pc.n < paceSkip {
		return arrived
	}
	if pc.n == paceSkip {
		pc.zero = arrived
	}

	x, y := float64(pc.n-paceSkip), arrived.Sub(pc.zero).Seconds()
	pc.count++
	pc.sx += x
	pc.sy += y
	pc.sxx += x * x
	pc.sxy += x * y
	if pc.count <= paceLearn {
		return arrived
	}

	slope := (pc.count*pc.sxy - pc.sx*pc.sy) / (pc.count*pc.sxx - pc.sx*pc.sx)
	intercept := (pc.sy - slope*pc.sx) / pc.count
	show := pc.zero.Add(seconds(intercept + slope*x)).Add(paceDelay)
	interval := seconds(slope)

	switch {
	case show.Before(arrived):
		show = arrived
		pc.misses++
	case show.After(arrived.Add(2 * interval)):
		show = arrived.Add(2 * interval)
		pc.misses++
	default:
		pc.misses = 0
	}
	return show
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
