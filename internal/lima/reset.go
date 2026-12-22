package lima

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"strings"

	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
)

//go:embed scripts/reset.sh
var resetScript string

var (
	// ErrInUse means that another worktree in the VM has the branch checked out.
	ErrInUse = errors.New("another worktree has the branch checked out")
	// ErrChanged means that the project changed since it was looked at.
	ErrChanged = errors.New("the project changed in the meantime")
)

// ResetLoss is what [Client.ResetProject] would take away. Its text is escaped.
type ResetLoss struct {
	State    string   // identifies the project's state
	Commits  int      // commits that the host did not send
	Subjects []string // the first of them, as "<hash> <subject>"
	Changes  int      // files with uncommitted changes
	Files    []string // the first of them, as git status prints them
	Tip      string   // the branch's tip, or "" if there is no such branch
	Current  string   // the branch that is checked out, or "" if none is
}

// ResetLoss returns what [Client.ResetProject] would take away from the project
// called project in the running instance called name. The error may be
// [ErrInUse].
func (c Client) ResetLoss(ctx context.Context, name, project, branch, commit string) (ResetLoss, error) {
	stdout, _, err := c.guest(ctx, name, nil, resetScript, project, branch, commit, none, none)
	if err != nil {
		return ResetLoss{}, err
	}
	f, err := answer(stdout)
	if err != nil {
		return ResetLoss{}, err
	}
	if len(f) == 1 && f[0] == "in_use" {
		return ResetLoss{}, ErrInUse
	}
	if len(f) != 6 || f[0] != "state" || !git.IsHash(f[1]) || f[4] != none && !git.IsHash(f[4]) {
		return ResetLoss{}, errAnswer(f)
	}
	commits, err1 := parseCount(f[2])
	changes, err2 := parseCount(f[3])
	if err1 != nil || err2 != nil {
		return ResetLoss{}, errAnswer(f)
	}
	loss := ResetLoss{State: f[1], Commits: commits, Changes: changes}
	if f[4] != none {
		loss.Tip = f[4]
	}
	if f[5] != none {
		loss.Current = escape.Line(strings.TrimPrefix(f[5], "refs/heads/"))
	}
	for line := range strings.SplitSeq(stdout, "\n") {
		if s, ok := strings.CutPrefix(line, answerPrefix+"commit "); ok {
			loss.Subjects = append(loss.Subjects, escape.Line(s))
		} else if s, ok := strings.CutPrefix(line, answerPrefix+"change "); ok {
			loss.Files = append(loss.Files, escape.Line(s))
		}
	}
	return loss, nil
}

// ResetBackup returns the start of the names of the refs that
// [Client.ResetProject] keeps commits under, for the same id.
func ResetBackup(id string) string { return "refs/paddock/backup/" + id + "/" }

// ResetProject checks out branch at commit in the project called project in the
// running instance called name, from a bundle of it, and deletes changes that
// are not committed. state is the State that [Client.ResetLoss] returned.
//
// saved is whether commits were kept under [ResetBackup] for id. left is the
// number of files that still differ, such as ones that only the old files said to
// ignore. On [ErrInUse], [ErrChanged] and [ErrBranchMoved] nothing was changed.
func (c Client) ResetProject(ctx context.Context, name, project, branch, commit, id, state string, bundle io.Reader) (saved bool, left int, err error) {
	stdout, _, err := c.guest(ctx, name, bundle, resetScript, project, branch, commit, id, state)
	if err != nil {
		return false, 0, err
	}
	f, err := answer(stdout)
	if err != nil {
		return false, 0, err
	}
	switch strings.Join(f, " ") {
	case "in_use":
		return false, 0, ErrInUse
	case "changed":
		return false, 0, ErrChanged
	case "moved":
		return false, 0, ErrBranchMoved
	}
	if len(f) != 3 || f[0] != "reset" {
		return false, 0, errAnswer(f)
	}
	n, err := parseCount(f[2])
	if err != nil {
		return false, 0, errAnswer(f)
	}
	return f[1] == "1", n, nil
}
