//go:build darwin && cgo

package musicwatch

/*
#cgo LDFLAGS: -framework CoreFoundation
void mixtuiWatchMusic(void);
void mixtuiStopWatching(void);
*/
import "C"

// Run runs app and returns when it does, listening to Music meanwhile. macOS
// delivers the announcements to the main thread only, so it has to be called
// from there, and app gets another one.
func Run(app func()) {
	go func() {
		defer C.mixtuiStopWatching()
		app()
	}()
	C.mixtuiWatchMusic()
}

//export mixtuiMusicChanged
func mixtuiMusicChanged() { announce() }
