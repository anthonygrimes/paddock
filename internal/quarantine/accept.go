package quarantine

import (
	"context"
	"strings"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/transfer"
)

// The outcomes of [Work.Accept].
const (
	Accepted = "accepted"
	UpToDate = "up_to_date" // the user's repository already had the work
)

// Acceptance is what [Work.Accept] did, or would do.
type Acceptance struct {
	Outcome string
	Before  string // the commit that the branch was at, or "" if it is new
}

// Target returns the branch that the work becomes in the user's repository.
func (w *Work) Target() string { return "paddock/" + w.Branch }

// Accept makes the work a branch in the user's repository, called
// [Work.Target], or moves that branch forward. It changes no files, and never
// loses commits. With preview it only makes the checks. The errors are
// user-facing.
func (w *Work) Accept(ctx context.Context, preview bool) (Acceptance, error) {
	target := w.Target()
	accepted := transfer.AcceptedRef(w.opts.Instance, w.Project, w.Branch)
	unreadable := func(err error) error {
		return clierr.Unexpected(err, "could not read the repository's branches")
	}

	from, ref := w.repo, tipRef
	if w.Empty {
		// It may be that only the branch is missing, for work accepted before.
		commit, ok, err := w.user.Commit(ctx, accepted)
		if err != nil {
			return Acceptance{}, unreadable(err)
		}
		if !ok || commit != w.Tip {
			return Acceptance{Outcome: UpToDate}, nil
		}
		from, ref = w.user, accepted
	}
	current, exists, err := w.user.BranchCommit(ctx, target)
	if err != nil {
		return Acceptance{}, unreadable(err)
	}
	record := func() error {
		if preview {
			return nil
		}
		if err := w.user.UpdateRefs(ctx, []git.Ref{{Name: accepted, Object: w.Tip}}, nil); err != nil {
			return clierr.Runtime(err, w.PullCommand(), "accepted the work as branch %q, but could not record that", target)
		}
		return nil
	}
	if exists {
		has, err := w.user.IsAncestor(ctx, w.Tip, current)
		if err != nil {
			return Acceptance{}, unreadable(err)
		}
		if has {
			return Acceptance{Outcome: UpToDate, Before: current}, record()
		}
	}
	if err := w.checkTarget(ctx, from, target, current); err != nil {
		return Acceptance{}, err
	}
	if !preview {
		if err := w.user.FetchBranch(ctx, from, ref, target); err != nil {
			return Acceptance{}, clierr.Runtime(err, "", "could not create or update branch %q; nothing was accepted", target)
		}
	}
	return Acceptance{Outcome: Accepted, Before: current}, record()
}

// checkTarget returns a user-facing error if the branch called target, which is at
// current unless that is "", cannot become the work.
func (w *Work) checkTarget(ctx context.Context, from git.Repo, target, current string) error {
	unreadable := func(err error) error {
		return clierr.Unexpected(err, "could not read the repository's branches")
	}
	rename := func(branch string) string {
		words := []string{"git"}
		if w.opts.Path != "." {
			words = append(words, "-C", suggest.Quote(w.opts.Path))
		}
		return strings.Join(append(words, "branch", "-m", suggest.Quote(branch), "<name>"), " ")
	}
	if current != "" {
		forward, err := from.IsAncestor(ctx, current, w.Tip)
		if err != nil {
			return unreadable(err)
		}
		if !forward {
			return clierr.Conflict(nil, rename(target), "branch %q has commits that the work in instance %q does not; rename or delete it, then accept again", target, w.opts.Instance)
		}
		path, ok, err := w.user.CheckedOut(ctx, target)
		if err != nil {
			return unreadable(err)
		}
		if ok {
			return clierr.Conflict(nil, "", "branch %q is checked out in %q, and accepting does not change files; switch to another branch there first", target, path)
		}
		return nil
	}

	// Git cannot have both a branch called a and one called a/b.
	for i := range len(target) {
		if target[i] != '/' {
			continue
		}
		_, ok, err := w.user.BranchCommit(ctx, target[:i])
		if err != nil {
			return unreadable(err)
		}
		if ok {
			return clierr.Conflict(nil, rename(target[:i]), "git cannot create branch %q while there is one named %q; rename that first", target, target[:i])
		}
	}
	refs, err := w.user.Refs(ctx, "refs/heads/"+target+"/")
	if err != nil {
		return unreadable(err)
	}
	if len(refs) > 0 {
		other := strings.TrimPrefix(refs[0].Name, "refs/heads/")
		return clierr.Conflict(nil, rename(other), "git cannot create branch %q while there is one named %q; rename that first", target, other)
	}
	return nil
}
