//go:build !darwin || !cgo

package musicwatch

// Run runs app. Without a C compiler nothing is announced.
func Run(app func()) { app() }
