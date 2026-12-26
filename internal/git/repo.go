package git

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// CurrentBranch returns the branch that is checked out, or [ErrDetached]. The
// branch may not have any commits yet.
func (r Repo) CurrentBranch(ctx context.Context) (string, error) {
	// Not --short, which writes "heads/v1" if there is also a tag called v1.
	ref, err := r.run(ctx, "symbolic-ref", "--quiet", "HEAD")
	if exitedWith(err, 1) {
		return "", ErrDetached
	}
	return strings.TrimPrefix(ref, "refs/heads/"), err
}

// Branches returns the names of the local branches.
func (r Repo) Branches(ctx context.Context) ([]string, error) {
	refs, err := r.Refs(ctx, "refs/heads/")
	var names []string
	for _, ref := range refs {
		names = append(names, strings.TrimPrefix(ref.Name, "refs/heads/"))
	}
	return names, err
}

// CheckBranchName returns [ErrBranchName] if there cannot be a branch called name.
func CheckBranchName(ctx context.Context, name string) error {
	_, err := run(ctx, "", "check-ref-format", "refs/heads/"+name)
	if exitedWith(err, 1) || strings.HasPrefix(name, "-") {
		return ErrBranchName
	}
	return err
}

// BranchCommit returns the commit at the tip of a local branch. ok is false if
// there is no such branch or it has no commits. The error is ErrBranchName if
// there cannot be one.
func (r Repo) BranchCommit(ctx context.Context, branch string) (commit string, ok bool, err error) {
	if err := CheckBranchName(ctx, branch); err != nil {
		return "", false, err
	}
	commit, err = r.run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}")
	if exitedWith(err, 1) {
		return "", false, nil
	}
	return commit, err == nil, err
}

// Shallow reports whether the repository lacks some of its history.
func (r Repo) Shallow(ctx context.Context) (bool, error) {
	out, err := r.run(ctx, "rev-parse", "--is-shallow-repository")
	return out == "true", err
}

// Dirty reports whether the working tree has changes that are not committed,
// including new files that are not ignored.
func (r Repo) Dirty(ctx context.Context) (bool, error) {
	out, err := r.run(ctx, "status", "--porcelain", "--ignore-submodules")
	return out != "", err
}

// HasSubmodules reports whether commit declares submodules.
func (r Repo) HasSubmodules(ctx context.Context, commit string) (bool, error) {
	out, err := r.run(ctx, "ls-tree", "--name-only", commit, "--", ".gitmodules")
	return out != "", err
}

// IsAncestor reports whether commit is in descendant's history. It is not if
// the repository does not have it.
func (r Repo) IsAncestor(ctx context.Context, commit, descendant string) (bool, error) {
	if _, err := r.run(ctx, "cat-file", "-e", commit+"^{commit}"); err != nil {
		return false, ctx.Err()
	}
	_, err := r.run(ctx, "merge-base", "--is-ancestor", commit, descendant)
	if exitedWith(err, 1) {
		return false, nil
	}
	return err == nil, err
}

// Count returns the number of commits in commit's history that are not in the
// history of except.
func (r Repo) Count(ctx context.Context, commit string, except []string) (int, error) {
	out, err := r.run(ctx, slices.Concat([]string{"rev-list", "--count"}, revisions(commit, except))...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// revisions are the arguments for the commits in commit's history that are not in
// the history of except.
func revisions(commit string, except []string) []string {
	args := []string{commit}
	for _, e := range except {
		args = append(args, "^"+e)
	}
	return append(args, "--")
}

// Bundle writes a bundle of a local branch to w: its commits and its name, and
// nothing else from the repository.
func (r Repo) Bundle(ctx context.Context, branch string, w io.Writer) error {
	return r.start(ctx, nil, w, "bundle", "create", "--quiet", "-", "refs/heads/"+branch)
}

// Ref is a git ref and the object it points at.
type Ref struct{ Name, Object string }

// Refs returns the refs whose names start with prefix, which must end with "/".
func (r Repo) Refs(ctx context.Context, prefix string) ([]Ref, error) {
	out, err := r.run(ctx, "for-each-ref", "--format=%(objectname) %(refname)", prefix)
	if err != nil || out == "" {
		return nil, err
	}
	var refs []Ref
	for line := range strings.SplitSeq(out, "\n") {
		object, name, _ := strings.Cut(line, " ")
		refs = append(refs, Ref{Name: name, Object: object})
	}
	return refs, nil
}

// UpdateRefs points the refs in set at their objects and deletes the ones called
// remove: all of them, or none if that fails. It runs no hooks.
func (r Repo) UpdateRefs(ctx context.Context, set []Ref, remove []string) error {
	var b strings.Builder
	for _, ref := range set {
		fmt.Fprintf(&b, "update %s %s\n", ref.Name, ref.Object)
	}
	for _, name := range remove {
		fmt.Fprintf(&b, "delete %s\n", name)
	}
	if b.Len() == 0 {
		return nil
	}
	return r.start(ctx, strings.NewReader(b.String()), io.Discard, "-c", "core.hooksPath=/dev/null", "update-ref", "--stdin")
}

// Commit returns the commit that rev names. ok is false if there is none.
func (r Repo) Commit(ctx context.Context, rev string) (commit string, ok bool, err error) {
	commit, err = r.run(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if exitedWith(err, 1) {
		return "", false, nil
	}
	return commit, err == nil, err
}

// MergeBase returns a best common ancestor of commit and of a merge of all of
// others. ok is false if they have none.
func (r Repo) MergeBase(ctx context.Context, commit string, others []string) (base string, ok bool, err error) {
	if len(others) == 0 {
		return "", false, nil
	}
	base, err = r.run(ctx, append([]string{"merge-base", commit}, others...)...)
	if exitedWith(err, 1) {
		return "", false, nil
	}
	return base, err == nil, err
}

// CheckedOut reports whether a local branch is checked out in any working tree
// of the repository, and where.
func (r Repo) CheckedOut(ctx context.Context, branch string) (path string, ok bool, err error) {
	out, err := r.run(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", false, err
	}
	for field := range strings.SplitSeq(out, "\x00") {
		if p, ok := strings.CutPrefix(field, "worktree "); ok {
			path = p
		} else if field == "branch refs/heads/"+branch {
			return path, true, nil
		}
	}
	return "", false, nil
}

// HooksDir returns the folder that git takes the repository's hooks from,
// relative to the top of the working tree. ok is false if it is not in there, as
// is usual.
func (r Repo) HooksDir(ctx context.Context) (dir string, ok bool, err error) {
	path, err := r.run(ctx, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
	if err != nil {
		return "", false, err
	}
	rel, err := filepath.Rel(r.Root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == ".git" || strings.HasPrefix(rel, ".git/") {
		return "", false, nil
	}
	return filepath.ToSlash(rel), true, nil
}

// CommitInfo describes a commit. Its text is not escaped.
type CommitInfo struct{ Hash, Author, Subject string }

// Commits returns the commits in commit's history that are not in the history of
// except, newest first: the first limit of them, or all if limit is negative.
func (r Repo) Commits(ctx context.Context, commit string, except []string, limit int) ([]CommitInfo, error) {
	args := []string{"log", "-z", "--no-show-signature", "--no-color", "--no-decorate", "--format=%H%x00%an%x00%s", "--max-count=" + strconv.Itoa(limit)}
	out, err := r.run(ctx, append(args, revisions(commit, except)...)...)
	if err != nil || out == "" {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	if len(fields)%3 != 0 {
		return nil, fmt.Errorf("git log printed %d fields, which is not a multiple of 3", len(fields))
	}
	var commits []CommitInfo
	for f := range slices.Chunk(fields, 3) {
		commits = append(commits, CommitInfo{Hash: f[0], Author: f[1], Subject: f[2]})
	}
	return commits, nil
}
