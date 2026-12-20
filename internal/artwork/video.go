package artwork

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"github.com/sebasreateguib/mixtui/internal/tempfile"
)

// keptFrames is how many frame files may wait for the terminal to read them.
// Older ones are removed, in case the terminal does not delete them.
const keptFrames = 4

// Synchronized output (mode 2026): the terminal draws nothing between the two.
const (
	syncBegin = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
)

// framePrefix starts the name of every frame file (see tempfile).
const framePrefix = "mixtui-tty-graphics-protocol-"

// Video shows a stream of RGB frames as a single image that is replaced at
// every frame. The UI prints Cells for its ID once; the terminal repaints the
// picture under them, so Bubble Tea never redraws anything for the video.
//
// Frames go through temporary files when the terminal can read them (see
// FilesSupported), which keeps megabytes per second out of the terminal's
// input. Otherwise they are compressed and sent inline.
//
// Frames are copied into two buffers that take turns, so playing a video does
// not allocate memory for every frame.
type Video struct {
	id    uint32
	files bool

	mu    sync.Mutex
	next  []byte // latest frame, valid while fresh
	fresh bool   // next holds a frame not sent yet
	w, h  int
	cols  int
	rows  int
	shown bool
	sent  bool // an image is in the terminal
	gen   int  // grows with Clear, so that a frame in flight is not shown

	// outMu orders the writes of the frames with the one of Clear. It is
	// not mu, so that a slow terminal never makes Frame wait.
	outMu sync.Mutex

	wake chan struct{}
	done chan struct{}

	// Used by loop only.
	work    []byte       // frame being sent
	zbuf    bytes.Buffer // compressed frame, inline only
	zw      *zlib.Writer
	out     []byte   // escape sequences of a frame
	written []string // frame files, oldest first
	seq     atomic.Uint32
}

// NewVideo starts the goroutine that sends frames. files tells whether the
// terminal reads temporary files (see FilesSupported).
func NewVideo(files bool) *Video {
	tempfile.RemoveStale(framePrefix)
	v := &Video{
		id:    uint32(os.Getpid()&0xFFF)<<12 | lastID.Add(1)&0xFFF,
		files: files,
		wake:  make(chan struct{}, 1),
		done:  make(chan struct{}),
	}
	go v.loop()
	return v
}

// ID is the image the cells of the video refer to.
func (v *Video) ID() uint32 { return v.id }

// Files reports whether frames go through files. Inline ones are limited to
// small sizes: compressing one of 1080p takes longer than it is shown.
func (v *Video) Files() bool { return v.files }

// Frame queues a copy of a frame of w x h RGB pixels: pix may be reused once
// it returns. A frame that has not been sent when the next one arrives is
// dropped, so a slow terminal lowers the frame rate instead of falling behind.
func (v *Video) Frame(pix []byte, w, h int) {
	v.mu.Lock()
	if cap(v.next) < len(pix) {
		v.next = make([]byte, len(pix))
	}
	v.next = v.next[:len(pix)]
	copy(v.next, pix)
	v.w, v.h, v.fresh = w, h, true
	v.mu.Unlock()
	v.notify()
}

// Place sets where the video is: cols x rows cells, the size its Cells were
// printed with. Frames are not sent while it is hidden: the last one waits, and
// goes when it shows up.
func (v *Video) Place(cols, rows int, shown bool) {
	v.mu.Lock()
	changed := v.cols != cols || v.rows != rows
	v.cols, v.rows, v.shown = cols, rows, shown
	sent, waiting := v.sent, v.fresh && shown
	v.mu.Unlock()
	if waiting {
		v.notify()
	}
	if changed && shown && sent {
		Place(v.id, cols, rows)
	}
}

// Clear removes the picture from the terminal.
func (v *Video) Clear() {
	v.mu.Lock()
	v.fresh = false
	v.sent = false
	v.gen++
	v.mu.Unlock()
	// A frame being written goes first, and is deleted with the rest.
	v.outMu.Lock()
	Delete(v.id)
	v.outMu.Unlock()
}

// Close stops sending frames and frees the image.
func (v *Video) Close() {
	close(v.done)
	v.Clear()
}

func (v *Video) notify() {
	select {
	case v.wake <- struct{}{}:
	default:
	}
}

func (v *Video) loop() {
	for {
		select {
		case <-v.done:
			for _, name := range v.written {
				_ = os.Remove(name)
			}
			return
		case <-v.wake:
		}

		v.mu.Lock()
		w, h, cols, rows, gen := v.w, v.h, v.cols, v.rows, v.gen
		fresh := v.fresh && v.shown && cols > 0 && rows > 0
		if fresh {
			v.next, v.work = v.work, v.next // Frame fills the other one now
			v.fresh = false
		}
		v.mu.Unlock()
		if !fresh {
			continue
		}

		// Transmitting an image again replaces it and takes its placement
		// with it, so the frame is placed again in the same write. Between
		// the two the picture is gone: a terminal that draws the screen
		// then shows a blank frame, which flickers. Synchronized output
		// makes it wait for the end of the write. Terminals without it
		// ignore the mode.
		v.out = append(v.out[:0], syncBegin...)
		if err := v.transmit(v.work, w, h); err != nil {
			continue
		}
		v.out = fmt.Appendf(v.out, "\x1b_Ga=p,U=1,i=%d,p=1,c=%d,r=%d,q=2\x1b\\", v.id, cols, rows)
		v.out = append(v.out, syncEnd...)

		v.outMu.Lock()
		v.mu.Lock()
		current := gen == v.gen
		if current {
			v.sent = true
		}
		v.mu.Unlock()
		if current {
			// A single Write, like write: see there.
			_, _ = os.Stdout.Write(v.out)
		}
		v.outMu.Unlock()
	}
}

// transmit appends to v.out the escape sequence that replaces the image with
// the frame. Its buffers are reused from one frame to the next.
func (v *Video) transmit(pix []byte, w, h int) error {
	if v.files {
		name, err := v.writeFile(pix)
		if err != nil {
			return err
		}
		v.out = fmt.Appendf(v.out, "\x1b_Ga=t,f=24,s=%d,v=%d,t=t,i=%d,q=2;", w, h, v.id)
		v.out = base64.StdEncoding.AppendEncode(v.out, []byte(name))
		v.out = append(v.out, "\x1b\\"...)
		return nil
	}

	v.zbuf.Reset()
	if v.zw == nil {
		v.zw, _ = zlib.NewWriterLevel(&v.zbuf, zlib.BestSpeed)
	} else {
		v.zw.Reset(&v.zbuf)
	}
	_, _ = v.zw.Write(pix)
	_ = v.zw.Close()

	// Chunks of raw bytes that encode to chunkSize characters of base64.
	raw := v.zbuf.Bytes()
	step := chunkSize / 4 * 3
	for first := true; first || len(raw) > 0; first = false {
		n := min(step, len(raw))
		more := 0
		if n < len(raw) {
			more = 1
		}
		v.out = append(v.out, "\x1b_G"...)
		if first {
			v.out = fmt.Appendf(v.out, "a=t,f=24,o=z,s=%d,v=%d,t=d,i=%d,", w, h, v.id)
		}
		v.out = fmt.Appendf(v.out, "q=2,m=%d;", more)
		v.out = base64.StdEncoding.AppendEncode(v.out, raw[:n])
		v.out = append(v.out, "\x1b\\"...)
		raw = raw[n:]
	}
	return nil
}

// writeFile saves a frame where the terminal accepts temporary files: in the
// temporary directory, with "tty-graphics-protocol" in the name.
func (v *Video) writeFile(pix []byte) (string, error) {
	name := tempfile.Name(framePrefix, fmt.Sprintf("%d.rgb", v.seq.Add(1)))
	if err := os.WriteFile(name, pix, 0o600); err != nil {
		return "", err
	}
	v.written = append(v.written, name)
	if len(v.written) > keptFrames {
		_ = os.Remove(v.written[0]) // already read and deleted, normally
		v.written = v.written[1:]
	}
	return name, nil
}

// FilesSupported asks the terminal whether it reads images from temporary
// files. Like Supported, it reads from stdin and must run before Bubble Tea.
func FilesSupported() bool {
	f, err := os.CreateTemp("", filepath.Base(tempfile.Name(framePrefix, "probe-*.rgb")))
	if err != nil {
		return false
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write([]byte{0, 0, 0})
	f.Close()
	if err != nil {
		return false
	}
	path := base64.StdEncoding.EncodeToString([]byte(name))
	reply := query("\x1b_Gi=32,s=1,v=1,a=q,t=t,f=24;" + path + "\x1b\\\x1b[c")
	return bytes.Contains(reply, []byte("\x1b_Gi=32;OK"))
}

// CellSize returns the size of a terminal cell in pixels, or 0, 0 when the
// terminal does not report it.
func CellSize() (width, height int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 || ws.Xpixel == 0 || ws.Ypixel == 0 {
		return 0, 0
	}
	return int(ws.Xpixel) / int(ws.Col), int(ws.Ypixel) / int(ws.Row)
}
