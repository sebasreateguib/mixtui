package youtube

import (
	"math"
	"slices"
	"testing"
	"time"
)

// What yt-dlp prints for a video, in pieces that do not match the lines.
func TestResolveOutput(t *testing.T) {
	const out = `[youtube] Extracting URL: https://www.youtube.com/watch?v=dQw4w9WgXcQ
[youtube] dQw4w9WgXcQ: Downloading webpage
[youtube] dQw4w9WgXcQ: Downloading tv samsung client config
[youtube] dQw4w9WgXcQ: Downloading player 32ecd6ef-tcl
[youtube] dQw4w9WgXcQ: Downloading tv samsung player API JSON
[youtube] [jsc:deno] Solving JS challenges using deno
[youtube] dQw4w9WgXcQ: Downloading m3u8 information
[info] dQw4w9WgXcQ: Downloading 1 format(s): 136+140
{"title": "Downloading webpage"}`
	want := []Stage{StagePage, StagePlayer, StagePlayer, StageStreams, StageSolve, StageFormats, StageFormats}
	for _, end := range []string{"", "\n"} {
		for _, size := range []int{1, 7, 64, 4096} {
			var got []Stage
			o := resolveOutput{onStage: func(s Stage) { got = append(got, s) }}
			for part := range slices.Chunk([]byte(out+end), size) {
				if n, err := o.Write(slices.Clone(part)); n != len(part) || err != nil {
					t.Fatalf("wrote %d of %d: %v", n, len(part), err)
				}
			}
			if json := string(o.result()); json != `{"title": "Downloading webpage"}` {
				t.Fatalf("pieces of %d: json = %q", size, json)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("pieces of %d: stages %v, want %v", size, got, want)
			}
		}
	}
	o := resolveOutput{} // nobody asks for the stages
	o.Write([]byte(out))
	if o.result() == nil {
		t.Fatal("no json")
	}
}

func TestParseEstimates(t *testing.T) {
	for _, saved := range [][]float64{nil, {1, 2}, make([]float64, stageCount)} {
		if got := ParseEstimates(saved); got != defaultEstimates {
			t.Errorf("%v: got %v", saved, got)
		}
	}
	saved := slices.Clone(defaultEstimates[:])
	saved[0], saved[1], saved[2] = 9, math.NaN(), 1e9
	want := defaultEstimates
	want[0] = 9
	if got := ParseEstimates(saved); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Whatever the stages do, the bar goes forward and does not reach the end.
func TestLoadProgress(t *testing.T) {
	start := time.Now()
	at := func(s float64) time.Time { return start.Add(time.Duration(s * float64(time.Second))) }
	for name, entered := range map[string]map[int]Stage{ // by tenths of a second
		"as usual": {2: StagePage, 14: StagePlayer, 21: StageStreams, 24: StageSolve, 31: StageFormats, 34: StageOpen},
		"fast":     {1: StagePage, 3: StageOpen},
		"stuck":    {2: StagePage},
		"slow":     {100: StagePage, 250: StageOpen},
	} {
		l := NewLoad(defaultEstimates, StageStart, start)
		last := 0.0
		for i := 1; i < 400; i++ {
			now := at(float64(i) / 10)
			if s, ok := entered[i]; ok {
				l.Enter(s, now)
			}
			l.Move(now)
			if p := l.Progress(); p < last || p >= 1 {
				t.Fatalf("%s: from %v to %v at %d", name, last, p, i)
			}
			last = l.Progress()
		}
		if last < 0.9 {
			t.Errorf("%s: only %v after 40 s", name, last)
		}
	}

	l := NewLoad(defaultEstimates, StageOpen, start)
	l.Enter(StagePage, at(1)) // late
	if l.Stage() != StageOpen {
		t.Error("went back a stage")
	}
	var none Load
	none.Enter(StageOpen, start)
	if none.Active() {
		t.Error("a stage starts a load")
	}
}

// With a connection that always takes the same, the estimates get there. The
// stages that did not happen keep theirs.
func TestLoadLearns(t *testing.T) {
	e, start := defaultEstimates, time.Now()
	for range 12 {
		l := NewLoad(e, StageStart, start)
		l.Enter(StageOpen, start.Add(10*time.Second))
		e = l.Learn(start.Add(15 * time.Second))
	}
	if math.Abs(e[StageStart]-15) > 0.2 || math.Abs(e[StageOpen]-5) > 0.2 {
		t.Errorf("did not learn: %v", e)
	}
	if e[StageSolve] != defaultEstimates[StageSolve] || e[StageReopen] != defaultEstimates[StageReopen] {
		t.Errorf("learned from nothing: %v", e)
	}
	l := NewLoad(e, StageStart, start)
	if got := l.Learn(start.Add(time.Hour)); got != e {
		t.Error("learned from a computer that slept")
	}
}
