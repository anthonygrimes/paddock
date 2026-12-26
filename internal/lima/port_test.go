package lima

import "testing"

func TestSocketName(t *testing.T) {
	for _, tc := range []struct {
		port Port
		name string
	}{
		{Port{Guest: 3000, Host: 8080}, "1f900bb8"},
		{Port{Guest: 1, Host: 1}, "00010001"},
		{Port{Guest: 65535, Host: 65535}, "ffffffff"},
	} {
		if got := tc.port.socketName(); got != tc.name || len(got) != len("ssh.sock") {
			t.Errorf("%+v.socketName() = %q, want %q", tc.port, got, tc.name)
		}
		if got, ok := parseSocketName(tc.name); !ok || got != tc.port {
			t.Errorf("parseSocketName(%q) = %+v, %v, want %+v", tc.name, got, ok, tc.port)
		}
	}
	for _, name := range []string{"", "ssh.sock", "1F900BB8", "00000bb8", "1f900000", "bb8", "01f900bb8", "+1f900bb"} {
		if got, ok := parseSocketName(name); ok {
			t.Errorf("parseSocketName(%q) = %+v, want it not to be a port", name, got)
		}
	}
}
