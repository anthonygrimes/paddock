package git

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxShownFile is the size above which git treats a file as binary in an isolated
// repository, so that no single file can take up much memory or time.
const maxShownFile = "10m"

// isolatedConfig is all the configuration that git uses in an isolated
// repository, apart from what git init writes.
var isolatedConfig = []string{
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.bigFileThreshold=" + maxShownFile,
	"-c", "core.quotePath=false", // paddock escapes what it prints
	"-c", "transfer.fsckObjects=true",
	"-c", "fetch.fsckObjects=true",
	"-c", "protocol.allow=never",
	"-c", "protocol.file.allow=always",
	"-c", "gc.auto=0",
	"-c", "maintenance.auto=false",
}

// isolatedEnviron leaves out every setting of git's, of which some can start
// programs, but for the place where git's own programs are.
func isolatedEnviron() []string {
	env := slices.DeleteFunc(environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "GIT_") && !strings.HasPrefix(kv, "GIT_EXEC_PATH=")
	})
	return append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_ATTR_NOSYSTEM=1",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_TERMINAL_PROMPT=0",
	)
}

// NewIsolated makes a bare repository in dir, which must not exist, that can read
// the objects of r. What is fetched into it does not reach r. Git uses none of
// the user's settings or hooks in it.
func (r Repo) NewIsolated(ctx context.Context, dir string) (Repo, error) {
	format, err := r.run(ctx, "rev-parse", "--show-object-format")
	if err != nil {
		return Repo{}, err
	}
	objects, err := r.run(ctx, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return Repo{}, err
	}
	if strings.Contains(objects, "\n") {
		return Repo{}, errors.New("the repository's path has a newline in it")
	}
	repo, err := NewIsolated(ctx, dir, format)
	if err != nil {
		return Repo{}, err
	}
	info := filepath.Join(dir, "objects", "info")
	if err := os.MkdirAll(info, 0o700); err != nil {
		return Repo{}, err
	}
	if err := os.WriteFile(filepath.Join(info, "alternates"), []byte(objects+"\n"), 0o600); err != nil {
		return Repo{}, err
	}
	return repo, nil
}

// NewIsolated is [Repo.NewIsolated] for a repository that reads no other one's
// objects. format is its object format, such as "sha1".
func NewIsolated(ctx context.Context, dir, format string) (Repo, error) {
	if err := start(ctx, nil, io.Discard, filepath.Dir(dir), isolatedEnviron(),
		"init", "--quiet", "--bare", "--template=", "--object-format="+format, dir); err != nil {
		return Repo{}, err
	}
	return Repo{isolated: dir}, nil
}

// Export writes the files of a commit in an isolated repository to dir, an
// absolute path of an empty folder. Submodules become empty folders. It runs no
// hooks, and none of the filters in the user's settings.
func (r Repo) Export(ctx context.Context, commit, dir string) error {
	if r.isolated == "" {
		return errors.New("only an isolated repository can be exported")
	}
	_, err := r.run(ctx, "--work-tree="+dir, "read-tree", "--reset", "-u", commit)
	return err
}

// fetchArgs fetch one ref and nothing else, whatever the user's settings are.
var fetchArgs = []string{
	"fetch", "--quiet", "--no-tags", "--no-prune", "--no-recurse-submodules",
	"--no-write-fetch-head", "--no-auto-maintenance", "--no-write-commit-graph",
}

// FetchBundle fetches the ref called src from a bundle as dst, checking every
// object in it.
func (r Repo) FetchBundle(ctx context.Context, bundle, src, dst string) error {
	_, err := r.run(ctx, slices.Concat(fetchArgs, []string{bundle, src + ":" + dst})...)
	return err
}

// FetchBranch fetches the ref called src from another repository as a local
// branch, which it creates or moves forward. It fails rather than lose commits or
// move a branch that is checked out. It runs no hooks.
func (r Repo) FetchBranch(ctx context.Context, from Repo, src, branch string) error {
	path := from.isolated
	if path == "" {
		path = from.Root
	}
	_, err := r.run(ctx, slices.Concat(
		[]string{"-c", "core.hooksPath=/dev/null", "-c", "fetch.fsckObjects=true", "-c", "protocol.file.allow=always"},
		fetchArgs, []string{path, src + ":refs/heads/" + branch})...)
	return err
}
