package host

import "testing"

// TestHost checks that every fact can be read on a real Mac.
func TestHost(t *testing.T) {
	var h Host
	if v, err := h.MacOSVersion(); err != nil || v == "" {
		t.Errorf("MacOSVersion() = %q, %v, want a version", v, err)
	}
	if _, err := h.AppleSilicon(); err != nil {
		t.Errorf("AppleSilicon() failed: %v", err)
	}
	if _, err := h.Virtualization(); err != nil {
		t.Errorf("Virtualization() failed: %v", err)
	}
	if n, err := h.Memory(); err != nil || n < 1<<30 {
		t.Errorf("Memory() = %d, %v, want at least 1 GiB", n, err)
	}
	if n, err := h.FreeDisk(t.TempDir()); err != nil || n == 0 {
		t.Errorf("FreeDisk() = %d, %v, want some space", n, err)
	}
}
