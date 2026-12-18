package musicwatch

import (
	"os"
	"runtime"
	"testing"
)

func init() { runtime.LockOSThread() }

// The tests run as the app does. They only end if Run returns after it.
func TestMain(m *testing.M) {
	code := 1
	Run(func() { code = m.Run() })
	os.Exit(code)
}

func TestAnnouncementsAreMerged(t *testing.T) {
	for range 3 {
		announce() // nobody listens: it must not block
	}
	<-Changed()
	select {
	case <-Changed():
		t.Fatal("announced twice")
	default:
	}
}
