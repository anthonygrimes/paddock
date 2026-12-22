package style

import (
	"io"
	"strings"
	"testing"
)

func TestPaint(t *testing.T) {
	for label, want := range map[string]string{
		ActionPrefix: "\x1b[34m==>\x1b[m",
		ErrorLabel:   "\x1b[31mError:\x1b[m",
		WarningLabel: "\x1b[33mWarning:\x1b[m",
		HintLabel:    "\x1b[36mHint:\x1b[m",
		RunLabel:     "\x1b[32mRun:\x1b[m",
		NoteLabel:    "\x1b[35mNote:\x1b[m",
		"Other:":     "Other:",
	} {
		if got := paint(label, true); got != want {
			t.Errorf("paint(%q, true) = %q, want %q", label, got, want)
		}
		if got := paint(label, false); got != label {
			t.Errorf("paint(%q, false) = %q, want it unchanged", label, got)
		}
	}
}

func TestLinesArePlainWithoutTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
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

func TestAllowed(t *testing.T) {
	for _, tc := range []struct {
		name, noColor, term string
		flag, want          bool
	}{
		{name: "default", term: "xterm", want: true},
		{name: "NO_COLOR", noColor: "1", term: "xterm"},
		{name: "dumb terminal", term: "dumb"},
		{name: "flag", term: "xterm", flag: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", tc.noColor)
			t.Setenv("TERM", tc.term)
			SetNoColor(tc.flag)
			t.Cleanup(func() { SetNoColor(false) })
			if got := Allowed(); got != tc.want {
				t.Errorf("Allowed() = %v, want %v", got, tc.want)
			}
		})
	}
}
