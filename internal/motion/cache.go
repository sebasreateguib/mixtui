package motion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// maxCacheBytes is the room for the covers: about 60 albums.
	maxCacheBytes = 200 << 20
	// noneFor is how long an album without animated cover is not looked for
	// again: it may get one.
	noneFor = 14 * 24 * time.Hour
	// maxCover is the longest animation that is kept, in seconds.
	maxCover = "60"

	videoExt, noneExt = ".mp4", ".none"
)

// Check reports whether ffmpeg, which downloads and plays the covers, is there.
func Check() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return errors.New("animated covers need ffmpeg: brew install ffmpeg")
	}
	return nil
}

func cacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mixtui", "covers"), nil
}

// Fetch returns the file with the animated cover of the album of a song, which
// is downloaded once, or ErrNone.
func Fetch(ctx context.Context, s Song) (string, error) {
	key := Key(s.Artist, s.Album)
	if key == "" {
		return "", ErrNone
	}
	dir, err := cacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(key))
	name := filepath.Join(dir, hex.EncodeToString(sum[:12]))
	now := time.Now()
	if _, err := os.Stat(name + videoExt); err == nil {
		_ = os.Chtimes(name+videoExt, now, now) // see prune
		return name + videoExt, nil
	}
	if info, err := os.Stat(name + noneExt); err == nil && now.Sub(info.ModTime()) < noneFor {
		return "", ErrNone
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stream, err := find(ctx, s)
	if errors.Is(err, ErrNone) && !errors.Is(err, errNoAlbum) { // another song may find it
		_ = os.WriteFile(name+noneExt, nil, 0o644)
	}
	if err != nil {
		return "", err
	}
	if err := download(ctx, stream, name+videoExt); err != nil {
		return "", err
	}
	_ = os.Remove(name + noneExt)
	prune(dir, maxCacheBytes)
	return name + videoExt, nil
}

// download saves a stream as it is, in a file that only gets its name once it
// is complete.
func download(ctx context.Context, stream, to string) error {
	part := fmt.Sprintf("%s.%d.part", to, os.Getpid())
	defer os.Remove(part)
	out, err := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-protocol_whitelist", "https,tls,tcp,crypto", "-i", stream,
		"-map", "0:v:0", "-c", "copy", "-t", maxCover, "-f", "mp4", "file:"+part).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("could not download the cover: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(part, to)
}

// Forget removes a cover that does not play, to download it again.
func Forget(path string) { _ = os.Remove(path) }

// prune removes the covers that have not been used for the longest, until the
// rest take up to limit bytes, and what an interrupted download left.
func prune(dir string, limit int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var covers []os.FileInfo
	for _, e := range entries {
		info, err := e.Info()
		switch {
		case err != nil || !info.Mode().IsRegular():
		case strings.HasSuffix(info.Name(), videoExt):
			covers = append(covers, info)
		case strings.HasSuffix(info.Name(), ".part") && time.Since(info.ModTime()) > time.Hour:
			_ = os.Remove(filepath.Join(dir, info.Name()))
		}
	}
	slices.SortFunc(covers, func(a, b os.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	var total int64
	for _, c := range covers {
		if total += c.Size(); total > limit {
			_ = os.Remove(filepath.Join(dir, c.Name()))
		}
	}
}
