// Package musicwatch tells when Music changes what it plays, as soon as it does.
//
// Music announces it to the whole system. The announcement only says that it is
// time to ask: without it, the app finds out the next time it asks anyway.
package musicwatch

// One is enough for several changes in a row: they are all read at once.
var changed = make(chan struct{}, 1)

// Changed delivers the announcements. They only arrive while Run does.
func Changed() <-chan struct{} { return changed }

func announce() {
	select {
	case changed <- struct{}{}:
	default:
	}
}
