package youtube

import (
	"bytes"
	"math"
	"strings"
	"time"
)

// Stage is a step of starting a video, in the order they come. Some may be
// missing: YouTube does not always ask for the same.
type Stage int

const (
	StageStart   Stage = iota // yt-dlp is starting
	StagePage                 // the page of the video
	StagePlayer               // YouTube's own player
	StageStreams              // the list of streams
	StageSolve                // the challenge YouTube sets to players
	StageFormats              // the streams to play
	StageOpen                 // ffmpeg opens them, until the first frame
	StageReopen               // the same, for streams that played before

	stageCount
)

// stages are told apart by what yt-dlp says when they start. A message that
// changes in a later version is ignored: the stage lasts longer, nothing else.
var stages = []struct {
	says  string
	stage Stage
}{
	{"Downloading webpage", StagePage},
	{"player API JSON", StageStreams},
	{"client config", StagePlayer},
	{"Downloading player", StagePlayer},
	{"Solving JS", StageSolve},
	{"m3u8 information", StageFormats},
	{"format(s)", StageFormats},
}

func parseStage(line string) (Stage, bool) {
	for _, s := range stages {
		if strings.Contains(line, s.says) {
			return s.stage, true
		}
	}
	return 0, false
}

// resolveOutput receives what yt-dlp prints: a line for each step, and the
// JSON at the end.
type resolveOutput struct {
	onStage func(Stage)
	line    []byte // not finished yet
	json    []byte
}

func (o *resolveOutput) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			o.line = append(o.line, p...)
			return n, nil
		}
		o.take(append(o.line, p[:i]...))
		o.line, p = nil, p[i+1:]
	}
}

func (o *resolveOutput) take(line []byte) {
	if bytes.HasPrefix(line, []byte("{")) {
		o.json = line
	} else if s, ok := parseStage(string(line)); ok && o.onStage != nil {
		o.onStage(s)
	}
}

// result returns the JSON, even if its line has no end.
func (o *resolveOutput) result() []byte {
	if len(o.line) > 0 {
		o.take(o.line)
		o.line = nil
	}
	return o.json
}

// Estimates is how long it usually takes from the start of each stage to the
// first frame, in seconds.
type Estimates [stageCount]float64

// defaultEstimates are the middle ones of a few videos, for the first time.
var defaultEstimates = Estimates{5.8, 5.6, 4.4, 3.7, 3.4, 2.7, 2.4, 0.8}

const (
	// learnRate is how much of an estimate the latest video replaces.
	learnRate = 0.35
	// maxEstimate leaves out the times that say nothing about the next video.
	maxEstimate = 60
)

// ParseEstimates reads the estimates saved from another run.
func ParseEstimates(saved []float64) Estimates {
	if len(saved) != int(stageCount) {
		return defaultEstimates
	}
	e := Estimates(saved)
	for i, v := range e {
		if !(v > 0 && v <= maxEstimate) {
			e[i] = defaultEstimates[i]
		}
	}
	return e
}

// Load is a video on its way to its first frame. The zero value is none.
type Load struct {
	estimates Estimates
	stage     Stage
	entered   [stageCount]time.Time
	began     time.Time
	movedAt   time.Time
	progress  float64
}

// NewLoad starts to follow a video that begins at a stage.
func NewLoad(e Estimates, stage Stage, now time.Time) Load {
	l := Load{estimates: e, stage: stage, began: now, movedAt: now}
	l.entered[stage] = now
	return l
}

func (l Load) Active() bool { return !l.began.IsZero() }

func (l Load) Stage() Stage { return l.stage }

// Elapsed is how long it has taken, in seconds.
func (l Load) Elapsed(now time.Time) float64 { return now.Sub(l.began).Seconds() }

// Enter moves to a stage. The ones before the current one are ignored.
func (l *Load) Enter(stage Stage, now time.Time) {
	if l.Active() && stage > l.stage {
		l.stage = stage
		l.entered[stage] = now
	}
}

// Restart goes back to the first stage, for a video that has to be asked for
// again. The progress stays where it is until the rest catches up.
func (l *Load) Restart(now time.Time) {
	l.stage = StageStart
	l.entered = [stageCount]time.Time{StageStart: now}
}

// Left is how long it should still take, in seconds: negative when it is late.
func (l Load) Left(now time.Time) float64 {
	return l.estimates[l.stage] - now.Sub(l.entered[l.stage]).Seconds()
}

// Move takes the progress to where it should be now, smoothly. A stage that
// comes late slows it down, but it never goes back nor reaches the end.
func (l *Load) Move(now time.Time) {
	left := l.Left(now)
	if left < 1 {
		left = math.Exp(left - 1) // closer and closer to 0
	}
	elapsed := l.Elapsed(now)
	target := min(0.99, elapsed/(elapsed+left))
	dt := now.Sub(l.movedAt).Seconds()
	l.movedAt = now
	l.progress += max(0, target-l.progress) * (1 - math.Exp(-6*dt))
}

// Progress is how much is done, from 0 to 1.
func (l Load) Progress() float64 { return l.progress }

// Learn returns the estimates corrected with this video, whose first frame
// arrived now.
func (l Load) Learn(now time.Time) Estimates {
	e := l.estimates
	for i, at := range l.entered {
		if took := now.Sub(at).Seconds(); !at.IsZero() && took > 0 && took <= maxEstimate {
			e[i] += (took - e[i]) * learnRate
		}
	}
	return e
}
