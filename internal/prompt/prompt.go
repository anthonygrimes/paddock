// Package prompt asks the user to confirm what cannot be undone.
package prompt

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/term"
)

// Interactive reports whether there is someone to ask: both stdin and stderr
// are terminals according to isTerminal.
func Interactive(isTerminal func(stream any) bool, stdin io.Reader, stderr io.Writer) bool {
	return isTerminal(stdin) && isTerminal(stderr)
}

// Require returns nil only if ask reports a yes. It returns refused without asking
// if there is nobody to ask, and cancelled if the answer is no.
func Require(canAsk bool, refused, cancelled error, ask func() (bool, error)) error {
	if !canAsk {
		return refused
	}
	ok, err := ask()
	if err != nil {
		return err
	}
	if !ok {
		return cancelled
	}
	return nil
}

// ConfirmName asks on stderr for name to be typed, and reports whether the
// answer read from stdin is exactly that, give or take surrounding spaces. It is
// for what is too costly to lose to a reflexive "y".
//
// If ctx is cancelled it returns the cause straight away, and abandons the read,
// which cannot be cancelled.
func ConfirmName(ctx context.Context, stdin io.Reader, stderr io.Writer, name string) (bool, error) {
	answer, err := ask(ctx, stdin, stderr, term.Paint(stderr, lipgloss.NewStyle().Bold(true), fmt.Sprintf("Type %q to confirm:", name))+" ")
	return err == nil && answer == name, err
}

// Confirm asks question on stderr, and reports whether the answer read from
// stdin is "y" or "yes". Anything else means no. It is for what cannot be
// undone but costs less than what [ConfirmName] is for.
//
// It treats a cancelled ctx as ConfirmName does.
func Confirm(ctx context.Context, stdin io.Reader, stderr io.Writer, question string) (bool, error) {
	return NewReader(stdin).Confirm(ctx, stderr, question)
}

func ask(ctx context.Context, stdin io.Reader, stderr io.Writer, text string) (string, error) {
	answer, _, err := NewReader(stdin).Ask(ctx, stderr, text)
	return answer, err
}

// Reader asks several questions in a row. Unlike separate calls of [Confirm],
// it keeps what was typed ahead.
type Reader struct{ stdin *bufio.Reader }

// NewReader returns a Reader of the answers in stdin.
func NewReader(stdin io.Reader) *Reader { return &Reader{stdin: bufio.NewReader(stdin)} }

// Confirm is [Confirm] for the next line of input. question may start with blank
// lines, but is otherwise one line.
func (r *Reader) Confirm(ctx context.Context, stderr io.Writer, question string) (bool, error) {
	text := strings.TrimLeft(question, "\n")
	blank := question[:len(question)-len(text)]
	text = term.Paint(stderr, lipgloss.NewStyle().Bold(true), text)
	choices := term.Paint(stderr, lipgloss.NewStyle().Faint(true), "[y/N]")
	answer, _, err := r.Ask(ctx, stderr, blank+text+" "+choices+" ")
	answer = strings.ToLower(answer)
	return err == nil && (answer == "y" || answer == "yes"), err
}

// Ask writes text to stderr and returns the next line, without the spaces
// around it. ok is false if the input ended before the end of the line.
//
// It treats a cancelled ctx as [ConfirmName] does, after which the Reader
// cannot be used any more.
func (r *Reader) Ask(ctx context.Context, stderr io.Writer, text string) (answer string, ok bool, err error) {
	_, _ = fmt.Fprint(stderr, text)

	lines := make(chan string, 1) // buffered, so an abandoned read can finish
	go func() {
		// A failed read leaves line without the full answer, which means no.
		line, _ := r.stdin.ReadString('\n')
		lines <- line
	}()

	select {
	case <-ctx.Done():
		_, _ = fmt.Fprintln(stderr) // end the prompt line
		return "", false, context.Cause(ctx)
	case line := <-lines:
		ok = strings.HasSuffix(line, "\n")
		if !ok {
			_, _ = fmt.Fprintln(stderr) // end the prompt line
		}
		return strings.TrimSpace(line), ok, nil
	}
}
