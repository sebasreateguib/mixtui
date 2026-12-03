package tempfile

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const prefix = "applemusictui-test-"

func TestName(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	name := Name(prefix, "7.rgb")
	want := fmt.Sprintf("%s%d-7.rgb", prefix, os.Getpid())
	if filepath.Base(name) != want || !strings.HasPrefix(name, os.TempDir()) {
		t.Errorf("Name = %s, want %s in %s", name, want, os.TempDir())
	}
}

func TestRemoveStale(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Skip("cannot get a finished process:", err)
	}
	pid := dead.Process.Pid
	files := map[string]bool{ // name: kept
		fmt.Sprintf("%s%d-1.rgb", prefix, pid):          false,
		fmt.Sprintf("%s%d-probe-x.rgb", prefix, pid):    false,
		fmt.Sprintf("%s%d-1.rgb", prefix, os.Getppid()): true, // running
		fmt.Sprintf("%s%d-1.rgb", prefix, os.Getpid()):  true, // ours
		prefix + "nopid.rgb":                            true,
		fmt.Sprintf("other-%d-1.rgb", pid):              true,
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	RemoveStale(prefix)
	for name, kept := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if exists := err == nil; exists != kept {
			t.Errorf("%s: exists %v, want %v", name, exists, kept)
		}
	}
}
