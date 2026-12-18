package radio

import (
	"context"
	"errors"
	"io"
	"math"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sebasreateguib/mixtui/internal/audio"
)

const (
	// A station that does not open, or that cuts, is opened again this many
	// times, waiting longer each time. It starts over once it played for
	// steadyAfter.
	maxRetries  = 3
	retryDelay  = time.Second
	steadyAfter = 30 * time.Second

	closeTimeout = time.Second
)

// State is what the player is doing.
type State int

const (
	Stopped State = iota
	Loading
	Playing
	// Paused is off the air: a station cannot wait, so it goes on from what
	// it is playing when it resumes.
	Paused
	// Failed is a station that could not be played. It stays loaded, to try
	// again or go to the next one.
	Failed
)

// Status is the state of the player at some moment.
type Status struct {
	Station Station
	State   State
	Title   string        // what the station says it is playing, "" if it does not
	Elapsed time.Duration // since it started to sound
	Volume  int           // 0-100
}

// Active reports whether a station is loaded.
func (s Status) Active() bool { return s.State != Stopped }

// Player plays one station at a time.
type Player struct {
	failures chan Failure

	mu        sync.Mutex
	station   Station
	state     State
	title     string
	startedAt time.Time
	run       *run // what plays the station, nil when nothing sounds

	volume atomic.Int32
}

// Failure is why a station stopped by itself.
type Failure struct {
	Station Station
	Err     error
}

// run is one go at playing a station, until it is stopped or it fails.
type run struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// NewPlayer creates a stopped player.
func NewPlayer() *Player {
	p := &Player{failures: make(chan Failure, 4)}
	p.volume.Store(80)
	return p
}

// Failures delivers the stations that stopped by themselves.
func (p *Player) Failures() <-chan Failure { return p.failures }

// Status returns the current state.
func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := Status{Station: p.station, State: p.state, Title: p.title, Volume: int(p.volume.Load())}
	if p.state == Playing {
		s.Elapsed = time.Since(p.startedAt)
	}
	return s
}

// Play starts a station.
func (p *Player) Play(s Station) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.halt()
	p.station = s
	p.start()
}

// TogglePause pauses, or goes back on the air, also after a failure.
func (p *Player) TogglePause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch p.state {
	case Loading, Playing:
		p.halt()
		p.state = Paused
	case Paused, Failed:
		p.start()
	}
}

// Pause pauses, if it is not already.
func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state == Loading || p.state == Playing {
		p.halt()
		p.state = Paused
	}
}

// Stop ends the playback.
func (p *Player) Stop() { p.stop() }

// Close is Stop for when the app ends: it waits until ffmpeg is gone.
func (p *Player) Close() {
	r := p.stop()
	if r == nil {
		return
	}
	select {
	case <-r.done:
	case <-time.After(closeTimeout):
	}
}

func (p *Player) stop() *run {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.run
	p.halt()
	p.state, p.station = Stopped, Station{}
	return r
}

// SetVolume changes the volume.
func (p *Player) SetVolume(volume int) { p.volume.Store(int32(max(0, min(100, volume)))) }

// gain is the factor of the volume. The curve makes the steps sound even.
func (p *Player) gain() float64 {
	v := float64(p.volume.Load()) / 100
	return v * v
}

// start plays p.station. Called with p.mu held, and nothing playing.
func (p *Player) start() {
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{cancel: cancel, done: make(chan struct{})}
	p.run, p.state = r, Loading
	go p.play(ctx, r, p.station)
}

// halt stops what is playing. Called with p.mu held.
func (p *Player) halt() {
	if p.run != nil {
		p.run.cancel()
		p.run = nil
	}
	p.title = ""
}

// update calls f with p.mu held, unless r is not what plays anymore.
func (p *Player) update(r *run, f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.run == r {
		f()
	}
}

// play keeps a station playing until ctx is done, or it fails too many times.
func (p *Player) play(ctx context.Context, r *run, s Station) {
	defer close(r.done)
	defer r.cancel()
	for retries := 0; ; retries++ {
		var started time.Time
		err := p.session(ctx, s.URL, func() {
			started = time.Now()
			p.update(r, func() { p.state, p.startedAt = Playing, started })
		}, func(title string) {
			p.update(r, func() { p.title = title })
		})
		if ctx.Err() != nil {
			return
		}
		if !started.IsZero() && time.Since(started) > steadyAfter {
			retries = 0
		}
		if retries >= maxRetries || errors.Is(err, errNoFFmpeg) {
			p.update(r, func() {
				p.run, p.state, p.title = nil, Failed, ""
				select {
				case p.failures <- Failure{s, err}:
				default: // nobody listens
				}
			})
			return
		}
		p.update(r, func() { p.state = Loading })
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryDelay << retries):
		}
	}
}

// Check reports whether stations can be played.
func Check() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return errNoFFmpeg
	}
	return nil
}

var errNoFFmpeg = errors.New("The radio needs ffmpeg: brew install ffmpeg")

// session plays a station once, until ctx is done or the sound ends, which is
// always an error. onStart is called when it starts to sound.
func (p *Player) session(ctx context.Context, address string, onStart func(), onTitle func(string)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := Check(); err != nil {
		return err
	}
	stream, err := open(ctx, address, onTitle)
	if err != nil {
		return err
	}
	if stream.body != nil {
		defer stream.body.Close()
	}

	stderr := &audio.Tail{Max: 2048}
	sink := audio.NewSink(stderr)
	sinkIn, err := sink.StdinPipe()
	if err != nil {
		return err
	}
	decoder := exec.Command("ffmpeg", decoderArgs(stream)...)
	decoder.Stderr = stderr
	var decoderIn io.WriteCloser
	if stream.body != nil {
		if decoderIn, err = decoder.StdinPipe(); err != nil {
			return err
		}
	}
	sound, err := decoder.StdoutPipe()
	if err != nil {
		return err
	}
	if err := sink.Start(); err != nil {
		return err
	}
	if err := decoder.Start(); err != nil {
		_ = sink.Process.Kill()
		_ = sink.Wait()
		return err
	}
	// Whatever ends first ends the rest.
	stop := context.AfterFunc(ctx, func() {
		_ = decoder.Process.Kill()
		_ = sink.Process.Kill()
	})
	defer stop()

	if decoderIn != nil {
		go func() {
			_, _ = io.Copy(decoderIn, stream.body)
			decoderIn.Close()
		}()
	}
	sinkDone := make(chan struct{})
	go func() {
		_ = sink.Wait()
		cancel() // without it nothing would sound
		close(sinkDone)
	}()

	// Pump ends when the decoder does, and closes the sink, which then plays
	// what it still has.
	out := &gainWriter{dst: sinkIn, gain: p.gain, onFirst: onStart}
	audio.Pump(sound, out)
	err = decoder.Wait()
	<-sinkDone
	if msg := audio.LastLine(stderr.String()); msg != "" {
		return errors.New(clean(msg))
	}
	if err != nil {
		return err
	}
	return errors.New("the station stopped sending")
}

// decoderArgs turns the station into plain sound. What a station sends can be
// a playlist for ffmpeg, so it may only open what a stream needs: never files.
func decoderArgs(s opened) []string {
	args := []string{"-hide_banner", "-loglevel", "error"}
	if s.body != nil {
		args = append(args, "-protocol_whitelist", "pipe", "-i", "pipe:0")
	} else {
		args = append(args, "-nostdin", "-protocol_whitelist", "http,https,tcp,tls,crypto,data",
			"-user_agent", userAgent, "-rw_timeout", "15000000",
			"-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "4", "-i", s.url)
	}
	args = append(args, "-map", "0:a:0")
	return append(append(args, audio.Format()...), "pipe:1")
}

// gainWriter passes 16-bit samples on at the volume of the player.
type gainWriter struct {
	dst     io.WriteCloser
	gain    func() float64
	onFirst func()
	buf     []byte
	half    []byte // first byte of a sample cut in two writes
}

func (g *gainWriter) Write(b []byte) (int, error) {
	if g.onFirst != nil {
		g.onFirst()
		g.onFirst = nil
	}
	g.buf = append(append(g.buf[:0], g.half...), b...)
	whole := len(g.buf) &^ 1
	gain := g.gain()
	for i := 0; i < whole; i += 2 {
		v := int16(uint16(g.buf[i]) | uint16(g.buf[i+1])<<8)
		v = int16(math.Round(float64(v) * gain))
		g.buf[i], g.buf[i+1] = byte(v), byte(uint16(v)>>8)
	}
	g.half = append(g.half[:0], g.buf[whole:]...)
	if _, err := g.dst.Write(g.buf[:whole]); err != nil {
		return 0, err
	}
	return len(b), nil
}

func (g *gainWriter) Close() error { return g.dst.Close() }
