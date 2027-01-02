// Package transfer holds what the project commands share: finding the
// repository and branch to send, keeping the record of what was sent, and
// sending it.
//
// Code only ever leaves the host as a bundle of one branch. The record is a set
// of refs in the host's repository, under refs/paddock/: there is no git remote,
// so no other git command or tool can contact the VM.
package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/suggest"
)

// Source is a branch to send.
type Source struct {
	Repo   git.Repo
	Branch string
	Commit string // the branch's tip
}

// OpenRepo finds the repository that holds path. verb is the command that is
// asking. The errors are user-facing.
func OpenRepo(ctx context.Context, verb, path string) (git.Repo, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return git.Repo{}, clierr.NotFound(nil, "", "no directory %q; %s takes the path of a git repository on the host, not the name of a project", path, verb)
	case errors.Is(err, os.ErrPermission):
		return git.Repo{}, clierr.Permission(err, "", "no permission to read %q", path)
	case err != nil:
		return git.Repo{}, clierr.Runtime(err, "", "could not read %q", path)
	case !info.IsDir():
		return git.Repo{}, clierr.Usage(nil, "", "%q is not a directory; %s takes the path of a git repository", path, verb)
	}
	if err := preflight.Git(ctx, git.Client{}); err != nil {
		return git.Repo{}, err
	}

	repo, err := git.Client{}.Open(ctx, path)
	if errors.Is(err, git.ErrNotRepo) {
		return git.Repo{}, clierr.Conflict(nil, "", "%s is not in a git repository; paddock only supports projects that git manages", describe(path))
	}
	if err != nil {
		return git.Repo{}, clierr.Runtime(err, "", "could not open the git repository at %s", describe(path))
	}
	shallow, err := repo.Shallow(ctx)
	if err != nil {
		return git.Repo{}, clierr.Unexpected(err, "could not read the git repository")
	}
	if shallow {
		return git.Repo{}, clierr.Conflict(nil, "git fetch --unshallow", "the repository is a shallow clone, which cannot be sent; fetch the rest of its history first")
	}

	return repo, nil
}

// Open finds the repository that holds path, and the branch to send from it: the
// one that is checked out if branch is "". verb is the command that is asking.
// The errors are user-facing.
func Open(ctx context.Context, verb, instance, path, branch string) (Source, error) {
	repo, err := OpenRepo(ctx, verb, path)
	if err != nil {
		return Source{}, err
	}
	current := branch == ""
	if current {
		branch, err = repo.CurrentBranch(ctx)
		if errors.Is(err, git.ErrDetached) {
			return Source{}, clierr.Usage(nil, suggest.Project(verb, instance, append(suggest.PathArgs(path), "--branch", "<name>")...),
				"no branch is checked out; name the one to send with --branch")
		}
		if err != nil {
			return Source{}, clierr.Unexpected(err, "could not read the current branch")
		}
	}
	commit, ok, err := repo.BranchCommit(ctx, branch)
	switch {
	case errors.Is(err, git.ErrBranchName):
		return Source{}, clierr.Usage(nil, "", "%q is not a valid branch name", branch)
	case err != nil:
		return Source{}, clierr.Unexpected(err, "could not read branch %q", branch)
	case !ok && current:
		return Source{}, clierr.Conflict(nil, "", "branch %q has no commits yet; paddock only sends what is committed", branch)
	case !ok:
		return Source{}, clierr.NotFound(nil, "git branch --list", "no local branch named %q", branch)
	}
	return Source{Repo: repo, Branch: branch, Commit: commit}, nil
}

func describe(path string) string {
	if path == "." {
		return "the current directory"
	}
	return fmt.Sprintf("%q", path)
}

// Warn prints what is in the working tree but will not be sent. It is only
// advice, so it says nothing of what it cannot find out.
func (s Source) Warn(ctx context.Context, stderr io.Writer) {
	if dirty, err := s.Repo.Dirty(ctx); err == nil && dirty {
		output.Warning(stderr, "uncommitted changes are not sent; commit them first if the instance needs them")
	}
	if has, err := s.Repo.HasSubmodules(ctx, s.Commit); err == nil && has {
		output.Warning(stderr, "submodules are not sent; their folders will be empty in the instance")
	}
}

// Folder returns the name of the folder that src's repository is in.
func (s Source) Folder() string { return filepath.Base(s.Repo.Root) }
