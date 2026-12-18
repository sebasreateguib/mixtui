package mediakeys

import "testing"

const (
	play, next, previous, fast, rewind = 16, 17, 18, 19, 20

	down, up = 0xa, 0xb
)

func event(key, state, repeat int64) int64 { return key<<16 | state<<8 | repeat }

func drain() (keys []Key) {
	for {
		select {
		case k := <-pressed:
			keys = append(keys, k)
		default:
			return keys
		}
	}
}

func TestKeysAreTaken(t *testing.T) {
	defer Take(false)
	Take(true)
	for code, want := range map[int64]Key{next: Next, fast: Next, previous: Previous, rewind: Previous} {
		var tp tap
		for _, e := range []int64{event(code, down, 0), event(code, down, 1), event(code, up, 0)} {
			if !tp.handle(e) {
				t.Errorf("key %d: %#x went to the system", code, e)
			}
		}
		if keys := drain(); len(keys) != 1 || keys[0] != want {
			t.Errorf("key %d: pressed %v", code, keys)
		}
	}
	// The others are never taken.
	var tp tap
	for code := range int64(40) {
		if code < next || code > rewind {
			if tp.handle(event(code, down, 0)) {
				t.Errorf("key %d was taken", code)
			}
		}
	}
	if keys := drain(); keys != nil {
		t.Errorf("pressed %v", keys)
	}
}

func TestKeysGoToTheSystem(t *testing.T) {
	var tp tap
	Take(false)
	if tp.handle(event(fast, down, 0)) || tp.handle(event(fast, up, 0)) || drain() != nil {
		t.Fatal("a key was taken")
	}
}

// The release goes where the press went, whatever changed meanwhile.
func TestAPressIsNotSplit(t *testing.T) {
	defer Take(false)
	var tp tap
	Take(true)
	tp.handle(event(fast, down, 0))
	Take(false)
	if !tp.handle(event(fast, up, 0)) {
		t.Error("the system got a release without its press")
	}
	tp.handle(event(fast, down, 0))
	Take(true)
	if tp.handle(event(fast, up, 0)) {
		t.Error("the system got a press without its release")
	}
	drain()
}

// A full queue does not block the keyboard.
func TestNobodyListens(t *testing.T) {
	defer Take(false)
	Take(true)
	var tp tap
	for range 3 * cap(pressed) {
		tp.handle(event(next, down, 0))
	}
	if n := len(drain()); n != cap(pressed) {
		t.Errorf("%d keys kept", n)
	}
}
