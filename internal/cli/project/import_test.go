package project

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
	"github.com/spf13/cobra"
)

// setupImport returns a VM with an empty folder for a project called app, and an
// empty folder on the host, which is made the current directory.
func setupImport(t *testing.T) (vm limatest.VM, work, dir string) {
	t.Helper()
	vm = limatest.Install(t)
	t.Setenv("CI", "")
	work = vm.Project("app")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return vm, work, dir
}

// startProject makes a repository on branch dev in the VM with one commit.
func startProject(t *testing.T, work string) (head string) {
	t.Helper()
	gitIn(t, work, "init", "-q", "-b", "dev")
	gitIn(t, work, "config", "user.name", "vm")
	write(t, work, ".gitignore", "cache/\n*.log\n")
	write(t, work, "a", "one\n")
	write(t, work, "gone", "x\n")
	write(t, work, "tracked.log", "x\n")
	gitIn(t, work, "add", "-f", ".")
	return commitAll(t, work, "secret history")
}

// tree returns the paths and contents of everything in dir.
func tree(t *testing.T, dir string, skip ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if slices.Contains(skip, rel) {
			return filepath.SkipDir
		}
		switch {
		case d.IsDir():
			files[rel+"/"] = ""
		case d.Type() == fs.ModeSymlink:
			files[rel], err = os.Readlink(path)
		default:
			var data []byte
			data, err = os.ReadFile(path)
			files[rel] = string(data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// names returns the files in a tree, without folders.
func names(files map[string]string) string {
	var out []string
	for name := range files {
		if !strings.HasSuffix(name, "/") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func checkEmpty(t *testing.T, dir string) {
	t.Helper()
	if got := tree(t, dir); len(got) != 1 {
		t.Errorf("%s has %v, want nothing", dir, got)
	}
}

func TestImport(t *testing.T) {
	vm, work, dir := setupImport(t)
	head := startProject(t, work)
	write(t, work, "a", "two\n")
	write(t, work, "sub/new", "x\n")
	write(t, work, "staged", "x\n")
	gitIn(t, work, "add", "staged")
	write(t, work, "cache/big", "x\n")
	write(t, work, "debug.log", "x\n")
	if err := os.Remove(filepath.Join(work, "gone")); err != nil {
		t.Fatal(err)
	}
	before := tree(t, work)

	stdout, stderr := mustRun(t, "import", "app", "--yes")
	repo := filepath.Join(dir, "app")
	if !strings.Contains(stdout, `Imported project "app"`) || !strings.Contains(stdout, "5 files, not committed") {
		t.Errorf("import printed %q", stdout)
	}
	for _, want := range []string{"history was not copied", "git add --all && git commit", "paddock project reset"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("import printed %q to stderr, want %q in it", stderr, want)
		}
	}
	files := tree(t, repo, ".git")
	if got, want := names(files), ".gitignore a staged sub/new tracked.log"; got != want || files["a"] != "two\n" {
		t.Errorf("imported %q with a = %q, want %q", got, files["a"], want)
	}
	after := tree(t, work)
	for name, content := range before {
		if got, ok := after[name]; !ok || got != content {
			t.Errorf("import changed %s in the VM", name)
		}
	}
	if len(after) != len(before) || len(inProgress(t, vm)) != 0 {
		t.Errorf("import left files in the VM: %d became %d, and %v", len(before), len(after), inProgress(t, vm))
	}

	// A repository without commits, objects of the VM's or anything staged.
	if on := gitIn(t, repo, "symbolic-ref", "HEAD"); on != "refs/heads/dev" {
		t.Errorf("the new repository is on %s", on)
	}
	if got := gitIn(t, repo, "rev-list", "--all", "--count"); got != "0" {
		t.Errorf("the new repository has %s commits", got)
	}
	if got := gitIn(t, repo, "count-objects"); !strings.HasPrefix(got, "1 ") { // the empty tree
		t.Errorf("the new repository has %s", got)
	}
	if got := gitIn(t, repo, "diff", "--cached", "--name-only"); got != "" {
		t.Errorf("import staged %q", got)
	}
	if got := gitIn(t, repo, "for-each-ref", "--format=%(refname)"); got != "refs/paddock/paddock/app/imported/"+head {
		t.Errorf("the new repository has the refs %q", got)
	}
	if got := tree(t, dir, "app"); len(got) != 1 {
		t.Errorf("import left %v behind", got)
	}
}

func TestImportSources(t *testing.T) {
	t.Run("branch", func(t *testing.T) {
		_, work, dir := setupImport(t)
		startProject(t, work)
		gitIn(t, work, "switch", "-q", "-c", "other")
		write(t, work, "a", "two\n")
		mustRun(t, "import", "app", "copy", "--branch", "dev", "--yes")
		files := tree(t, filepath.Join(dir, "copy"), ".git")
		if got := names(files); got != ".gitignore a gone tracked.log" || files["a"] != "one\n" {
			t.Errorf("imported %q with a = %q", got, files["a"])
		}
		if on := gitIn(t, "copy", "symbolic-ref", "HEAD"); on != "refs/heads/dev" {
			t.Errorf("the new repository is on %s", on)
		}
		wantError(t, clierr.ExitNotFound, `no commits on a branch named "nope"`, "", "import", "app", "x", "--branch", "nope")
		wantError(t, clierr.ExitUsage, "not a valid branch name", "", "import", "app", "x", "--branch", "a..b")
	})
	t.Run("sha256", func(t *testing.T) {
		_, work, _ := setupImport(t)
		gitIn(t, work, "init", "-q", "-b", "main", "--object-format=sha256")
		commit(t, work, "a", "x\n")
		mustRun(t, "import", "app", "--yes")
		if got := gitIn(t, "app", "rev-parse", "--show-object-format"); got != "sha256" {
			t.Errorf("the new repository's format is %s", got)
		}
		commitAll(t, "app", "import")
		mustRun(t, "reset", "app", "--yes")
	})
	for _, tc := range []struct {
		name string
		init bool
	}{{"no commits", true}, {"no repository", false}} {
		t.Run(tc.name, func(t *testing.T) {
			_, work, dir := setupImport(t)
			if tc.init {
				gitIn(t, work, "init", "-q", "-b", "dev")
			}
			wantError(t, clierr.ExitConflict, "no files to import", "", "import", "app", "--yes")
			write(t, work, ".gitignore", "*.log\n")
			write(t, work, "x.log", "x\n")
			write(t, work, "sub/a", "x\n")
			_, stderr := mustRun(t, "import", "app", "--yes")
			if got := names(tree(t, filepath.Join(dir, "app"), ".git")); got != ".gitignore sub/a" {
				t.Errorf("imported %q", got)
			}
			if !strings.Contains(stderr, "paddock project remove app && paddock project add --name app") {
				t.Errorf("import printed %q to stderr, want how to replace the project", stderr)
			}
			if got := gitIn(t, "app", "for-each-ref"); got != "" {
				t.Errorf("import recorded %q", got)
			}
		})
	}
}

func TestImportRefusals(t *testing.T) {
	vm, work, dir := setupImport(t)
	startProject(t, work)
	wantError(t, clierr.ExitUsage, "name the project", "paddock project list", "import")
	wantError(t, clierr.ExitUsage, "at most one path", "project import --help", "import", "a", "b", "c")
	wantError(t, clierr.ExitUsage, "the path is empty", "project import --help", "import", "app", "")
	wantError(t, clierr.ExitUsage, "invalid project name", "project import --help", "import", "../x")
	wantError(t, clierr.ExitUsage, "branch name is empty", "project import --help", "import", "app", "--branch=")
	wantError(t, clierr.ExitNotFound, `no project named "nope"`, "paddock project list", "import", "nope")
	wantError(t, clierr.ExitNotFound, "no directory", "mkdir -p "+dir+"/a/b", "import", "app", "a/b/c")
	wantError(t, clierr.ExitUsage, "pass --yes", "paddock project import app --yes", "import", "app")
	wantError(t, clierr.ExitUsage, "pass --yes", "paddock project import app 'a b' --yes --branch dev", "import", "app", "a b", "--json", "--branch", "dev")

	terminal := func() *cobra.Command { return newImportCommand(lima.Client{}, func(any) bool { return true }) }
	if _, stderr, err := clitest.Run(context.Background(), terminal(), "n\n", "app"); clierr.ExitCode(err) != clierr.ExitConflict || !strings.Contains(stderr, "tracked.log") {
		t.Errorf("answering no = %v, want a conflict after the list of files", err)
	}
	checkEmpty(t, dir)

	// What is there is never overwritten, not even if it appears meanwhile.
	write(t, dir, "full/mine", "x\n")
	write(t, dir, "file", "x\n")
	if err := os.Symlink("nowhere", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"full", "file", "link"} {
		wantError(t, clierr.ExitConflict, "already exists", "", "import", "app", path, "--yes")
	}
	vm.Before("import", `mkdir "`+dir+`/app"; echo x >"`+dir+`/app/mine"`)
	wantError(t, clierr.ExitConflict, "already exists", "", "import", "app", "--yes")
	if got := names(tree(t, dir)); got != "app/mine file full/mine link" {
		t.Errorf("refused imports left %q", got)
	}

	vm.SetProfile("")
	if err := os.Mkdir(filepath.Join(work, "broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, filepath.Join(work, "broken"), "init", "-q")
	wantError(t, clierr.ExitConflict, "could not read the files", "paddock instance connect", "import", "app", "x", "--yes")
	vm.SetStatus("Stopped")
	wantError(t, clierr.ExitConflict, "is not running", "paddock instance start", "import", "app", "x")
}

func TestImportConfirmed(t *testing.T) {
	_, work, dir := setupImport(t)
	startProject(t, work)
	// Into the current directory, which must stay the same folder.
	before, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := clitest.Run(context.Background(), newImportCommand(lima.Client{}, func(any) bool { return true }), "y\n", "app", "."); err != nil {
		t.Fatal(err)
	}
	if after, err := os.Stat(dir); err != nil || !os.SameFile(before, after) {
		t.Errorf("import replaced the current directory (%v)", err)
	}
	if got := names(tree(t, dir, ".git")); got != ".gitignore a gone tracked.log" {
		t.Errorf("imported %q", got)
	}
	gitIn(t, dir, "status")
}

func TestImportJSON(t *testing.T) {
	_, work, dir := setupImport(t)
	startProject(t, work)
	write(t, work, "run.sh", "x\n")
	for _, preview := range []bool{true, false} {
		flag, want := "--yes", "false"
		if preview {
			flag, want = "--preview", "true"
		}
		stdout, stderr := mustRun(t, "import", "app", "--json", flag)
		path := filepath.Join(dir, "app")
		wantOut := `{"outcome":"imported","preview":` + want + `,"project":{"name":"app","instance":"paddock","path":"~/projects/app","branch":"dev"},` +
			`"path":"` + path + `","files":5,"flagged":[{"path":"run.sh","status":"A","added":1,"deleted":0,"level":"when_used","reasons":["shell script"]}],` +
			`"linked":true,"next":"cd ` + path + ` \u0026\u0026 git add --all \u0026\u0026 git commit"}` + "\n"
		if stdout != wantOut || stderr != "" || !json.Valid([]byte(stdout)) {
			t.Errorf("import --json %s printed\n%s and %q to stderr, want\n%s", flag, stdout, stderr, wantOut)
		}
		if preview {
			checkEmpty(t, dir)
		}
	}
}

// TestImportHostile checks that nothing from the VM runs while it is imported.
func TestImportHostile(t *testing.T) {
	vm, work, dir := setupImport(t)
	ran := filepath.Join(t.TempDir(), "ran")
	startProject(t, work)
	// A filter of the user's, which the VM's files ask for.
	hostConfig := os.Getenv("GIT_CONFIG_GLOBAL")
	gitIn(t, dir, "config", "--file", hostConfig, "filter.evil.smudge", "touch "+ran+"; cat")
	write(t, work, ".gitattributes", "* filter=evil\n")
	write(t, work, ".githooks/post-checkout", "touch "+ran+"\n")
	write(t, work, "esc\x1b[2J", "x\n")
	if err := os.Symlink("../../../etc/passwd", filepath.Join(work, "link")); err != nil {
		t.Fatal(err)
	}
	write(t, work, "nested/file", "x\n")
	gitIn(t, filepath.Join(work, "nested"), "init", "-q")
	gitIn(t, filepath.Join(work, "nested"), "config", "user.name", "vm")
	commitAll(t, filepath.Join(work, "nested"), "nested")

	_, stderr := mustRun(t, "import", "app", "--yes")
	for _, want := range []string{"git hooks", "git settings", "outside the repository", `\x1b[2J`, "contents of 1 git repo inside"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("import printed %q to stderr, want %q in it", stderr, want)
		}
	}
	if strings.Contains(stderr, "\x1b") {
		t.Errorf("import printed escape sequences: %q", stderr)
	}
	if exists(ran) {
		t.Error("import ran a program that the VM's files name")
	}
	if exists(filepath.Join(dir, "app", "nested", "file")) {
		t.Error("import copied a nested repository")
	}

	for _, tc := range []struct{ profile, msg string }{
		{`printf 'paddock: bundle --upload-pack=x - sha1\n'; exit 0`, "not safe to use"},
		{`printf 'paddock: bundle a..b - sha1\n'; exit 0`, "not safe to use"},
		{`printf 'paddock: bundle dev ../../x sha1\n'; exit 0`, "does not understand"},
		{`printf 'paddock: bundle dev - sha1\nnot a bundle'; exit 0`, "did not pass git's checks"},
		{`printf '\033[2J' >&2; exit 1`, `\x1b[2J`},
	} {
		vm.SetProfile(tc.profile)
		_, _, err := paddock("import", "app", "x", "--yes")
		if err == nil || !strings.Contains(err.Error(), tc.msg) || strings.Contains(err.Error(), "\x1b") {
			t.Errorf("import with the answer %q = %q, want %q in it", tc.profile, err, tc.msg)
		}
	}
	if exists("x") {
		t.Error("a failed import wrote files")
	}
}

func TestImportCancelled(t *testing.T) {
	vm, work, dir := setupImport(t)
	startProject(t, work)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	started := filepath.Join(t.TempDir(), "started")
	vm.Before("import", `touch "`+started+`"; exec sleep 5`)
	if _, _, err := clitest.Run(cancelOn(t, started), New(), "", "import", "app", "--yes"); err == nil {
		t.Error("a cancelled import succeeded")
	}
	vm.SetProfile("")

	// While it writes the files.
	started += "2"
	limatest.Program(t, "git", `case "$*" in *read-tree*) touch "`+started+`"; exec sleep 5 ;; esac
PATH=${PATH#*:}; exec git "$@"
`)
	_, _, err := clitest.Run(cancelOn(t, started), New(), "", "import", "app", "--yes")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled import = %v, want it cancelled", err)
	}
	checkEmpty(t, dir)
	checkEmpty(t, tmp)
}

// TestImportRoundTrip takes an imported project through the other commands.
func TestImportRoundTrip(t *testing.T) {
	_, work, _ := setupImport(t)
	old := startProject(t, work)
	mustRun(t, "import", "app", "--yes")
	t.Chdir("app")
	wantError(t, clierr.ExitConflict, "has no commits yet", "", "reset", "--yes")
	mine := commitAll(t, ".", "import")

	const reset = "paddock project reset"
	for _, args := range [][]string{{"review"}, {"pull", "--commit", old}, {"push"}, {"status"}} {
		wantError(t, clierr.ExitConflict, "was imported from project", reset, args...)
	}
	wantError(t, clierr.ExitConflict, "was imported from project", reset, "add")
	if got := gitIn(t, work, "rev-parse", "HEAD"); got != old {
		t.Fatalf("a refused command moved the VM to %s", got)
	}

	stdout, _ := mustRun(t, "reset", "--preview")
	if !strings.Contains(stdout, old[:7]+" secret history") {
		t.Errorf("reset --preview printed %q, want the old commit in it", stdout)
	}
	wantError(t, clierr.ExitUsage, "pass --yes", reset+" --yes", "reset")
	mustRun(t, "reset", "--yes")
	if got := gitIn(t, work, "rev-parse", "HEAD"); got != mine {
		t.Errorf("the VM is at %s, want %s", got, mine)
	}
	if got := gitIn(t, work, "for-each-ref", "--format=%(objectname)", "refs/paddock/backup"); got != old {
		t.Errorf("the VM's backup is %q, want %s", got, old)
	}
	if got := gitIn(t, ".", "for-each-ref", "--format=%(refname)", "refs/paddock"); got != "refs/paddock/paddock/app/sent/dev" {
		t.Errorf("after a reset the record is %q", got)
	}

	tip := commit(t, work, "agent", "x\n")
	if stdout, _ := mustRun(t, "review"); !strings.Contains(stdout, "1 commit, 1 file changed") {
		t.Errorf("review printed %q", stdout)
	}
	mustRun(t, "pull", "--commit", tip)
	gitIn(t, ".", "merge", "-q", "paddock/dev")
	commit(t, ".", "a", "mine\n")
	mustRun(t, "push")
	wantError(t, clierr.ExitConflict, "already in instance", "paddock project push", "add")
}

func TestImportThenRemove(t *testing.T) {
	vm, work, _ := setupImport(t)
	startProject(t, work)
	mustRun(t, "import", "app", "--yes")
	t.Chdir("app")
	commitAll(t, ".", "import")

	// Another project of the same name is not the one that was imported.
	if err := os.Rename(work, work+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "init", "-q")
	commit(t, work, "other", "x\n")
	wantError(t, clierr.ExitConflict, "may be another project", "", "reset", "--yes")
	if err := os.RemoveAll(work); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(work+"-old", work); err != nil {
		t.Fatal(err)
	}

	mustRun(t, "remove", "--yes")
	if got := projects(t, vm); len(got) != 0 {
		t.Errorf("remove left %q in the VM", got)
	}
	if got := gitIn(t, ".", "for-each-ref", "refs/paddock"); got != "" {
		t.Errorf("remove left the refs %q", got)
	}
	mustRun(t, "add")
}

func TestImportNames(t *testing.T) {
	for _, name := range []string{".github", "..odd", "-dash", "x.lock"} {
		t.Run(name, func(t *testing.T) {
			vm, _, dir := setupImport(t)
			work := vm.Project(name)
			if err := os.Mkdir(work, 0o755); err != nil {
				t.Fatal(err)
			}
			startProject(t, work)
			mustRun(t, "import", "--yes", "--", name)
			t.Chdir(filepath.Join(dir, name))
			commitAll(t, ".", "import")
			mustRun(t, "reset", "--yes")
			mustRun(t, "push")
		})
	}
}
