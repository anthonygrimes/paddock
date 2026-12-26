package lima

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
)

var (
	//go:embed scripts/review.sh
	reviewScript string
	//go:embed scripts/branches.sh
	branchesScript string
)

// maxBundle is the most that paddock accepts from a VM at once, so that a VM cannot
// fill the host's disk.
const maxBundle = 2 << 30

var (
	// ErrNoBranch means that the project has no such branch, or that it has no
	// commits.
	ErrNoBranch = errors.New("no such branch")
	// ErrDetached means that no branch is checked out in the project.
	ErrDetached = errors.New("no branch is checked out")
	// ErrTooLarge means that a VM sent more than paddock accepts.
	ErrTooLarge = errors.New("the VM sent too much")
)

// Reviewed is a VM's answer to [Client.ReviewProject]. All of it is only what
// the VM says.
type Reviewed struct {
	Branch string
	// Tip is the branch's tip if there is nothing new in it, in which case there
	// is no bundle, and otherwise "".
	Tip string
}

// ReviewProject writes a bundle to w of the commits that branch of a project in
// the running instance called name has, and that are not in the history of the
// commits in known. If branch is "" it is the one that is checked out there. The
// error may be [ErrNoBranch], with which Branch is set too, [ErrDetached] or
// [ErrTooLarge].
func (c Client) ReviewProject(ctx context.Context, name, project, branch string, known []string, w io.Writer) (Reviewed, error) {
	f, _, err := c.guestBundle(ctx, name, w, reviewScript, append([]string{project, orNone(branch)}, known...)...)
	if err != nil {
		return Reviewed{}, err
	}
	switch {
	case len(f) == 2 && f[0] == "bundle":
		return Reviewed{Branch: f[1]}, nil
	case len(f) == 3 && f[0] == "empty" && git.IsHash(f[2]):
		return Reviewed{Branch: f[1], Tip: f[2]}, nil
	case len(f) == 2 && f[0] == "missing":
		return Reviewed{Branch: f[1]}, ErrNoBranch
	case len(f) == 1 && f[0] == "detached":
		return Reviewed{}, ErrDetached
	}
	return Reviewed{}, errAnswer(f)
}

// guestBundle runs script in the instance called name. It returns the fields of
// its first answer and what it printed to stderr, escaped, and writes what follows
// the answer to w. The error may be [ErrTooLarge].
func (c Client) guestBundle(ctx context.Context, name string, w io.Writer, script string, args ...string) (fields []string, stderr string, err error) {
	out := &answerWriter{rest: w, max: maxBundle}
	var errOut limitedBuffer
	err = c.run(ctx, nil, out, &errOut, guestArgs(name, script, args...)...)
	stderr = strings.TrimSpace(escape.Text(errOut.String()))
	switch {
	case out.err != nil:
		return nil, "", out.err // the VM's command only failed because of it
	case err != nil:
		return nil, "", &CommandError{Output: stderr, Err: err}
	case out.fields == nil:
		return nil, "", errNoAnswer
	}
	return out.fields, stderr, nil
}

// answerWriter splits what a script prints into the first answer, whose fields
// it keeps, and everything after that line, which it passes on. A VM's shell
// profile may have printed something before it.
type answerWriter struct {
	rest   io.Writer
	max    int64 // the most to pass on
	head   []byte
	fields []string
	err    error
}

func (a *answerWriter) Write(p []byte) (int, error) {
	if a.err != nil {
		return 0, a.err
	}
	n := len(p)
	if a.fields == nil {
		a.head = append(a.head, p...)
		p = nil
		for a.fields == nil {
			line, after, ok := bytes.Cut(a.head, []byte("\n"))
			if !ok {
				break
			}
			if answer, ok := bytes.CutPrefix(line, []byte(answerPrefix)); ok {
				a.fields = append([]string{}, strings.Fields(string(answer))...)
				p = after
			}
			a.head = after
		}
		if a.fields == nil {
			if len(a.head) > maxGuestOutput {
				a.err = errNoAnswer
				return 0, a.err
			}
			return n, nil
		}
		a.head = nil
	}
	if a.max -= int64(len(p)); a.max < 0 {
		a.err = ErrTooLarge
		return 0, a.err
	}
	if len(p) > 0 {
		if _, err := a.rest.Write(p); err != nil {
			a.err = fmt.Errorf("could not save what the VM sent: %w", err)
			return 0, a.err
		}
	}
	return n, nil
}

// ProjectBranches returns the names of the branches of a project in the running
// instance called name. They are not escaped.
func (c Client) ProjectBranches(ctx context.Context, name, project string) ([]string, error) {
	stdout, _, err := c.guest(ctx, name, nil, branchesScript, project)
	if err != nil {
		return nil, err
	}
	if last, err := answer(stdout); err != nil {
		return nil, err
	} else if !slices.Equal(last, []string{"listed"}) {
		return nil, errAnswer(last)
	}
	var branches []string
	for line := range strings.SplitSeq(stdout, "\n") {
		if branch, ok := strings.CutPrefix(line, answerPrefix+"branch refs/heads/"); ok {
			branches = append(branches, branch)
		}
	}
	return branches, nil
}
