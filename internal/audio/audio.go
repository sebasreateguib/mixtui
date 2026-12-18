// Package audio plays sound on the default output device, through ffmpeg. It is
// shared by what the app plays itself: the videos and the radio.
package audio

import (
	"bytes"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The sound does not go to the output device from the ffmpeg that decodes it,
// but through a pipe to a second ffmpeg that only plays it, with Lead of it
// waiting in between.
//
// ffmpeg's output for macOS (audiotoolbox) queues two packets, about 46 ms.
// When the sound comes only as fast as it plays, which is what happens after
// ffmpeg waited for the picture when starting in the middle of a video, that
// queue runs dry between packets, and Bluetooth headphones such as AirPods
// stay silent. With the sound held back first, the player always has some
// waiting.
const (
	rate     = 48000 // Hz, what Bluetooth headphones play at
	channels = 2
	Lead     = 250 * time.Millisecond
	// leadBytes is Lead of 16-bit samples.
	leadBytes = int(rate*Lead/time.Second) * channels * 2
)

// Format is the options that describe the sound in the pipe, on both
// sides of it.
func Format() []string {
	return []string{"-f", "s16le", "-ar", strconv.Itoa(rate), "-ac", strconv.Itoa(channels)}
}

// sinkArgs plays the sound read from stdin on the default output device.
func sinkArgs() []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	args = append(args, Format()...)
	return append(args, "-i", "pipe:0", "-f", "audiotoolbox", "-")
}

// NewSink returns the command of the player, not started.
func NewSink(stderr io.Writer) *exec.Cmd {
	cmd := exec.Command("ffmpeg", sinkArgs()...)
	cmd.Stderr = stderr
	return cmd
}

// Pump passes the sound from src on to dst, holding leadBytes of it back
// before the first write, then closes both. When dst fails (the player
// stopped), the rest of src is read and dropped, so that the picture goes on.
func Pump(src io.ReadCloser, dst io.WriteCloser) {
	defer src.Close()
	defer dst.Close()

	held := make([]byte, 0, leadBytes)
	buf := make([]byte, 32*1024)
	for len(held) < leadBytes {
		n, err := src.Read(buf)
		held = append(held, buf[:n]...)
		if err != nil {
			_, _ = dst.Write(held)
			return
		}
	}
	if _, err := dst.Write(held); err != nil {
		_, _ = io.Copy(io.Discard, src)
		return
	}
	if _, err := io.Copy(dst, src); err != nil {
		_, _ = io.Copy(io.Discard, src)
	}
}

// Tail keeps the last Max bytes written to it: what a command said at the end.
type Tail struct {
	mu  sync.Mutex
	buf bytes.Buffer
	Max int
}

func (t *Tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(b)
	if extra := t.buf.Len() - t.Max; extra > 0 {
		t.buf.Next(extra)
	}
	return len(b), nil
}

func (t *Tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// LastLine returns the last non-empty line of s.
func LastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
