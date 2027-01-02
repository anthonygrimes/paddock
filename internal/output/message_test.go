package output

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestLinesArePlainWithoutTerminal(t *testing.T) {
	for want, print := range map[string]func(io.Writer, string, ...any){
		"==> Doing \"x\"\n":      Action,
		"Warning: Doing \"x\"\n": Warning,
		"Hint: Doing \"x\"\n":    Hint,
	} {
		var got strings.Builder
		print(&got, "Doing %q", "x")
		if got.String() != want {
			t.Errorf("printed %q, want %q", got.String(), want)
		}
	}
}

func TestEmbolden(t *testing.T) {
	got := fmt.Sprintf("run %q or %s", embolden([]any{"a b", "c"})...)
	if want := "run \x1b[1m\"a b\"\x1b[m or \x1b[1mc\x1b[m"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
