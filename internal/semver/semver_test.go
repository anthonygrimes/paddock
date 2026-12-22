package semver

import "testing"

func TestAtLeast(t *testing.T) {
	for _, tc := range []struct {
		version  string
		want, ok bool
	}{
		{"2.3.0", true, true},
		{"2.3.1", true, true},
		{"2.10.0", true, true},
		{"3.0", true, true},
		{"2.2.9", false, true},
		{"2.3.0-rc.1", true, true},
		{"HEAD-abc123", false, false},
		{"", false, false},
	} {
		if got, ok := AtLeast(tc.version, "2.3.0"); got != tc.want || ok != tc.ok {
			t.Errorf("AtLeast(%q, 2.3.0) = %v, %v, want %v, %v", tc.version, got, ok, tc.want, tc.ok)
		}
	}
}
