package term

import (
	"os"
	"strings"
	"testing"
)

func TestIsTerminal(t *testing.T) {
	// The null device is a character device, like a terminal, but isn't one.
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	if IsTerminal(null) {
		t.Errorf("IsTerminal(%s) = true, want false", os.DevNull)
	}
	if IsTerminal(strings.NewReader("")) {
		t.Error("IsTerminal(strings.Reader) = true, want false")
	}
}
