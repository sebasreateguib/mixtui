//go:build !darwin || !cgo

package mediakeys

// listen does nothing: the app was built without a C compiler, and the keys go
// to Music.
func listen() {}
