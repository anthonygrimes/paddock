// Package host reads facts about the machine paddock runs on.
package host

import (
	"errors"
	"runtime"
)

// ErrUnsupported means that a fact cannot be read on this operating system.
var ErrUnsupported = errors.New("not supported on " + runtime.GOOS)

// Host reads facts about the real host.
type Host struct{}

// OS returns the operating system, as runtime.GOOS names it.
func (Host) OS() string { return runtime.GOOS }
