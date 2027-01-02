package output

import (
	"fmt"
	"image/color"
	"io"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/term"
)

// Action prints a line that says what paddock is about to do. What it led to is
// printed under it as plain text, starting with the outcome.
func Action(w io.Writer, format string, args ...any) {
	printLine(w, lipgloss.Blue, "==>", format, args...)
}

// Warning prints a line about something the user should know.
func Warning(w io.Writer, format string, args ...any) {
	printLine(w, lipgloss.Yellow, "Warning:", format, args...)
}

// Hint prints a line that suggests what to do next. The arguments stand out, as
// they are the commands to run.
func Hint(w io.Writer, format string, args ...any) {
	if term.Color(w) {
		printLine(w, lipgloss.Cyan, "Hint:", format, embolden(args)...)
		return
	}
	printLine(w, lipgloss.Cyan, "Hint:", format, args...)
}

func printLine(w io.Writer, c color.Color, label, format string, args ...any) {
	label = term.Paint(w, lipgloss.NewStyle().Foreground(c), label)
	_, _ = fmt.Fprintf(w, "%s %s\n", label, fmt.Sprintf(format, args...))
}

// bold formats a value as usual, but in bold.
type bold struct{ value any }

func (b bold) Format(f fmt.State, verb rune) {
	text := fmt.Sprintf(fmt.FormatString(f, verb), b.value)
	_, _ = io.WriteString(f, lipgloss.NewStyle().Bold(true).TabWidth(lipgloss.NoTabConversion).Render(text))
}

func embolden(args []any) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = bold{arg}
	}
	return out
}
