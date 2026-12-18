//go:build darwin && cgo

package mediakeys

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices
int mixtuiTapAllowed(void);
int mixtuiRunTap(void);
*/
import "C"

import (
	"runtime"
	"time"
)

// askAgain is how often the permission is looked for, until it is there.
const askAgain = 3 * time.Second

var current tap

// listen runs the event tap, in a thread of its own. It never asks for the
// permission: it waits for it, so that granting it needs no restart.
func listen() {
	runtime.LockOSThread()
	for C.mixtuiTapAllowed() == 0 {
		time.Sleep(askAgain)
	}
	C.mixtuiRunTap() // only comes back if there can be no tap
}

//export mixtuiMediaKey
func mixtuiMediaKey(data C.longlong) C.int {
	if current.handle(int64(data)) {
		return 1
	}
	return 0
}
