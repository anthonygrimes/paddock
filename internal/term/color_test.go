package term

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestPaint(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Red)
	for _, tc := range []struct {
		style      lipgloss.Style
		text, want string
	}{
		{red, "Error:", "\x1b[31mError:\x1b[m"},
		{red.Bold(true), "a\tb ", "\x1b[1;31ma\tb \x1b[m"},
		{lipgloss.NewStyle(), "a\tb", "a\tb"},
	} {
		if got := paint(tc.style, tc.text, true); got != tc.want {
			t.Errorf("paint(%q, true) = %q, want %q", tc.text, got, tc.want)
		}
		if got := paint(tc.style, tc.text, false); got != tc.text {
			t.Errorf("paint(%q, false) = %q, want it unchanged", tc.text, got)
		}
	}
}

func TestPaintIsPlainWithoutTerminal(t *testing.T) {
	t.Setenv("CLICOLOR_FORCE", "1")
	if got := Paint(&strings.Builder{}, lipgloss.NewStyle().Bold(true), "x"); got != "x" {
		t.Errorf("Paint to a pipe = %q, want it unchanged", got)
	}
}

func TestColorAllowed(t *testing.T) {
	t.Cleanup(func() { SetNoColor(false) })
	for _, off := range []bool{true, false} {
		SetNoColor(off)
		if got := ColorAllowed(); got != !off {
			t.Errorf("after SetNoColor(%v), ColorAllowed() = %v, want %v", off, got, !off)
		}
	}
}
