package instancename

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	for name, want := range map[string]bool{
		"paddock": true, "dev": true, "my-app-2": true, "paddocks": true, strings.Repeat("a", 30): true,
		strings.Repeat("a", 31): false, "": false, " ": false, "Dev": false, "-dev": false, "dev-": false,
		"a--b": false, "a_b": false, "../dev": false, "dev\n": false,
		"paddock-": false, "paddock-dev": false, "paddock-paddock": false,
	} {
		if got := Valid(name); got != want {
			t.Errorf("Valid(%q) = %v, want %v", name, got, want)
		}
	}
}
