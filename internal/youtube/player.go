package youtube

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sebasreateguib/mixtui/internal/audio"
)

const (
	maxFrameRate = 30 // videos with more frames per second are played at this rate

	// A stream URL is refused with 403 for its first seconds: opening it is
	// tried again this many times, this far apart. It usually takes up to 3;
	// a URL refused for longer never works, and another one has to be asked for.
	maxRetries = 5
	retryDelay = time.Second

	// maxTail is the longest a video that repeats waits for the end of its
	// sound before it starts over.
	maxTail = 2 * time.Second
)

// State is what the player is doing.
type State int

const (
	Stopped State = iota
	Loading       // ffmpeg is opening the stream
	Playing
	Paused
)

// Status is a snapshot of the player.
type Status struct {
	Video    Video
	State    State
	Position float64 // seconds
	Volume   int     // 0-100
	Quality  Quality
	Loop     bool // the video starts over when it ends
	Retries  int  // times YouTube refused the stream, while Loading
}

// Active reports whether a video is loaded, playing or not.
func (s Status) Active() bool { return s.State != Stopped }

// EventKind tells what happened to the playback.
type EventKind int

const (
	Started EventKind = iota // the first frame arrived
	Ended                    // the video played to the end
	Failed
)

// Event is sent by the player when the playback changes by itself.
type Event struct {
	Kind EventKind
	Err  error
	// Refused is a failure because YouTube did not let the stream be opened.
	Refused bool
}

// Player plays one video at a time through ffmpeg: the audio goes straight to
// the default output device, and the frames to onFrame.
//
// ffmpeg cannot pause, so pausing stops it and resuming starts it again from
// the same position. A seek does the same.
type Player struct {
	onFrame func(pix []byte, w, h int)
	events  chan Event
	store   *Store // nil when the videos are not saved

	mu        sync.Mutex
	video     Video
	stream    Stream
	state     State
	offset    float64   // position when the process started, or the paused one
	startedAt time.Time // when the process showed its first frame
	volume    int
	quality   Quality // of the frames of the next process
	loop      bool
	proc      *process
	gen       int  // grows with every process, so that a late retry is ignored
	retries   int  // of the current start
	known     bool // started by PlayKnown: it is not tried again
}

// NewPlayer creates a stopped player. onFrame is called from another
// goroutine, with a buffer that is reused for the next frame: it must copy
// what it keeps.
func NewPlayer(onFrame func(pix []byte, w, h int)) *Player {
	return &Player{onFrame: onFrame, events: make(chan Event, 8), volume: 80, quality: Qualities[0]}
}

// UseStore saves the videos played from now on in s.
func (p *Player) UseStore(s *Store) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.store = s
}

// Events delivers what happens to the playback by itself.
func (p *Player) Events() <-chan Event { return p.events }

// Status returns the current state and position.
func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := Status{Video: p.video, State: p.state, Position: p.position(), Volume: p.volume, Quality: p.quality, Loop: p.loop}
	if p.state == Loading && !p.known {
		st.Retries = p.retries
	}
	return st
}

func (p *Player) position() float64 {
	pos := p.offset
	if p.state == Playing {
		pos += time.Since(p.startedAt).Seconds()
	}
	if d := p.video.Duration; d > 0 {
		pos = min(pos, d)
	}
	return pos
}

// Play starts a video from the given position, at quality q or the highest
// the stream has.
func (p *Player) Play(v Video, s Stream, from float64, q Quality) error {
	return p.play(v, s, from, q, 0)
}

// PlayKnown is Play for a stream that played before, kept in a Cache. A 403
// is not tried again: the URL stopped working, rather than not working yet,
// and resolving it again is faster than waiting.
func (p *Player) PlayKnown(v Video, s Stream, from float64, q Quality) error {
	return p.play(v, s, from, q, maxRetries)
}

func (p *Player) play(v Video, s Stream, from float64, q Quality, retries int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.kill()
	p.video, p.stream, p.offset, p.quality = v, s, from, s.limit(q)
	p.retries, p.known = retries, retries == maxRetries
	return p.start()
}

// TogglePause pauses or resumes.
func (p *Player) TogglePause() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch p.state {
	case Playing, Loading:
		p.offset = p.position()
		p.kill()
		p.state = Paused
	case Paused:
		return p.start()
	}
	return nil
}

// Seek moves to pos seconds. A paused video stays paused.
func (p *Player) Seek(pos float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state == Stopped || p.video.Live {
		return nil
	}
	p.offset = max(0, pos)
	if p.state == Paused {
		return nil
	}
	p.kill()
	return p.start()
}

// Stop ends the playback.
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.kill()
	p.store.leave()
	p.state = Stopped
	p.video, p.stream, p.offset = Video{}, Stream{}, 0
}

// SetVolume changes the volume without restarting the playback.
func (p *Player) SetVolume(volume int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = max(0, min(100, volume))
	if p.proc != nil {
		p.proc.setVolume(p.volume)
	}
}

// SetLoop makes this video, and the ones played after it, start over when they
// end, without an Ended event.
func (p *Player) SetLoop(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loop = on
}

// SetQuality changes the size of the frames. A video that plays starts again
// from where it is, a paused one when it resumes. Status tells the quality it
// got, which is lower when the stream does not have q.
func (p *Player) SetQuality(q Quality) {
	p.mu.Lock()
	defer p.mu.Unlock()
	q = p.stream.limit(q)
	if q == p.quality {
		return
	}
	p.quality = q
	if p.state != Playing && p.state != Loading {
		return
	}
	p.offset = p.position()
	p.kill()
	if err := p.start(); err != nil {
		p.send(Event{Kind: Failed, Err: err})
	}
}

// Expired reports whether playing at q needs a stream that stopped working: the
// video plays from the disk, and only has another quality there.
func (p *Player) Expired(q Quality) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	q = p.stream.limit(q)
	if p.state == Stopped || q == p.quality || p.store.has(p.video.ID, p.stream, q) {
		return false
	}
	expires := p.stream.Expiry()
	return !expires.IsZero() && !time.Now().Before(expires)
}

// Renew replaces the stream of the current video with one that works, for the
// next time it is opened.
func (p *Player) Renew(s Stream) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state != Stopped {
		p.stream = s
	}
}

// start runs ffmpeg from p.offset. It is called with p.mu held.
func (p *Player) start() error {
	proc, err := startProcess(p.store.open(p.video, p.stream, p.quality), p.offset, p.volume, p.quality, p.video.Live)
	if err != nil {
		p.store.leave()
		p.state = Stopped
		return err
	}
	p.proc = proc
	p.state = Loading
	p.gen++
	go p.read(proc)
	return nil
}

// kill stops ffmpeg, whose events are then ignored. Called with p.mu held.
func (p *Player) kill() {
	if p.proc != nil {
		p.proc.kill()
		p.proc = nil
	}
}

// frame is a frame read from ffmpeg, waiting to be shown.
type frame struct {
	pix     []byte
	arrived time.Time
}

// pacedFrames is how many frames may wait to be shown: a frame never waits
// longer than the next two take to come (see pacer.due).
const pacedFrames = 2

// read passes the frames of proc on until it exits, at the times a pacer
// gives. The buffers go round between read and show, so playing a video
// does not allocate memory for every frame.
func (p *Player) read(proc *process) {
	frames := make(chan frame, pacedFrames)
	free := make(chan []byte, pacedFrames+2) // one being read, one being shown
	for range cap(free) {
		free <- make([]byte, proc.frameBytes())
	}
	shown := make(chan struct{})
	go p.show(proc, frames, free, shown)

	first := true
	for {
		pix := <-free
		if _, err := io.ReadFull(proc.stdout, pix); err != nil {
			break
		}
		frames <- frame{pix, time.Now()}
		if first {
			first = false
			p.mu.Lock()
			if p.proc == proc && p.state == Loading {
				p.state = Playing
				p.startedAt = time.Now()
				p.retries, p.known = 0, false
				p.send(Event{Kind: Started})
			}
			p.mu.Unlock()
		}
	}
	close(frames)
	<-shown

	err := proc.wait()
	if err == nil && p.Status().Loop {
		// The sound ends a little later: it must not go on over the start.
		select {
		case <-proc.heard:
		case <-time.After(maxTail):
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.proc != proc { // killed on purpose
		return
	}
	p.proc = nil
	refused := err != nil && first && strings.Contains(err.Error(), "403")
	if refused && p.retries < maxRetries {
		p.retries++
		gen := p.gen
		time.AfterFunc(retryDelay, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.gen == gen && p.proc == nil && p.state == Loading {
				if err := p.start(); err != nil {
					p.send(Event{Kind: Failed, Err: err})
				}
			}
		})
		return // still Loading
	}
	if refused && proc.quality > HD {
		// The picture for 1080p does not work: the video goes on without it.
		p.stream.FullHD = ""
		p.quality = p.stream.limit(p.quality)
		if !p.known {
			p.retries = 0
		}
		if err := p.start(); err != nil {
			p.send(Event{Kind: Failed, Err: err})
		}
		return
	}
	if err == nil && p.loop && !first && !p.video.Live {
		p.offset = 0
		if err := p.start(); err != nil {
			p.send(Event{Kind: Failed, Err: err})
		}
		return
	}
	p.store.leave()
	p.state = Stopped
	if err != nil {
		p.send(Event{Kind: Failed, Err: err, Refused: refused})
		return
	}
	p.send(Event{Kind: Ended})
}

// show passes the frames read from proc on to onFrame when they are due,
// until frames is closed, then closes shown. The frames of a process that was
// killed are dropped: the video was paused or moved.
func (p *Player) show(proc *process, frames <-chan frame, free chan<- []byte, shown chan<- struct{}) {
	defer close(shown)
	var pc pacer
	w, h := proc.quality.Size()
	for f := range frames {
		time.Sleep(time.Until(pc.due(f.arrived)))
		if !proc.killed.Load() {
			p.onFrame(f.pix, w, h)
		}
		free <- f.pix
	}
}

func (p *Player) send(e Event) {
	select {
	case p.events <- e:
	default: // nobody listens
	}
}

// process is one run of ffmpeg, and of the one that plays its sound (see
// audio.Pump).
type process struct {
	cmd     *exec.Cmd
	sink    *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	stderr  *audio.Tail
	heard   chan struct{} // closed when the sound has been played, after wait
	killed  atomic.Bool
	quality Quality
}

func (pr *process) frameBytes() int {
	w, h := pr.quality.Size()
	return w * h * 3
}

func startProcess(s Stream, from float64, volume int, q Quality, live bool) (*process, error) {
	stderr := &audio.Tail{Max: 2048}
	sink := audio.NewSink(stderr)
	sinkIn, err := sink.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := sink.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("ffmpeg is not installed: brew install ffmpeg")
		}
		return nil, err
	}
	fail := func(err error) (*process, error) {
		_ = sinkIn.Close()
		_ = sink.Process.Kill()
		_ = sink.Wait()
		return nil, err
	}

	// The sound comes out of ffmpeg on file descriptor 3.
	soundR, soundW, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	cmd := exec.Command("ffmpeg", ffmpegArgs(s, from, volume, q, live)...)
	cmd.ExtraFiles = []*os.File{soundW}
	cmd.Stderr = stderr
	cmd.Env = localEnv()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		soundR.Close()
		soundW.Close()
		return fail(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		soundR.Close()
		soundW.Close()
		return fail(err)
	}
	err = cmd.Start()
	soundW.Close() // ffmpeg has its own copy
	if err != nil {
		soundR.Close()
		return fail(err)
	}
	go audio.Pump(soundR, sinkIn)
	return &process{cmd: cmd, sink: sink, stdin: stdin, stdout: stdout, stderr: stderr, heard: make(chan struct{}), quality: q}, nil
}

// ffmpegArgs reads the streams at their real speed, so that the frames arrive
// in time with the sound, which goes out on file descriptor 3 (see audio.Pump). The
// sound is read audio.Lead ahead of the picture, as long as it waits on its
// way to the output device. A live stream cannot be read ahead.
//
// When opening a stream takes a while, ffmpeg reads it 5% faster until it
// catches up (-readrate_catchup), which would make the picture run ahead of
// the sound for the next 20 seconds: the sound plays at its own speed from
// its first sample. It reads at the real speed from the first frame instead,
// which is also when Status starts counting.
//
// A combined stream is opened twice, once for the picture and once for the
// sound. Its file stores about half a second of one, then of the other, and
// an input is read in that order: from a single input, the frames would come
// in bursts, most of them dropped (see artwork.Video.Frame).
func ffmpegArgs(s Stream, from float64, volume int, q Quality, live bool) []string {
	args := []string{"-hide_banner", "-loglevel", "error"}
	input := func(url string, from float64) {
		args = append(args, "-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "4", "-re", "-readrate_catchup", "1")
		if from > 0 {
			args = append(args, "-ss", strconv.FormatFloat(from, 'f', 2, 64))
		}
		args = append(args, "-i", url)
	}
	input(s.picture(q), from)
	soundFrom := from
	if !live {
		soundFrom += audio.Lead.Seconds()
	}
	if s.Audio != "" {
		input(s.Audio, soundFrom)
	} else {
		input(s.Video, soundFrom)
	}
	// The frames keep the rate of the video, so that they come evenly: 24
	// out of 30 would leave a gap every five.
	w, h := q.Size()
	scale := fmt.Sprintf("fps='min(source_fps,%d)',scale=%d:%d:force_original_aspect_ratio=decrease,pad=%[2]d:%[3]d:(ow-iw)/2:(oh-ih)/2:black,format=rgb24",
		maxFrameRate, w, h)
	args = append(args, "-map", "0:v:0", "-vf", scale, "-f", "rawvideo", "pipe:1",
		"-map", "1:a:0", "-af", "volume="+gain(volume))
	args = append(args, audio.Format()...)
	return append(args, "pipe:3")
}

// gain turns a 0-100 volume into the factor of ffmpeg's volume filter. The
// curve makes the steps sound even.
func gain(volume int) string {
	v := float64(volume) / 100
	return strconv.FormatFloat(v*v, 'f', 3, 64)
}

// setVolume uses ffmpeg's interactive commands, read from stdin.
func (pr *process) setVolume(volume int) {
	_, _ = io.WriteString(pr.stdin, "cvolume -1 volume "+gain(volume)+"\n")
}

func (pr *process) kill() {
	pr.killed.Store(true)
	_ = pr.cmd.Process.Kill()
	_ = pr.sink.Process.Kill()
}

// wait returns an error with ffmpeg's last message when it failed. The player
// of the sound is left to play what it has, and waited for apart.
func (pr *process) wait() error {
	_ = pr.stdin.Close()
	go func() {
		_ = pr.sink.Wait()
		close(pr.heard)
	}()
	err := pr.cmd.Wait()
	if err == nil || pr.killed.Load() {
		return nil
	}
	if msg := audio.LastLine(pr.stderr.String()); msg != "" {
		return errors.New("ffmpeg: " + msg)
	}
	return err
}
