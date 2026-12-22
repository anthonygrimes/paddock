// Package style prints the kinds of lines that commands share, so that they
// look the same everywhere: actions, warnings, hints and other labels.
//
// Only a line's prefix is colored, and only on a terminal. What an action led
// to is printed under it as plain text, starting with the outcome.
package style

import (
	"fmt"
	"io"
	"os"

	"github.com/anthonygrimes/paddock/internal/term"
)

// The escape sequences that start each style, and the one that ends them all.
const (
	Bold    = "\x1b[1m"
	Red     = "\x1b[31m"
	Green   = "\x1b[32m"
	Yellow  = "\x1b[33m"
	Blue    = "\x1b[34m"
	Cyan    = "\x1b[36m"
	Magenta = "\x1b[35m"
	Reset   = "\x1b[m"
)

// The prefixes that lines start with.
const (
	ActionPrefix = "==>"
	ErrorLabel   = "Error:"
	WarningLabel = "Warning:"
	HintLabel    = "Hint:"
	RunLabel     = "Run:"
	NoteLabel    = "Note:"
)

var colors = map[string]string{
	ActionPrefix: Blue,
	ErrorLabel:   Red,
	WarningLabel: Yellow,
	HintLabel:    Cyan,
	RunLabel:     Green,
	NoteLabel:    Magenta,
}

var noColor bool

// SetNoColor sets whether the user asked for no color with --no-color. It must
// be called before anything is printed.
func SetNoColor(off bool) { noColor = off }

// Allowed reports whether the user allows color. Whether a stream can show it
// is a separate question.
func Allowed() bool {
	return !noColor && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}

// Label returns label, which is one of this package's prefixes, in its color if
// w is a terminal and color is allowed.
func Label(w io.Writer, label string) string {
	return paint(label, Allowed() && term.IsTerminal(w))
}

func paint(label string, color bool) string {
	if code := colors[label]; color && code != "" {
		return code + label + Reset
	}
	return label
}

// Action prints a line that says what paddock is about to do.
func Action(w io.Writer, format string, args ...any) {
	printLine(w, ActionPrefix, format, args...)
}

// Warning prints a line about something the user should know.
func Warning(w io.Writer, format string, args ...any) {
	printLine(w, WarningLabel, format, args...)
}

// Hint prints a line that suggests what to do next.
func Hint(w io.Writer, format string, args ...any) {
	printLine(w, HintLabel, format, args...)
}

func printLine(w io.Writer, label, format string, args ...any) {
	_, _ = fmt.Fprintf(w, "%s %s\n", Label(w, label), fmt.Sprintf(format, args...))
}
