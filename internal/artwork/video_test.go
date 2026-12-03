package artwork

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

func testFrame(n int) []byte {
	pix := make([]byte, n)
	for i := range pix {
		pix[i] = byte(i * 7)
	}
	return pix
}

// The inline sequence of a frame decodes back to the frame, twice in a row
// with the reused buffers, in chunks the protocol accepts.
func TestTransmitInline(t *testing.T) {
	v := &Video{id: 42}
	chunk := regexp.MustCompile("\x1b_G([^;]*);([^\x1b]*)\x1b\\\\")
	for round := range 2 {
		pix := testFrame(640 * 360 * 3)
		pix[0] = byte(round)
		if err := v.transmit(pix, 640, 360); err != nil {
			t.Fatal(err)
		}
		var payload bytes.Buffer
		matches := chunk.FindAllSubmatch(v.out, -1)
		for i, m := range matches {
			if len(m[2]) > chunkSize {
				t.Fatalf("chunk %d has %d bytes", i, len(m[2]))
			}
			last := i == len(matches)-1
			if want := fmt.Sprintf("m=%d", map[bool]int{true: 0, false: 1}[last]); !bytes.Contains(m[1], []byte(want)) {
				t.Fatalf("chunk %d: %q lacks %s", i, m[1], want)
			}
			raw, err := base64.StdEncoding.DecodeString(string(m[2]))
			if err != nil {
				t.Fatalf("chunk %d: %v", i, err)
			}
			payload.Write(raw)
		}
		zr, err := zlib.NewReader(&payload)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(zr)
		if err != nil || !bytes.Equal(got, pix) {
			t.Fatalf("round %d: frame does not decode back (err %v)", round, err)
		}
	}
}

func TestFrameDoesNotAllocate(t *testing.T) {
	v := &Video{wake: make(chan struct{}, 1)}
	pix := testFrame(640 * 360 * 3)
	v.Frame(pix, 640, 360)
	if n := testing.AllocsPerRun(50, func() { v.Frame(pix, 640, 360) }); n != 0 {
		t.Errorf("Frame allocates %.0f times", n)
	}
	pix[0]++ // the caller reuses its buffer
	if v.next[0] == pix[0] {
		t.Error("Frame kept the caller's buffer instead of a copy")
	}
}

func TestRemoveStaleFrames(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Skip("cannot get a finished process:", err)
	}
	files := map[string]bool{ // name: kept
		fmt.Sprintf("%s%d-1.rgb", framePrefix, dead.Process.Pid):       false,
		fmt.Sprintf("%s%d-probe-x.rgb", framePrefix, dead.Process.Pid): false,
		fmt.Sprintf("%s%d-1.rgb", framePrefix, os.Getppid()):           true, // running
		fmt.Sprintf("%s%d-1.rgb", framePrefix, os.Getpid()):            true, // ours
		framePrefix + "nopid.rgb":                                      true,
		fmt.Sprintf("other-%d-1.rgb", dead.Process.Pid):                true,
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	removeStaleFrames()
	for name, kept := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if exists := err == nil; exists != kept {
			t.Errorf("%s: exists %v, want %v", name, exists, kept)
		}
	}
}
