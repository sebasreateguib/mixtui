package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	// blockSize is the piece of a file that is there or not as a whole.
	blockSize = 64 << 10
	// requestBlocks is how much is asked for at a time, 10 MB. YouTube sends
	// a request for the whole file at little more than the speed it plays.
	requestBlocks = 160
	// soonBlocks is how far ahead of what is arriving a block is waited for,
	// instead of asking for it apart.
	soonBlocks = 32

	// stallTime without receiving anything ends a request.
	stallTime = 10 * time.Second
	// A download that was working goes on trying for giveUpTime when the
	// network fails, this far apart.
	networkRetry = 2 * time.Second
	giveUpTime   = time.Minute
)

// errUnkept means that a stream cannot be saved: the disk is full, or it is
// not served in pieces. It can still be played from its URL.
var errUnkept = errors.New("the stream cannot be saved")

// statusError is an answer from YouTube other than the stream.
type statusError int

func (e statusError) Error() string { return "YouTube answered " + strconv.Itoa(int(e)) }

// download saves a stream in a file, from the start to the end except for what
// is waited for, which goes first: a video can be moved to a part that has not
// arrived yet. With all its blocks it only gives access to the file.
type download struct {
	kind   string
	size   int64
	f      *os.File
	client *http.Client
	ctx    context.Context
	stop   context.CancelFunc

	mu      sync.Mutex
	url     string
	have    []bool // by block
	left    int    // blocks missing
	at      int    // block that arrives next
	unkept  bool
	waiters []*waiter     // oldest first
	wake    chan struct{} // a waiter came
}

type waiter struct {
	block int
	done  chan error // buffered
}

func newDownload(kind, url string, size int64, f *os.File, client *http.Client) *download {
	d := &download{kind: kind, url: url, size: size, f: f, client: client, wake: make(chan struct{}, 1)}
	d.ctx, d.stop = context.WithCancel(context.Background())
	d.left = int((size + blockSize - 1) / blockSize)
	d.have = make([]bool, d.left)
	return d
}

// savedDownload is one that is complete.
func savedDownload(kind string, size int64, f *os.File) *download {
	d := newDownload(kind, "", size, f, nil)
	d.left = 0
	for i := range d.have {
		d.have[i] = true
	}
	return d
}

func (d *download) complete() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.left == 0
}

// setURL replaces the URL, which may have expired.
func (d *download) setURL(url string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.url = url
}

func (d *download) source() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.url
}

func (d *download) close() {
	d.stop()
	_ = d.f.Close()
}

// run downloads until the file is complete, and reports whether it is.
//
// What YouTube refuses is not asked for again until somebody waits for it: the
// player decides how many times to try (see maxRetries).
func (d *download) run() bool {
	progress := time.Now()
	for {
		start, end := d.pick()
		if start == end {
			return true
		}
		got, err := d.fetch(start, end)
		if got {
			progress = time.Now()
		}
		if d.ctx.Err() != nil {
			return false
		}
		if err == nil {
			continue
		}
		var status statusError
		refused := errors.As(err, &status) && status < 500 && status != http.StatusTooManyRequests
		switch {
		case errors.Is(err, errUnkept):
			d.fail(err)
			return false
		case refused || !d.started() || time.Since(progress) > giveUpTime:
			d.fail(err)
			if !d.park() {
				return false
			}
			progress = time.Now()
		default:
			select {
			case <-time.After(networkRetry):
			case <-d.ctx.Done():
				return false
			}
		}
	}
}

func (d *download) started() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.left < len(d.have)
}

// pick returns the next blocks to ask for: the ones waited for, or the missing
// ones after the last that arrived. There are none when the file is complete.
func (d *download) pick() (start, end int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.left == 0 {
		return 0, 0
	}
	start = d.at
	if len(d.waiters) > 0 {
		start = d.waiters[0].block
	}
	for start >= len(d.have) || d.have[start] {
		start++
		if start >= len(d.have) {
			start = 0
		}
	}
	end = start + 1
	for end < len(d.have) && end-start < requestBlocks && !d.have[end] {
		end++
	}
	d.at = start
	return start, end
}

// fetch asks for the blocks from start to end, and saves them. It stops before
// the end when another part is waited for. got tells whether any arrived.
func (d *download) fetch(start, end int) (got bool, err error) {
	ctx, cancel := context.WithCancel(d.ctx)
	defer cancel()
	stall := time.AfterFunc(stallTime, cancel)
	defer stall.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.source(), nil)
	if err != nil {
		return false, errUnkept
	}
	first := int64(start) * blockSize
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", first, min(int64(end)*blockSize, d.size)-1))
	res, err := d.client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return false, errUnkept
	}
	if res.StatusCode != http.StatusPartialContent {
		return false, statusError(res.StatusCode)
	}
	var from, to, size int64
	if _, err := fmt.Sscanf(res.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &size); err != nil || from != first || size != d.size {
		return false, errUnkept
	}

	buf := make([]byte, blockSize)
	for b := start; b < end; b++ {
		off := int64(b) * blockSize
		piece := buf[:min(blockSize, d.size-off)]
		if _, err := io.ReadFull(res.Body, piece); err != nil {
			return got, err
		}
		stall.Reset(stallTime)
		if _, err := d.f.WriteAt(piece, off); err != nil {
			return got, errUnkept
		}
		got = true
		if !d.arrived(b) {
			break
		}
	}
	return got, nil
}

// arrived marks a block as saved, and reports whether to go on with the ones
// after it.
func (d *download) arrived(block int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.have[block] = true
	d.left--
	d.at = block + 1
	d.waiters = slices.DeleteFunc(d.waiters, func(w *waiter) bool {
		if w.block != block {
			return false
		}
		w.done <- nil
		return true
	})
	if len(d.waiters) == 0 {
		return true
	}
	next := d.waiters[0].block
	return next >= d.at && next < d.at+soonBlocks
}

// fail gives an error to everyone who waits.
func (d *download) fail(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.unkept = errors.Is(err, errUnkept)
	for _, w := range d.waiters {
		w.done <- err
	}
	d.waiters = nil
}

// park waits for somebody to wait for a block. It returns false when the
// download is stopped.
func (d *download) park() bool {
	for {
		d.mu.Lock()
		waited := len(d.waiters) > 0
		d.mu.Unlock()
		if waited {
			return true
		}
		select {
		case <-d.wake:
		case <-d.ctx.Done():
			return false
		}
	}
}

// wait returns once the block at off is saved, or cannot be.
func (d *download) wait(ctx context.Context, off int64) error {
	block := int(off / blockSize)
	d.mu.Lock()
	if block < 0 || block >= len(d.have) || d.have[block] {
		d.mu.Unlock()
		return nil
	}
	if d.unkept {
		d.mu.Unlock()
		return errUnkept
	}
	w := &waiter{block: block, done: make(chan error, 1)}
	d.waiters = append(d.waiters, w)
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}

	select {
	case err := <-w.done:
		return err
	case <-ctx.Done():
	case <-d.ctx.Done():
		return d.ctx.Err()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.waiters = slices.DeleteFunc(d.waiters, func(o *waiter) bool { return o == w })
	return ctx.Err()
}

// reader reads the file as if it were complete, waiting for what is not there.
type reader struct {
	ctx context.Context
	d   *download
	off int64
}

func (r *reader) Read(p []byte) (int, error) {
	if r.off >= r.d.size {
		return 0, io.EOF
	}
	if err := r.d.wait(r.ctx, r.off); err != nil {
		return 0, err
	}
	n := min(int64(len(p)), blockSize-r.off%blockSize, r.d.size-r.off) // up to the end of the block
	read, err := r.d.f.ReadAt(p[:n], r.off)
	r.off += int64(read)
	return read, err
}

func (r *reader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += r.off
	case io.SeekEnd:
		offset += r.d.size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start")
	}
	r.off = offset
	return offset, nil
}

// serve answers a request of ffmpeg. An error before the first byte is passed
// on, for the player to tell what YouTube refuses, and what cannot be saved is
// played from YouTube.
func (d *download) serve(w http.ResponseWriter, r *http.Request) {
	var from int64
	_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
	if err := d.wait(r.Context(), from); err != nil {
		var status statusError
		switch {
		case errors.Is(err, errUnkept):
			http.Redirect(w, r, d.source(), http.StatusFound)
		case errors.As(err, &status):
			w.WriteHeader(int(status))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeContent(w, r, "", time.Time{}, &reader{ctx: r.Context(), d: d})
}
