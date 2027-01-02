package instance

import (
	"context"
	"errors"
	"io"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2/spinner"
	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/term"
)

// canSpin reports whether a spinner can be shown on stderr. It needs stdin too,
// where the terminal answers what the spinner asks it.
func canSpin(stdin io.Reader, stderr io.Writer) bool {
	return prompt.Interactive(term.IsTerminal, stdin, stderr)
}

// wait says what paddock is about to do, then runs action and returns its error.
// On a terminal, it shows a spinner until action ends. See [spin] for cancel.
func wait(cancel context.CancelCauseFunc, stdin io.Reader, stderr io.Writer, title string, action func() error) error {
	if !canSpin(stdin, stderr) {
		output.Action(stderr, "%s", title)
		return action()
	}
	err := spin(cancel, stdin, stderr, title, action)
	// Leave the same line behind as without a spinner.
	output.Action(stderr, "%s", title)
	return err
}

// spin runs action and returns its error, showing a spinner and title until it
// ends. Nothing else may be printed meanwhile, and the spinner leaves no trace.
//
// The spinner reads Ctrl+C as a key, so there is no signal: spin calls cancel
// instead, which must cancel what action is doing. It always waits for action.
func spin(cancel context.CancelCauseFunc, stdin io.Reader, stderr io.Writer, title string, action func() error) error {
	var (
		actionErr error
		ended     atomic.Bool
		done      = make(chan struct{})
	)
	// The spinner does not run action itself, as it may stop or fail before then.
	go func() {
		defer close(done)
		actionErr = action()
		ended.Store(true)
	}()

	err := spinner.New().Title(title).
		WithTheme(spinner.ThemeFunc(spinnerTheme)).
		WithInput(stdin).WithOutput(stderr).
		// Left to itself, the last frame stays on the screen.
		WithViewHook(func(v tea.View) tea.View {
			if ended.Load() {
				v.SetContent("")
			}
			return v
		}).
		Action(func() { <-done }).
		Run()
	if errors.Is(err, tea.ErrInterrupted) {
		cancel(&clierr.Error{Code: clierr.ExitInterrupted, Msg: "interrupted"})
	}
	// Any other error only means that there is no spinner to look at.
	<-done
	return actionErr
}

// spinnerTheme colors the spinner like the prefix of the line it stands in for.
func spinnerTheme(bool) *spinner.Styles {
	s := &spinner.Styles{Spinner: lipgloss.NewStyle(), Title: lipgloss.NewStyle()}
	if term.ColorAllowed() {
		s.Spinner = s.Spinner.Foreground(lipgloss.Blue)
	}
	return s
}
