// Package clierr defines paddock's error type and its exit codes.
//
// [Runtime], [Usage], [Permission], [NotFound] and [Conflict] make an error of
// each kind. Their cause is printed under the message, and may be nil. Their run
// is the command that fixes the problem, or "". The message is one sentence, in
// the user's terms. [Unexpected] is for failures that should not happen.
package clierr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/term"
)

// Exit codes are part of paddock's API
const (
	ExitOK          = 0
	ExitRuntime     = 1   // general runtime or upstream failure
	ExitUsage       = 2   // invalid usage, unknown flag or bad flag value
	ExitAuth        = 3   // authentication or permission failure
	ExitNotFound    = 4   // target resource not found
	ExitConflict    = 5   // conflict or failed precondition
	ExitInterrupted = 130 // SIGINT
	ExitTerminated  = 143 // SIGTERM
)

// Error is a user-facing error.
type Error struct {
	Code int    // exit code
	Msg  string // one sentence, in the user's terms
	Run  string // the command that fixes it, if there is one
	Err  error  // underlying cause, printed underneath Msg

	// Report marks a failure that is not the user's mistake and that they
	// cannot fix with paddock: they are asked to report it.
	Report bool
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}
	return e.Msg
}

func (e *Error) Unwrap() error { return e.Err }

// Exit is an exit code to pass on from a program paddock ran for the user, such
// as a shell. It is not a failure of paddock's, so nothing is printed for it.
type Exit int

func (e Exit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func newError(code int, cause error, run, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...), Run: run, Err: cause}
}

// Runtime reports a failure while doing the work (exit 1).
func Runtime(cause error, run, format string, args ...any) error {
	return newError(ExitRuntime, cause, run, format, args...)
}

// Unexpected reports a failure that should not happen (exit 1) and asks the
// user to report it.
func Unexpected(cause error, format string, args ...any) error {
	e := newError(ExitRuntime, cause, "", format, args...)
	e.Report = true
	return e
}

// Usage reports invalid usage or flag values (exit 2).
func Usage(cause error, run, format string, args ...any) error {
	return newError(ExitUsage, cause, run, format, args...)
}

// Permission reports missing permission to do something (exit 3).
func Permission(cause error, run, format string, args ...any) error {
	return newError(ExitAuth, cause, run, format, args...)
}

// NotFound reports a missing resource (exit 4).
func NotFound(cause error, run, format string, args ...any) error {
	return newError(ExitNotFound, cause, run, format, args...)
}

// Conflict reports a conflict or failed precondition (exit 5).
func Conflict(cause error, run, format string, args ...any) error {
	return newError(ExitConflict, cause, run, format, args...)
}

// ExitCode returns the exit code for err: 0 for nil, the code of an [*Error] or
// [Exit], and 1 for anything else.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	var exit Exit
	if errors.As(err, &exit) {
		return int(exit)
	}
	return ExitRuntime
}

// Print writes err to w: what failed first, then the cause, then the fix. It
// writes nothing for an [Exit].
func Print(w io.Writer, err error) {
	var exit Exit
	if errors.As(err, &exit) {
		return
	}
	errorLabel := term.Paint(w, lipgloss.NewStyle().Foreground(lipgloss.Red), "Error:")
	var e *Error
	if !errors.As(err, &e) {
		_, _ = fmt.Fprintf(w, "%s %s\n", errorLabel, err)
		return
	}
	_, _ = fmt.Fprintf(w, "%s %s\n", errorLabel, e.Msg)
	if e.Err != nil {
		for _, line := range strings.Split(strings.TrimSpace(e.Err.Error()), "\n") {
			_, _ = fmt.Fprintf(w, "  %s\n", term.Paint(w, lipgloss.NewStyle().Faint(true), line))
		}
	}
	if e.Run != "" {
		label := term.Paint(w, lipgloss.NewStyle().Foreground(lipgloss.Green), "Run:")
		_, _ = fmt.Fprintf(w, "%s %s\n", label, term.Paint(w, lipgloss.NewStyle().Bold(true), e.Run))
	}
	if e.Report {
		r := newReport()
		_, _ = fmt.Fprintf(w, "This is unexpected. Please report it, with this output: %s\n", r.URL)
		_, _ = fmt.Fprintf(w, "  version: %s (%s)\n  command: %s\n", r.Version, r.Platform, r.Command)
	}
}

// codeNames are the stable machine names for exit codes in JSON errors.
var codeNames = map[int]string{
	ExitRuntime:     "RUNTIME",
	ExitUsage:       "USAGE",
	ExitAuth:        "AUTH",
	ExitNotFound:    "NOT_FOUND",
	ExitConflict:    "CONFLICT",
	ExitInterrupted: "INTERRUPTED",
	ExitTerminated:  "TERMINATED",
}

// jsonError is the machine form of an error. Package output has the rule for
// changing its keys.
type jsonError struct {
	Code     string `json:"code"`
	ExitCode int    `json:"exit_code"`
	Message  string `json:"message"`
	Detail   string `json:"detail,omitempty"`
	Run      string `json:"run,omitempty"`
	// Retryable reports whether running the same command again may work. It is
	// only true for interrupts: paddock cannot tell for other failures.
	Retryable bool    `json:"retryable"`
	Report    *report `json:"report,omitempty"`
}

// PrintJSON writes err to w as one JSON object: {"error":{...}}. It is the
// machine form of [Print], for commands run with --json. It writes nothing for
// an [Exit].
func PrintJSON(w io.Writer, err error) {
	var exit Exit
	if errors.As(err, &exit) {
		return
	}
	code := ExitCode(err)
	je := jsonError{
		Code:      codeNames[code],
		ExitCode:  code,
		Message:   err.Error(),
		Retryable: code == ExitInterrupted || code == ExitTerminated,
	}
	var e *Error
	if errors.As(err, &e) {
		je.Message, je.Run = e.Msg, e.Run
		if e.Err != nil {
			je.Detail = strings.TrimSpace(e.Err.Error())
		}
		if e.Report {
			je.Report = newReport()
		}
	}
	// Encoding cannot fail: jsonError holds only strings, numbers and booleans.
	data, _ := json.Marshal(map[string]jsonError{"error": je})
	_, _ = fmt.Fprintf(w, "%s\n", data)
}
