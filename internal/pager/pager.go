// Package pager shows long text one screen at a time.
package pager

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// grace is how long less has to exit by itself when paddock is interrupted. It
// gets Ctrl-C from the terminal too, and puts the terminal back in order.
const grace = 500 * time.Millisecond

// Available reports whether there is a less for [Show] to use.
func Available() bool {
	_, err := exec.LookPath("less")
	return err == nil
}

// Show runs write, and shows what it writes in less if there is one, or else
// writes it to stdout. It returns once the user is done. That may be before write
// is, which is not an error.
func Show(ctx context.Context, stdout, stderr io.Writer, write func(w io.Writer) error) error {
	less, err := exec.LookPath("less")
	if err != nil {
		return write(stdout)
	}
	// -R shows colors, but no other escape sequences. -K exits on Ctrl-C.
	cmd := exec.CommandContext(ctx, less, "-R", "-K")
	cmd.Env = environ()
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Cancel = func() error {
		time.Sleep(grace)
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	w := &pipe{w: in}
	writeErr := write(w)
	_ = in.Close()
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case w.closed:
		return nil // so write failed too, if it noticed
	case writeErr != nil:
		return writeErr
	}
	return waitErr
}

// environ returns the environment for less: without the user's options, and
// without what would let it run other programs or write files.
func environ() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "LESS") && !strings.HasPrefix(kv, "LESSCHARSET=")
	})
	return append(env, "LESSSECURE=1")
}

// pipe notes whether the other end was closed.
type pipe struct {
	w      io.Writer
	closed bool
}

func (p *pipe) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if errors.Is(err, syscall.EPIPE) || errors.Is(err, os.ErrClosed) {
		p.closed = true
	}
	return n, err
}
