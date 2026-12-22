//go:build !darwin

package host

func (Host) MacOSVersion() (string, error)   { return "", ErrUnsupported }
func (Host) AppleSilicon() (bool, error)     { return false, ErrUnsupported }
func (Host) Virtualization() (bool, error)   { return false, ErrUnsupported }
func (Host) Memory() (uint64, error)         { return 0, ErrUnsupported }
func (Host) FreeDisk(string) (uint64, error) { return 0, ErrUnsupported }
