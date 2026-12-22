// Package buildinfo describes the running paddock binary.
package buildinfo

import (
	"runtime"
	"runtime/debug"
)

// version is set by release builds, with -ldflags "-X".
var version string

// Version returns the version paddock was built from, or "unknown".
func Version() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}

// Platform returns the platform paddock was built for, such as "darwin/arm64".
func Platform() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}
