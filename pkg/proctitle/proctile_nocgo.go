//go:build !cgo

package proctitle

// SetProcTitle is a no-op when CGO is disabled, as gspt requires CGO.
var SetProcTitle = func(title string) {}
