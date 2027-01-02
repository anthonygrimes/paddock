package output

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestTable(t *testing.T) {
	long := strings.Repeat("x", 300) // wider than any terminal, but not cut
	headers := []string{"NAME", "STATUS"}
	rows := [][]string{{"dev", "Stopped"}, {"世界世界", "Running"}, {long, ""}}
	pad := func(s string, width int) string { return s + strings.Repeat(" ", 302-width) }
	want := pad("NAME", 4) + "STATUS\n" + pad("dev", 3) + "Stopped\n" + pad("世界世界", 8) + "Running\n" + long + "\n"

	var got strings.Builder
	if err := Table(&got, headers, rows, nil); err != nil || got.String() != want {
		t.Errorf("Table = %v and wrote\n%q\nwant\n%q", err, got.String(), want)
	}
}

func TestTableColor(t *testing.T) {
	green := func(_, col int) lipgloss.Style {
		if col == 1 {
			return lipgloss.NewStyle().Foreground(lipgloss.Green)
		}
		return lipgloss.NewStyle()
	}
	got := renderTable([]string{"NAME", "STATUS"}, [][]string{{"paddock", "Up"}}, green, true, 0)
	if want := "\x1b[2mNAME\x1b[m     \x1b[2mSTATUS\x1b[m\npaddock  \x1b[32mUp\x1b[m\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTableWraps(t *testing.T) {
	headers := []string{"NAME", "TOOLS"}
	rows := [][]string{{"web", "Go, Claude Code, Docker"}, {"api", "none"}}
	const whole = "NAME  TOOLS\nweb   Go, Claude Code, Docker\napi   none\n"
	for _, tc := range []struct {
		name  string
		width int
		want  string
	}{
		{"not a terminal", 0, whole},
		{"just fits", 29, whole},
		{"one too narrow", 28, "NAME  TOOLS\nweb   Go, Claude Code,\n      Docker\napi   none\n"},
		{"narrower than an item", 12, "NAME  TOOLS\nweb   Go,\n      Claude Code,\n      Docker\napi   none\n"},
		{"no room for the column", 8, whole},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := renderTable(headers, rows, nil, false, tc.width); got != tc.want {
				t.Errorf("got\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}
