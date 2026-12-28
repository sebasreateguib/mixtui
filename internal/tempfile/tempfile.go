// Package tempfile names the temporary files of the app after the process that
// writes them, so that the ones a crashed or killed run left behind can be
// told apart from those of a running one and removed.
package tempfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Name returns a path in the temporary directory: prefix, the pid, "-" and
// rest. rest may hold a * for os.CreateTemp.
func Name(prefix, rest string) string {
	return NameIn(os.TempDir(), prefix, rest)
}

// NameIn is Name for another directory.
func NameIn(dir, prefix, rest string) string {
	return filepath.Join(dir, fmt.Sprintf("%s%d-%s", prefix, os.Getpid(), rest))
}

// RemoveStale deletes the files named with prefix by processes that are not
// running anymore. Those of running ones are kept: several instances can share
// the directory.
func RemoveStale(prefix string) { RemoveStaleIn(os.TempDir(), prefix) }

// RemoveStaleIn is RemoveStale for another directory.
func RemoveStaleIn(dir, prefix string) {
	names, _ := filepath.Glob(filepath.Join(dir, prefix+"*"))
	for _, name := range names {
		rest := strings.TrimPrefix(filepath.Base(name), prefix)
		digits, _, ok := strings.Cut(rest, "-")
		pid, err := strconv.Atoi(digits)
		if !ok || err != nil || pid <= 0 || pid == os.Getpid() {
			continue
		}
		if unix.Kill(pid, 0) == unix.ESRCH { // no such process
			_ = os.Remove(name)
		}
	}
}
