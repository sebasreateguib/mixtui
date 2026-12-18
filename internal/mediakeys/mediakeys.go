// Package mediakeys takes the previous and next keys of the keyboard (F7 and
// F9) while the app plays a list of its own.
//
// macOS gives those keys to Music, which knows nothing about that list and goes
// on with one of its own suggestions. An event tap sees them first. It asks only
// for the media keys, never for what is typed, and needs the terminal to be
// allowed in Accessibility. Without that the keys go to Music, as always.
package mediakeys

import (
	"sync"
	"sync/atomic"
)

// Key is a media key that was pressed.
type Key int

const (
	Previous Key = iota
	Next
)

var (
	pressed = make(chan Key, 8)
	taken   atomic.Bool
	start   sync.Once
)

// Pressed delivers the keys taken from the system. The first call starts to
// listen to them.
func Pressed() <-chan Key {
	start.Do(func() { go listen() })
	return pressed
}

// Take says whether the keys are for the app from now on, or for the system.
func Take(on bool) { taken.Store(on) }

// tap decides about each event of the media keys, in the order they come.
type tap struct {
	held [2]bool // the keys whose press was taken
}

// handle reports whether an event is kept from the system. data has the key, its
// state and whether it repeats, as in the events of type NSSystemDefined.
func (t *tap) handle(data int64) bool {
	var key Key
	switch data >> 16 & 0xffff {
	case 17, 19: // NX_KEYTYPE_NEXT, and NX_KEYTYPE_FAST on Apple keyboards
		key = Next
	case 18, 20: // NX_KEYTYPE_PREVIOUS and NX_KEYTYPE_REWIND
		key = Previous
	default:
		return false
	}
	const down = 0xa
	if data>>8&0xff == down && data&1 == 0 {
		t.held[key] = taken.Load()
		if t.held[key] {
			select {
			case pressed <- key:
			default: // nobody listens
			}
		}
	}
	// The repeats and the release go where the press went: Music never gets
	// half of one, which it would take for a key held down.
	return t.held[key]
}
