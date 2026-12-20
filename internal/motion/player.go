package motion

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// Player shows a cover again and again, without sound.
type Player struct {
	onFrame func(pix []byte, w, h int)
	events  chan Event

	mu  sync.Mutex
	run *run // nil when stopped
}

// Event tells that the cover at Path has begun to show or, with Err, that it
// cannot be played.
type Event struct {
	Path string
	Err  error
}

// run is a process that decodes a cover.
type run struct {
	cmd  *exec.Cmd
	quit chan struct{}
	done chan struct{}

	mu     sync.Mutex
	paused bool
	resume *sync.Cond
	ended  bool
}

// NewPlayer returns a player that gives every frame to onFrame, which must not
// keep it.
func NewPlayer(onFrame func(pix []byte, w, h int)) *Player {
	return &Player{onFrame: onFrame, events: make(chan Event, 4)}
}

func (p *Player) Events() <-chan Event { return p.events }

// Play shows the cover at path, size x size pixels, in place of the one there
// was.
func (p *Player) Play(path string, size int) error {
	p.Stop()
	// It is read at its real speed. After a pause it goes on from where it
	// was, without hurrying to catch up.
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin",
		"-re", "-readrate_catchup", "1", "-stream_loop", "-1", "-protocol_whitelist", "file", "-i", "file:"+path,
		"-an", "-vf", fmt.Sprintf("fps='min(source_fps,30)',scale=%d:%[1]d,format=rgb24", size), "-f", "rawvideo", "pipe:1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r := &run{cmd: cmd, quit: make(chan struct{}), done: make(chan struct{})}
	r.resume = sync.NewCond(&r.mu)
	p.mu.Lock()
	p.run = r
	p.mu.Unlock()
	go p.read(r, out, path, size)
	return nil
}

// SetPaused stops the picture, or makes it go on. While it is paused ffmpeg
// waits for its frames to be read, and does nothing.
func (p *Player) SetPaused(paused bool) {
	p.mu.Lock()
	r := p.run
	p.mu.Unlock()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.paused = paused
	r.mu.Unlock()
	r.resume.Broadcast()
}

// Stop ends the cover. No frame arrives after it returns.
func (p *Player) Stop() {
	p.mu.Lock()
	r := p.run
	p.run = nil
	p.mu.Unlock()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.ended = true
	r.mu.Unlock()
	r.resume.Broadcast()
	close(r.quit)
	_ = r.cmd.Process.Kill()
	<-r.done
}

// readyFrames is how many frames go before telling that the cover shows: by
// then the terminal has the first one.
const readyFrames = 2

func (p *Player) read(r *run, out io.Reader, path string, size int) {
	defer close(r.done)
	pix := make([]byte, size*size*3)
	frames := 0
	for {
		if _, err := io.ReadFull(out, pix); err != nil {
			break
		}
		r.mu.Lock()
		for r.paused && !r.ended && frames >= readyFrames {
			r.resume.Wait()
		}
		ended := r.ended
		r.mu.Unlock()
		if ended {
			break
		}
		p.onFrame(pix, size, size)
		if frames++; frames == readyFrames {
			p.send(r, Event{Path: path})
		}
	}
	_ = r.cmd.Process.Kill()
	_ = r.cmd.Wait()
	select {
	case <-r.quit:
	default: // it repeats forever: it only ends by itself when it fails
		p.send(r, Event{Path: path, Err: errors.New("the animated cover cannot be played")})
	}
}

// send delivers an event, unless the cover is stopped first.
func (p *Player) send(r *run, e Event) {
	select {
	case p.events <- e:
	case <-r.quit:
	}
}
