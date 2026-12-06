package youtube

import (
	"math/rand/v2"
	"testing"
	"time"
)

// testInterval is the time between two frames at 29.97 fps.
const testInterval = time.Second * 1001 / 30000

// arrivals returns a burst of five frames, like the one ffmpeg starts with,
// then n frames at 29.97 fps, each up to 15 ms early or late (what ffmpeg
// does), from start.
func arrivals(start time.Time, n int, r *rand.Rand) []time.Time {
	var out []time.Time
	for i := range 5 {
		out = append(out, start.Add(time.Duration(i)*time.Millisecond))
	}
	for i := range n {
		jitter := time.Duration(r.IntN(31)-15) * time.Millisecond
		out = append(out, start.Add(time.Duration(i+5)*testInterval+jitter))
	}
	return out
}

// checkPaced feeds the frames to pc and checks that they are never shown
// before they come nor two frames late and, from frame from, that they are
// shown evenly: within 3 ms of the interval, then 1 ms once the line rests on
// two more seconds of frames. The arrivals are up to 30 ms apart from one gap
// to the next.
func checkPaced(t *testing.T, pc *pacer, frames []time.Time, from int) {
	t.Helper()
	var prev time.Time
	for i, a := range frames {
		s := pc.due(a)
		if s.Before(a) || s.Sub(a) > 2*testInterval {
			t.Fatalf("frame %d shown %v after it came", i, s.Sub(a))
		}
		within := 3 * time.Millisecond
		if i > from+60 {
			within = time.Millisecond
		}
		if gap := s.Sub(prev); i > from && (gap-testInterval).Abs() > within {
			t.Fatalf("frame %d shown %v after the previous one, want %v", i, gap, testInterval)
		}
		prev = s
	}
}

// paced is the first frame shown on the clock, after a start or a stall.
const paced = paceSkip + paceLearn

func TestPacerEvensTheFrames(t *testing.T) {
	for seed := range 50 {
		r := rand.New(rand.NewPCG(uint64(seed), 1))
		var pc pacer
		checkPaced(t, &pc, arrivals(time.Now(), 2000, r), paced)
	}
}

func TestPacerStartsOverAfterAStall(t *testing.T) {
	for seed := range 50 {
		r := rand.New(rand.NewPCG(uint64(seed), 2))
		var pc pacer
		start := time.Now()
		checkPaced(t, &pc, arrivals(start, 300, r), paced)

		// The stream stops for two seconds: the frames after it are
		// shown as they come, then paced again.
		after := arrivals(start.Add(12*time.Second), 300, r)
		if s := pc.due(after[0]); !s.Equal(after[0]) {
			t.Fatalf("first frame after a stall shown %v after it came", s.Sub(after[0]))
		}
		checkPaced(t, &pc, after[1:], paced)
	}
}

func TestPacerFollowsAStreamThatMoved(t *testing.T) {
	for seed := range 50 {
		r := rand.New(rand.NewPCG(uint64(seed), 3))
		var pc pacer
		start := time.Now()
		checkPaced(t, &pc, arrivals(start, 300, r), paced)

		// The frames come 80 ms later from now on, without a stall:
		// the clock misses a few, then starts over.
		later := arrivals(start.Add(305*testInterval+80*time.Millisecond), 300, r)[5:]
		checkPaced(t, &pc, later, paceMisses+paced)
	}
}
