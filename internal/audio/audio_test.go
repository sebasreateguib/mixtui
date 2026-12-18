package audio

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// recorder keeps what is written to it, and when the first write came.
type recorder struct {
	bytes.Buffer
	first  chan struct{}
	failed bool // every write fails
	closed bool
}

func (r *recorder) Write(b []byte) (int, error) {
	select {
	case <-r.first:
	default:
		close(r.first)
	}
	if r.failed {
		return 0, errors.New("player stopped")
	}
	return r.Buffer.Write(b)
}

func (r *recorder) Close() error { r.closed = true; return nil }

// The sound is held back until Lead of it came, then passed on whole.
func TestPumpHoldsTheLeadBack(t *testing.T) {
	src, w := io.Pipe()
	dst := &recorder{first: make(chan struct{})}
	done := make(chan struct{})
	go func() { Pump(src, dst); close(done) }()

	sound := bytes.Repeat([]byte{1, 2, 3, 4}, leadBytes) // 4 leads
	w.Write(sound[:leadBytes-4])
	select {
	case <-dst.first:
		t.Fatal("sound passed on before the lead came")
	case <-time.After(50 * time.Millisecond):
	}
	w.Write(sound[leadBytes-4:])
	w.Close()
	<-done
	if !bytes.Equal(dst.Bytes(), sound) || !dst.closed {
		t.Fatalf("passed on %d bytes of %d, closed %v", dst.Len(), len(sound), dst.closed)
	}
}

// A video shorter than the lead still plays.
func TestPumpPassesAShortSoundOn(t *testing.T) {
	dst := &recorder{first: make(chan struct{})}
	Pump(io.NopCloser(bytes.NewReader([]byte{1, 2, 3, 4})), dst)
	if dst.Len() != 4 {
		t.Fatalf("passed on %d bytes", dst.Len())
	}
}

// When the player stops, the sound is still read, so that ffmpeg goes on.
func TestPumpDrainsWhenThePlayerStops(t *testing.T) {
	src := bytes.NewReader(make([]byte, 3*leadBytes))
	Pump(io.NopCloser(src), &recorder{first: make(chan struct{}), failed: true})
	if src.Len() != 0 {
		t.Fatalf("%d bytes left unread", src.Len())
	}
}

func TestTail(t *testing.T) {
	b := &Tail{Max: 5}
	b.Write([]byte("abc"))
	b.Write([]byte("defg"))
	if got := b.String(); got != "cdefg" {
		t.Fatalf("tail = %q", got)
	}
}

func TestSinkArgs(t *testing.T) {
	args := strings.Join(sinkArgs(), " ")
	if !strings.Contains(args, "-f s16le -ar 48000 -ac 2 -i pipe:0") || !strings.Contains(args, "-f audiotoolbox") {
		t.Errorf("sink args: %s", args)
	}
}
