package host

import (
	"errors"

	"golang.org/x/sys/unix"
)

// MacOSVersion returns the version of macOS, such as "15.1".
func (Host) MacOSVersion() (string, error) {
	return unix.Sysctl("kern.osproductversion")
}

// AppleSilicon reports whether the host has an Apple Silicon processor, even if
// paddock itself is an Intel build running under Rosetta.
func (Host) AppleSilicon() (bool, error) {
	v, err := unix.SysctlUint32("hw.optional.arm64")
	if errors.Is(err, unix.ENOENT) {
		return false, nil // Intel Macs do not have this value
	}
	return v == 1, err
}

// Virtualization reports whether the host can run virtual machines.
func (Host) Virtualization() (bool, error) {
	v, err := unix.SysctlUint32("kern.hv_support")
	return v == 1, err
}

// Memory returns the size of the host's memory in bytes.
func (Host) Memory() (uint64, error) {
	return unix.SysctlUint64("hw.memsize")
}

// FreeDisk returns the space available to the user, in bytes, on the volume
// that holds path. The path must exist.
func (Host) FreeDisk(path string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
