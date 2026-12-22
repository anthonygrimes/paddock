// Package quarantine brings work out of a VM for review without letting any of
// it near the user's repository.
//
// The new commits are put in a temporary bare repository. Its files are never
// checked out, and none of the user's git settings or hooks apply in it. Only
// [Work.Accept] lets commits into the user's repository, as a branch of their
// own.
package quarantine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/transfer"
)

// Options tell [Open] what to bring out of which VM.
type Options struct {
	Verb     string // the command that is asking
	Instance string
	Path     string    // a directory in the project's repository
	Branch   string    // the branch in the VM, or "" for the one checked out there
	Progress io.Writer // where to say what is happening
}

const (
	tipRef    = "refs/paddock/tip"
	knownRefs = "refs/paddock/known/"
)

// Work is what a branch in a VM has that the host did not send or accept.
type Work struct {
	Project string
	Branch  string // its name in the VM
	Tip     string // its last commit
	Empty   bool   // whether there is nothing new, so nothing was fetched
	Commits int    // how many commits are new
	Base    string // the commit to compare Tip with, or "" if they share no history

	// Uncommitted is the number of files in the VM with uncommitted changes, which
	// are not part of the work, or -1 if the VM could not tell.
	Uncommitted int

	opts      Options
	user      git.Repo // the user's
	repo      git.Repo // the temporary one; it can also read the user's objects
	known     []string
	dir       string // holds repo
	emptyTree string
}

// Open fetches the work in a branch into quarantine. The errors are
// user-facing. [Work.Close] must be called on the Work.
func Open(ctx context.Context, client lima.Client, opts Options) (*Work, error) {
	w := &Work{opts: opts}
	if err := w.open(ctx, client); err != nil {
		if closeErr := w.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return nil, err
	}
	return w, nil
}

// Close deletes the quarantine.
func (w *Work) Close() error {
	if w.dir == "" {
		return nil
	}
	if err := os.RemoveAll(w.dir); err != nil {
		return clierr.Runtime(err, "", "could not delete the temporary folder %q; delete it yourself", w.dir)
	}
	w.dir = ""
	return nil
}

func (w *Work) open(ctx context.Context, client lima.Client) error {
	var err error
	if w.user, err = transfer.OpenRepo(ctx, w.opts.Verb, w.opts.Path); err != nil {
		return err
	}
	record, state, err := transfer.FindProject(ctx, client, w.user, w.opts.Instance, w.opts.Path, "")
	if err != nil {
		return err
	}
	w.Project, w.known = record.Project, record.Known
	w.Uncommitted = -1
	if state.UnsavedKnown {
		w.Uncommitted = state.UnsavedChanges
	}
	return w.fetch(ctx, client)
}

// fetch gets the commits from the VM. Nothing that the VM says is trusted: what
// counts is what git finds in the bundle.
func (w *Work) fetch(ctx context.Context, client lima.Client) error {
	if w.opts.Branch != "" {
		if err := w.checkBranch(ctx, w.opts.Branch); err != nil {
			return clierr.Usage(nil, "", "%q is not a valid branch name", w.opts.Branch)
		}
	}
	var err error
	if w.dir, err = os.MkdirTemp("", "paddock-review-"); err != nil {
		return clierr.Runtime(err, "", "could not create a temporary folder")
	}
	if w.repo, err = w.user.NewIsolated(ctx, filepath.Join(w.dir, "repo")); err != nil {
		return clierr.Unexpected(err, "could not create a temporary repository")
	}
	bundle := filepath.Join(w.dir, "bundle")
	f, err := os.OpenFile(bundle, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return clierr.Runtime(err, "", "could not create a temporary file")
	}
	style.Action(w.opts.Progress, "Fetching new commits of project %q from instance %q...", w.Project, w.opts.Instance)
	answer, err := client.ReviewProject(ctx, w.opts.Instance, w.Project, w.opts.Branch, w.known, f)
	err = errors.Join(err, f.Close())
	switch {
	case errors.Is(err, lima.ErrDetached):
		return clierr.Usage(nil, w.command(w.opts.Verb, "--branch", "<name>"), "no branch is checked out in project %q in instance %q; name one with --branch", w.Project, w.opts.Instance)
	case errors.Is(err, lima.ErrNoBranch):
		return clierr.NotFound(nil, "", "project %q in instance %q has no commits on a branch named %q", w.Project, w.opts.Instance, answer.Branch)
	case errors.Is(err, lima.ErrTooLarge):
		return clierr.Conflict(nil, "", "the new commits in instance %q are over 2 GB, which is more than paddock accepts", w.opts.Instance)
	case err != nil:
		return clierr.Unexpected(err, "could not read the new commits of project %q in instance %q", w.Project, w.opts.Instance)
	}
	if w.opts.Branch != "" && answer.Branch != w.opts.Branch {
		return clierr.Conflict(nil, "", "instance %q sent branch %q instead of %q", w.opts.Instance, answer.Branch, w.opts.Branch)
	}
	if err := w.checkBranch(ctx, answer.Branch); err != nil {
		return clierr.Conflict(nil, suggest.Instance("connect", w.opts.Instance), "the branch in instance %q has a name that is not safe to use here, %q; rename it there", w.opts.Instance, answer.Branch)
	}
	w.Branch = answer.Branch
	if answer.Tip != "" {
		w.Tip, w.Empty = answer.Tip, true
		return nil
	}

	var refs []git.Ref
	for i, commit := range w.known {
		refs = append(refs, git.Ref{Name: fmt.Sprintf("%s%d", knownRefs, i), Object: commit})
	}
	if err := w.repo.UpdateRefs(ctx, refs, nil); err != nil {
		return clierr.Unexpected(err, "could not prepare a temporary repository")
	}
	if err := w.repo.FetchBundle(ctx, bundle, "refs/heads/"+w.Branch, tipRef); err != nil {
		// What git says may quote what is in the bundle.
		return clierr.Conflict(errors.New(escape.Text(err.Error())), "", "what instance %q sent did not pass git's checks, so it was discarded", w.opts.Instance)
	}
	if err := os.Remove(bundle); err != nil {
		return clierr.Runtime(err, "", "could not delete a temporary file")
	}
	return w.measure(ctx)
}

// measure finds out what was fetched.
func (w *Work) measure(ctx context.Context) error {
	unreadable := func(err error) error {
		return clierr.Unexpected(err, "could not read the commits that instance %q sent", w.opts.Instance)
	}
	tip, ok, err := w.repo.Commit(ctx, tipRef)
	if err != nil {
		return unreadable(err)
	}
	if !ok {
		return clierr.Conflict(nil, "", "instance %q sent a branch that is not a commit, so it was discarded", w.opts.Instance)
	}
	w.Tip = tip
	if w.Commits, err = w.repo.Count(ctx, w.Tip, w.known); err != nil {
		return unreadable(err)
	}
	if w.Commits == 0 {
		w.Empty = true
		return nil
	}
	if w.emptyTree, err = w.repo.EmptyTree(ctx); err != nil {
		return unreadable(err)
	}
	// If there are several bases this takes one of them. That may show changes that
	// are already known, but never leaves out a new one.
	if w.Base, _, err = w.repo.MergeBase(ctx, w.Tip, w.known); err != nil {
		return unreadable(err)
	}
	return nil
}

// checkBranch returns an error unless name can be a branch's name and can be
// printed as it is, as part of a command to copy.
func (w *Work) checkBranch(ctx context.Context, name string) error {
	if escape.Line(name) != name {
		return git.ErrBranchName
	}
	_, _, err := w.user.BranchCommit(ctx, name)
	return err
}

// command returns a command to suggest that acts on the same repository.
func (w *Work) command(verb string, args ...string) string {
	return suggest.Project(verb, w.opts.Instance, append(suggest.PathArgs(w.opts.Path), args...)...)
}

// ReviewCommand returns the command that reviews the work.
func (w *Work) ReviewCommand() string { return w.command("review", "--branch", w.Branch) }

// PullCommand returns the command that accepts and pulls exactly this work.
func (w *Work) PullCommand() string {
	return w.command("pull", "--branch", w.Branch, "--commit", w.Tip)
}

// MergeCommand returns the command that merges the work once it is accepted. If
// files may be run as hooks, that would run them, so it turns hooks off.
func (w *Work) MergeCommand(files []review.File) string {
	words := []string{"git"}
	if w.opts.Path != "." {
		words = append(words, "-C", suggest.Quote(w.opts.Path))
	}
	if review.HasHook(files) {
		words = append(words, "-c", "core.hooksPath=/dev/null")
	}
	return strings.Join(append(words, "merge", suggest.Quote(w.Target())), " ")
}

// Output returns the work's project in the form paddock prints.
func (w *Work) Output() output.Project {
	return output.NewProject(w.opts.Instance, w.Project, w.Branch, w.Tip)
}

func (w *Work) from() string {
	if w.Base == "" {
		return w.emptyTree
	}
	return w.Base
}

// Files returns the files that the work changes, as [review.Inspect] does.
func (w *Work) Files(ctx context.Context) ([]review.File, error) {
	if w.Empty {
		return nil, nil
	}
	hooks, _, err := w.user.HooksDir(ctx)
	if err != nil {
		return nil, clierr.Unexpected(err, "could not find the repository's hooks")
	}
	files, err := review.Inspect(ctx, w.repo, w.emptyTree, w.from(), w.Tip, hooks)
	if err != nil {
		return nil, clierr.Unexpected(err, "could not read what the new commits change")
	}
	return files, nil
}

// Log returns the first limit new commits, newest first, or all if limit is
// negative. Their text is not escaped.
func (w *Work) Log(ctx context.Context, limit int) ([]git.CommitInfo, error) {
	if w.Empty {
		return nil, nil
	}
	commits, err := w.repo.Commits(ctx, w.Tip, w.known, limit)
	if err != nil {
		return nil, clierr.Unexpected(err, "could not read the new commits")
	}
	return commits, nil
}

// Patch writes the changes to file, or to all files if it is nil, to out. The
// text is not escaped.
func (w *Work) Patch(ctx context.Context, file *review.File, out io.Writer) error {
	if w.Empty {
		return nil
	}
	var paths []string
	if file != nil {
		paths = file.Paths()
	}
	return w.repo.Patch(ctx, w.emptyTree, w.from(), w.Tip, paths, out)
}
