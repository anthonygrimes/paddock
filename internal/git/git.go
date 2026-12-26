// Package git runs git on the host's repositories. It never connects to a VM:
// projects travel as bundles, which package lima delivers.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Binary is the git command-line tool.
const Binary = "git"

// MinVersion is the oldest version of git that paddock works with. It is the
// first that can check the objects in a bundle as it fetches them, which work
// that comes back from a VM needs.
const MinVersion = "2.46.0"

// applePlaceholder is where macOS keeps a git that only offers to install the
// developer tools if they are missing.
const applePlaceholder = "/usr/bin/git"

var (
	// ErrNotInstalled means git is not on PATH.
	ErrNotInstalled = errors.New(Binary + " not found on PATH")
	// ErrNoDeveloperTools means that git is only macOS's placeholder.
	ErrNoDeveloperTools = errors.New(applePlaceholder + " needs Apple's command line developer tools")
	// ErrNotRepo means that a directory is not in a git working tree.
	ErrNotRepo = errors.New("not in a git repository's working tree")
	// ErrDetached means that no branch is checked out.
	ErrDetached = errors.New("no branch is checked out")
	// ErrBranchName means that git does not allow a branch to have that name.
	ErrBranchName = errors.New("not a valid branch name")
)

// CommandError is a failed run of git.
type CommandError struct {
	Output string // what git printed to stderr, trimmed
	Err    error
}

// Error returns the cause, followed by git's output on its own lines.
func (e *CommandError) Error() string {
	if e.Output == "" {
		return e.Err.Error()
	}
	return e.Err.Error() + "\n" + e.Output
}

func (e *CommandError) Unwrap() error { return e.Err }

// exitedWith reports whether err means that git exited with code.
func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

var hashPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// IsHash reports whether s has the form of an object's full hash.
func IsHash(s string) bool { return hashPattern.MatchString(s) }

// Short returns the short form of a commit's hash.
func Short(commit string) string { return commit[:min(7, len(commit))] }

// Client finds git and opens repositories.
type Client struct{}

// Available reports whether git can be run, returning [ErrNotInstalled] or
// [ErrNoDeveloperTools] if not. It does not run git, because macOS's
// placeholder would open a dialog.
func (Client) Available(ctx context.Context) error {
	path, err := exec.LookPath(Binary)
	if errors.Is(err, exec.ErrNotFound) {
		return ErrNotInstalled
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotInstalled, err)
	}
	if runtime.GOOS != "darwin" || path != applePlaceholder {
		return nil
	}
	if exec.CommandContext(ctx, "xcode-select", "--print-path").Run() != nil {
		return ErrNoDeveloperTools
	}
	return nil
}

// Version returns git's version, such as "2.46.0".
func (Client) Version(ctx context.Context) (string, error) {
	out, err := run(ctx, "", "--version")
	return strings.TrimPrefix(out, "git version "), err
}

// Open returns the repository whose working tree holds dir, or [ErrNotRepo].
func (Client) Open(ctx context.Context, dir string) (Repo, error) {
	root, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		// git exits with 128 for every fatal error, so go by its message.
		for _, msg := range []string{"not a git repository", "must be run in a work tree"} {
			if strings.Contains(err.Error(), msg) {
				return Repo{}, ErrNotRepo
			}
		}
		return Repo{}, err
	}
	return Repo{Root: root}, nil
}

// Init makes a repository in dir, which must exist, as the user's git does. branch
// is its first branch, or "" for the user's default. format is its object format.
func (Client) Init(ctx context.Context, dir, branch, format string) (Repo, error) {
	args := []string{"init", "--quiet", "--object-format=" + format}
	if branch != "" {
		args = append(args, "--initial-branch="+branch)
	}
	if _, err := run(ctx, dir, args...); err != nil {
		return Repo{}, err
	}
	return Repo{Root: dir}, nil
}

// Repo is a repository on the host.
type Repo struct {
	Root string // the top of its working tree, or "" if it is isolated
	// isolated is the folder of a repository made by NewIsolated, or "".
	isolated string
}

func (r Repo) run(ctx context.Context, args ...string) (string, error) {
	var stdout bytes.Buffer
	if err := r.start(ctx, nil, &stdout, args...); err != nil {
		return "", err
	}
	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

// run runs git in dir and returns what it printed, without the last newline.
func run(ctx context.Context, dir string, args ...string) (string, error) {
	var stdout bytes.Buffer
	if err := start(ctx, nil, &stdout, dir, environ(), args...); err != nil {
		return "", err
	}
	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

func (r Repo) start(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) error {
	if r.isolated != "" {
		return start(ctx, stdin, stdout, r.isolated, isolatedEnviron(), slices.Concat([]string{"--git-dir=" + r.isolated}, isolatedConfig, args)...)
	}
	return start(ctx, stdin, stdout, r.Root, environ(), args...)
}

func start(ctx context.Context, stdin io.Reader, stdout io.Writer, dir string, env []string, args ...string) error {
	cmd := exec.CommandContext(ctx, Binary, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, &stderr
	// On cancellation, let git remove its lock files before it is killed.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		return &CommandError{Output: strings.TrimSpace(stderr.String()), Err: err}
	}
	return nil
}

// repoVars are the variables that point git at a repository other than the one
// in its working directory. Git sets them for hooks and aliases.
var repoVars = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE",
	"GIT_SHALLOW_FILE", "GIT_GRAFT_FILE",
}

func environ() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(repoVars, name)
	})
	return append(env,
		"LC_ALL=C",                 // messages are matched
		"GIT_NO_REPLACE_OBJECTS=1", // send the real history
		"GIT_OPTIONAL_LOCKS=0",     // do not get in the way of other gits
	)
}
