package youtube

import (
	"io"
	"os/exec"
	"strconv"
	"time"
)

// The sound of a video does not go to the output device from the ffmpeg that
// decodes it, but through a pipe to a second ffmpeg that only plays it, with
// audioLead of it waiting in between.
//
// ffmpeg's output for macOS (audiotoolbox) queues two packets, about 46 ms.
// When the sound comes only as fast as it plays, which is what happens after
// ffmpeg waited for the picture when starting in the middle of a video, that
// queue runs dry between packets, and Bluetooth headphones such as AirPods
// stay silent. With the sound held back first, the player always has some
// waiting.
const (
	audioRate     = 48000 // Hz, what Bluetooth headphones play at
	audioChannels = 2
	audioLead     = 250 * time.Millisecond
	// audioLeadBytes is audioLead of 16-bit samples.
	audioLeadBytes = int(audioRate*audioLead/time.Second) * audioChannels * 2
)

// audioFormat is the options that describe the sound in the pipe, on both
// sides of it.
func audioFormat() []string {
	return []string{"-f", "s16le", "-ar", strconv.Itoa(audioRate), "-ac", strconv.Itoa(audioChannels)}
}

// sinkArgs plays the sound read from stdin on the default output device.
func sinkArgs() []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	args = append(args, audioFormat()...)
	return append(args, "-i", "pipe:0", "-f", "audiotoolbox", "-")
}

// newSink returns the command of the player, not started.
func newSink(stderr io.Writer) *exec.Cmd {
	cmd := exec.Command("ffmpeg", sinkArgs()...)
	cmd.Stderr = stderr
	return cmd
}

// pump passes the sound from src on to dst, holding audioLeadBytes of it back
// before the first write, then closes both. When dst fails (the player
// stopped), the rest of src is read and dropped, so that the picture goes on.
func pump(src io.ReadCloser, dst io.WriteCloser) {
	defer src.Close()
	defer dst.Close()

	held := make([]byte, 0, audioLeadBytes)
	buf := make([]byte, 32*1024)
	for len(held) < audioLeadBytes {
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
