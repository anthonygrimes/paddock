package quarantine

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/transfer"
)

// Import is a copy of a project's files, without its history, that is not in any
// folder of the user's yet.
type Import struct {
	Branch string        // the branch in the VM that they are from, or ""
	Files  []review.File // as review.Inspect returns them

	instance string
	project  string
	head     string // the last commit in the VM, which is not part of the copy, or ""
	format   string
	commit   string // has the files
	repo     git.Repo
	dir      string // holds repo
}

// OpenImport fetches the files of a project: those in the last commit of branch,
// or if that is "" the files as they are now, without ignored ones. The instance
// must be running. The errors are user-facing. [Import.Close] must be called on
// the Import.
func OpenImport(ctx context.Context, client lima.Client, instance, project, branch string) (*Import, error) {
	i := &Import{instance: instance, project: project}
	if err := i.open(ctx, client, branch); err != nil {
		return nil, errors.Join(err, i.Close())
	}
	return i, nil
}

// Close deletes the copy, but not what [Import.Write] wrote.
func (i *Import) Close() error {
	if i.dir == "" {
		return nil
	}
	return removeTemp(i.dir)
}

func removeTemp(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return clierr.Runtime(err, "", "could not delete the temporary folder %q; delete it yourself", dir)
	}
	return nil
}

func (i *Import) open(ctx context.Context, client lima.Client, branch string) error {
	var err error
	if i.dir, err = os.MkdirTemp("", "paddock-import-"); err != nil {
		return clierr.Runtime(err, "", "could not create a temporary folder")
	}
	bundle := filepath.Join(i.dir, "bundle")
	f, err := os.OpenFile(bundle, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return clierr.Runtime(err, "", "could not create a temporary file")
	}
	answer, err := client.ImportProject(ctx, i.instance, i.project, branch, f)
	err = errors.Join(err, f.Close())
	switch {
	case errors.Is(err, lima.ErrNoGit):
		return transfer.NoGit(i.instance)
	case errors.Is(err, lima.ErrNoProject):
		return clierr.NotFound(nil, suggest.Project("list", i.instance), "no project named %q in instance %q", i.project, i.instance)
	case errors.Is(err, lima.ErrNoBranch):
		return clierr.NotFound(nil, "", "project %q in instance %q has no commits on a branch named %q", i.project, i.instance, branch)
	case errors.Is(err, lima.ErrNoFiles):
		return clierr.Conflict(nil, "", "project %q in instance %q has no files to import, apart from any that git ignores", i.project, i.instance)
	case errors.Is(err, lima.ErrTooLarge):
		return clierr.Conflict(nil, suggest.Instance("connect", i.instance), "project %q in instance %q is over 2 GB, which is more than paddock accepts; list what need not be imported in its .gitignore", i.project, i.instance)
	case errors.Is(err, lima.ErrUnreadable):
		return clierr.Conflict(err, suggest.Instance("connect", i.instance), "could not read the files of project %q in instance %q", i.project, i.instance)
	case err != nil:
		return clierr.Unexpected(err, "could not read project %q in instance %q", i.project, i.instance)
	}
	if err := i.checkBranch(ctx, answer.Branch, branch); err != nil {
		return err
	}
	i.Branch, i.head, i.format = answer.Branch, answer.Head, answer.Format

	if i.repo, err = git.NewIsolated(ctx, filepath.Join(i.dir, "repo"), i.format); err != nil {
		return clierr.Unexpected(err, "could not create a temporary repository")
	}
	if err := i.repo.FetchBundle(ctx, bundle, lima.ImportRef, tipRef); err != nil {
		// What git says may quote what is in the bundle.
		return clierr.Conflict(errors.New(escape.Text(err.Error())), "", "what instance %q sent did not pass git's checks, so it was discarded", i.instance)
	}
	if err := os.Remove(bundle); err != nil {
		return clierr.Runtime(err, "", "could not delete a temporary file")
	}
	return i.inspect(ctx)
}

// checkBranch returns a user-facing error unless the VM's answer is the branch that
// was asked for, if any, and is safe to use and print.
func (i *Import) checkBranch(ctx context.Context, answer, asked string) error {
	if asked != "" && answer != asked {
		return clierr.Conflict(nil, "", "instance %q sent branch %q instead of %q", i.instance, answer, asked)
	}
	if answer == "" {
		return nil
	}
	err := git.CheckBranchName(ctx, answer)
	if errors.Is(err, git.ErrBranchName) || err == nil && escape.Line(answer) != answer {
		return clierr.Conflict(nil, suggest.Instance("connect", i.instance), "the branch in instance %q has a name that is not safe to use here, %q; rename it there", i.instance, answer)
	}
	if err != nil {
		return clierr.Unexpected(err, "could not check the name of a branch")
	}
	return nil
}

func (i *Import) inspect(ctx context.Context) error {
	unreadable := func(err error) error {
		return clierr.Unexpected(err, "could not read the files that instance %q sent", i.instance)
	}
	commit, ok, err := i.repo.Commit(ctx, tipRef)
	if err != nil {
		return unreadable(err)
	}
	if !ok {
		return clierr.Conflict(nil, "", "instance %q sent something that is not a commit, so it was discarded", i.instance)
	}
	i.commit = commit
	emptyTree, err := i.repo.EmptyTree(ctx)
	if err != nil {
		return unreadable(err)
	}
	if i.Files, err = review.Inspect(ctx, i.repo, emptyTree, emptyTree, i.commit, ""); err != nil {
		return unreadable(err)
	}
	return nil
}

// Linked reports whether [Import.Write] records which project the files are from.
// It cannot if that has no commits to recognize it by.
func (i *Import) Linked() bool { return i.head != "" }

// CheckDestination returns a user-facing error unless there is nothing at path, an
// absolute path, but for an empty folder. empty is whether there is one.
func CheckDestination(path string) (empty bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		parent := filepath.Dir(path)
		if info, err := os.Stat(parent); errors.Is(err, fs.ErrNotExist) {
			return false, clierr.NotFound(nil, "mkdir -p "+suggest.Quote(parent), "no directory %q to import into", parent)
		} else if err == nil && !info.IsDir() {
			return false, clierr.Usage(nil, "", "%q is not a directory", parent)
		}
		return false, nil
	}
	if err == nil && info.IsDir() {
		var entries []os.DirEntry
		if entries, err = os.ReadDir(path); err == nil && len(entries) == 0 {
			return true, nil
		}
	}
	if errors.Is(err, fs.ErrPermission) {
		return false, clierr.Permission(err, "", "no permission to read %q", path)
	}
	if err != nil {
		return false, clierr.Runtime(err, "", "could not read %q", path)
	}
	return false, clierr.Conflict(nil, "", "%q already exists and is not an empty folder; import never overwrites files, so name another path", path)
}

// Write writes the files to a new git repository at path, an absolute path that
// [CheckDestination] accepts, and commits nothing. If it fails it leaves nothing
// behind. The errors are user-facing.
func (i *Import) Write(ctx context.Context, path string) (err error) {
	empty, err := CheckDestination(path)
	if err != nil {
		return err
	}
	failed := func(err error) error {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if errors.Is(err, fs.ErrPermission) {
			return clierr.Permission(err, "", "no permission to write %q; nothing was imported", path)
		}
		return clierr.Runtime(err, "", "could not write the files to %q; nothing was imported", path)
	}
	// Everything is made next to where it goes, so that it only has to be moved. An
	// empty folder stays, as it may be somebody's current directory.
	parent := filepath.Dir(path)
	if empty {
		parent = path
	}
	temp, err := os.MkdirTemp(parent, ".paddock-import-")
	if err != nil {
		return failed(err)
	}
	defer func() { err = errors.Join(err, removeTemp(temp)) }()
	made := filepath.Join(temp, "project")
	if err := os.Mkdir(made, 0o777); err != nil { // less the user's umask
		return failed(err)
	}
	if err := i.repo.Export(ctx, i.commit, made); err != nil {
		return failed(errors.New(escape.Text(err.Error())))
	}
	repo, err := git.Client{}.Init(ctx, made, i.Branch, i.format)
	if err != nil {
		return failed(err)
	}
	if i.Linked() {
		if err := transfer.RecordImported(ctx, repo, i.instance, i.project, i.head); err != nil {
			return failed(err)
		}
	}
	if ctx.Err() != nil {
		return failed(ctx.Err())
	}
	if !empty {
		if err := os.Rename(made, path); err != nil {
			return failed(err)
		}
		return nil
	}
	if err := moveAll(made, path); err != nil {
		return failed(err)
	}
	return nil
}

// moveAll moves everything in the folder from to the folder to, or nothing if
// that fails. It replaces nothing.
func moveAll(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for n, e := range entries {
		dst := filepath.Join(to, e.Name())
		if _, err = os.Lstat(dst); err == nil {
			err = &fs.PathError{Op: "move", Path: dst, Err: fs.ErrExist}
		} else if errors.Is(err, fs.ErrNotExist) {
			err = os.Rename(filepath.Join(from, e.Name()), dst)
		}
		if err != nil {
			for _, moved := range entries[:n] {
				err = errors.Join(err, os.Rename(filepath.Join(to, moved.Name()), filepath.Join(from, moved.Name())))
			}
			return err
		}
	}
	return nil
}
