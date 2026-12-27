package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

// TestAddIsolation checks that one branch crosses to the VM and nothing else
// does, whatever the user's git settings are.
func TestAddIsolation(t *testing.T) {
	vm, repo := setup(t)
	gitIn(t, repo, "config", "push.followTags", "true")
	gitIn(t, repo, "config", "submodule.recurse", "true")
	gitIn(t, repo, "remote", "add", "origin", "https://token@example.com/app.git")
	gitIn(t, repo, "tag", "-a", "v1", "-m", "v1")
	gitIn(t, repo, "branch", "secret-plans")
	write(t, repo, ".gitignore", ".env\n")
	write(t, repo, ".gitmodules", "[submodule \"lib\"]\n\tpath = lib\n\turl = https://example.com/lib.git\n")
	head := commit(t, repo, "main.go", "package main\n")
	write(t, repo, ".env", "SECRET=1\n")
	write(t, repo, ".git/hooks/post-checkout", "#!/bin/sh\n")
	write(t, repo, "README", "stashed\n")
	gitIn(t, repo, "stash")
	write(t, repo, "README", "not committed\n")
	config, err := os.ReadFile(".git/config")
	if err != nil {
		t.Fatal(err)
	}

	stdout, stderr := mustRun(t, "add")
	if want := "Added project \"app\" to instance \"paddock\": main at " + head[:7] + "\n"; stdout != want {
		t.Errorf("add printed %q, want %q", stdout, want)
	}
	for _, want := range []string{"uncommitted changes are not sent", "submodules are not sent", "==> Sending main to instance \"paddock\"...\n"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("add printed %q to stderr, want %q in it", stderr, want)
		}
	}

	copied := vm.Project("app")
	wantRefs := head + " refs/heads/main\n" + head + " refs/remotes/host/main"
	if got := gitIn(t, copied, "for-each-ref", "--format=%(objectname) %(refname)"); got != wantRefs {
		t.Errorf("the VM has the refs\n%s\nwant\n%s", got, wantRefs)
	}
	if got := gitIn(t, copied, "status", "--porcelain"); got != "" {
		t.Errorf("the VM's copy is not clean: %s", got)
	}
	if got := gitIn(t, copied, "remote"); got != "" {
		t.Errorf("the VM's copy has the remotes %q, want none", got)
	}
	if got := gitIn(t, copied, "count-objects", "-v"); strings.Contains(got, "garbage: 1") {
		t.Errorf("the VM's copy has garbage: %s", got)
	}
	for _, name := range []string{".env", ".git/hooks/post-checkout"} {
		if exists(filepath.Join(copied, name)) {
			t.Errorf("%s was copied to the VM", name)
		}
	}
	vmConfig, err := os.ReadFile(filepath.Join(copied, ".git/config"))
	if err != nil || strings.Contains(string(vmConfig), "example.com") {
		t.Errorf("the VM's git config = %q, %v, want nothing of the host's", vmConfig, err)
	}

	if after, err := os.ReadFile(".git/config"); err != nil || string(after) != string(config) {
		t.Errorf("add changed the host's git config to %q (%v)", after, err)
	}
	if got, want := gitIn(t, repo, "for-each-ref", "--format=%(objectname) %(refname)", "refs/paddock"), head+" refs/paddock/paddock/app/sent/main"; got != want {
		t.Errorf("add recorded %q, want %q", got, want)
	}
	if got := projects(t, vm); len(got) != 1 {
		t.Errorf("the VM's projects folder holds %q, want only app", got)
	}
}

func TestAddRefusals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, vm limatest.VM, repo string)
		args  []string
		code  int
		msg   string
		run   string
	}{
		{name: "too many paths", args: []string{"a", "b"}, code: 2, msg: "at most one path", run: "project add --help"},
		{name: "empty path", args: []string{""}, code: 2, msg: "the path is empty", run: "project add --help"},
		{name: "empty branch", args: []string{"--branch="}, code: 2, msg: "the branch name is empty", run: "project add --help"},
		{name: "bad name", args: []string{"--name", "../x"}, code: 2, msg: "invalid project name", run: "project add --help"},
		{name: "empty name", args: []string{"--name="}, code: 2, msg: "invalid project name", run: "project add --help"},
		{name: "bad instance", args: []string{"--instance", "paddock-dev"}, code: 2, msg: "cannot start with", run: "project add --instance dev"},
		{name: "bad branch", args: []string{"--branch", "a..b"}, code: 2, msg: "not a valid branch name"},
		{name: "branch like a flag", args: []string{"--branch=--all"}, code: 2, msg: "not a valid branch name"},
		{name: "no such path", args: []string{"nowhere"}, code: 4, msg: `no directory "nowhere"`},
		{name: "a file", args: []string{"README"}, code: 2, msg: "not a directory"},
		{name: "no such branch", args: []string{"--branch", "nope"}, code: 4, msg: `no local branch named "nope"`, run: "git branch --list"},
		{name: "no such instance", args: []string{"--instance", "dev"}, code: 4, msg: `no instance named "dev"`, run: "paddock instance create dev"},
		{
			name:  "not a repository",
			setup: func(t *testing.T, _ limatest.VM, _ string) { t.Chdir(t.TempDir()) },
			code:  5, msg: "the current directory is not in a git repository",
		},
		{
			name: "no commits",
			setup: func(t *testing.T, _ limatest.VM, _ string) {
				t.Chdir(t.TempDir())
				gitIn(t, ".", "init", "-q")
			},
			code: 5, msg: `branch "main" has no commits`,
		},
		{
			name:  "detached HEAD",
			setup: func(t *testing.T, _ limatest.VM, repo string) { gitIn(t, repo, "checkout", "-q", "--detach") },
			code:  2, msg: "no branch is checked out", run: "paddock project add --branch <name>",
		},
		{
			name: "shallow clone",
			setup: func(t *testing.T, _ limatest.VM, repo string) {
				commit(t, repo, "README", "two\n")
				dir := t.TempDir()
				gitIn(t, dir, "clone", "-q", "--depth=1", "file://"+repo, "shallow")
				t.Chdir(filepath.Join(dir, "shallow"))
			},
			code: 5, msg: "shallow clone", run: "git fetch --unshallow",
		},
		{
			name:  "stopped instance",
			setup: func(_ *testing.T, vm limatest.VM, _ string) { vm.SetStatus("Stopped") },
			code:  5, msg: "is not running", run: "paddock instance start",
		},
		{
			name: "no git in the VM",
			setup: func(t *testing.T, vm limatest.VM, _ string) {
				bin := t.TempDir()
				if err := os.Symlink("/bin/sh", filepath.Join(bin, "sh")); err != nil {
					t.Fatal(err)
				}
				vm.SetProfile("PATH='" + bin + "'")
			},
			code: 5, msg: "does not have git",
		},
		{
			name: "name taken",
			setup: func(t *testing.T, vm limatest.VM, _ string) {
				write(t, vm.Project("app"), "file", "keep me")
			},
			code: 5, msg: `already has a project named "app"`, run: "paddock project add --name <name>",
		},
		{
			name:  "already added",
			setup: func(t *testing.T, _ limatest.VM, _ string) { mustRun(t, "add", "--name", "first") },
			code:  5, msg: `as project "first"`, run: "paddock project push",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm, repo := setup(t)
			if tc.setup != nil {
				tc.setup(t, vm, repo)
			}
			before := strings.Join(projects(t, vm), " ")
			wantError(t, tc.code, tc.msg, tc.run, append([]string{"add"}, tc.args...)...)
			// A preview is refused for the same reasons.
			wantError(t, tc.code, tc.msg, tc.run, append([]string{"add", "--preview"}, tc.args...)...)
			if after := strings.Join(projects(t, vm), " "); after != before {
				t.Errorf("a refused add changed the VM's projects from %q to %q", before, after)
			}
		})
	}
}

func TestAddPreview(t *testing.T) {
	vm, repo := setup(t)
	head := gitIn(t, repo, "rev-parse", "HEAD")
	stdout, stderr := mustRun(t, "add", "-n")
	if want := "+ app main: " + head[:7] + " (1 commit)\n"; stdout != want || stderr != "" {
		t.Errorf("add -n printed %q, and %q to stderr, want %q and nothing", stdout, stderr, want)
	}
	if got := projects(t, vm); len(got) != 0 {
		t.Errorf("add -n made %q in the VM", got)
	}
	if got := gitIn(t, repo, "for-each-ref", "refs/paddock"); got != "" {
		t.Errorf("add -n recorded %q", got)
	}
}

// TestAddFailureLeavesNothing checks an add that fails once it has begun.
func TestAddFailureLeavesNothing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wantMsg string
		setup   func(t *testing.T, vm limatest.VM, repo string)
	}{
		{"truncated bundle", "exit status", func(t *testing.T, vm limatest.VM, repo string) {
			// The VM sees only the first bytes of what the host sends.
			vm.Before("add", `set -- sh -c "cat() { head -c 100; }; $3" "$4" "$5" "$6" "$7" "$8"`)
		}},
		{"host cannot record it", "could not record it", func(t *testing.T, _ limatest.VM, repo string) {
			write(t, repo, ".git/refs/paddock/paddock/app/sent/main.lock", "")
		}},
		{"host's repository is damaged", "git could not bundle", func(t *testing.T, _ limatest.VM, repo string) {
			blob := gitIn(t, repo, "rev-parse", "HEAD:README")
			if err := os.Remove(filepath.Join(repo, ".git/objects", blob[:2], blob[2:])); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm, repo := setup(t)
			tc.setup(t, vm, repo)
			stdout, _, err := paddock("add")
			if clierr.ExitCode(err) != clierr.ExitRuntime || !strings.Contains(err.Error(), tc.wantMsg) || stdout != "" {
				t.Errorf("add = %v and printed %q, want a runtime error with %q in it and nothing", err, stdout, tc.wantMsg)
			}
			if got := projects(t, vm); len(got) != 0 {
				t.Errorf("a failed add left %q in the VM", got)
			}
			if got := inProgress(t, vm); len(got) != 0 {
				t.Errorf("a failed add left %v in the VM", got)
			}
			if got := gitIn(t, repo, "for-each-ref", "refs/paddock"); got != "" {
				t.Errorf("a failed add recorded %q", got)
			}
		})
	}
}

// TestAddInterrupted interrupts paddock when the VM has just made the project, which
// paddock does not know yet.
func TestAddInterrupted(t *testing.T) {
	vm, repo := setup(t)
	added := filepath.Join(t.TempDir(), "added")
	vm.Before("add", `HOME='`+vm.Home+`' "$@"; touch '`+added+`'; sleep 5; exit 0`)
	stdout, _, err := clitest.Run(cancelOn(t, added), New(), "", "add")
	if err == nil || stdout != "" {
		t.Errorf("interrupted add = %v and printed %q, want an error and nothing", err, stdout)
	}
	if !exists(added) {
		t.Fatalf("add failed before the VM made the project: %v", err)
	}
	if got := projects(t, vm); len(got) != 0 {
		t.Errorf("an interrupted add left %q in the VM", got)
	}
	if got := gitIn(t, repo, "for-each-ref", "refs/paddock"); got != "" {
		t.Errorf("an interrupted add recorded %q", got)
	}
}

// TestAddRaces checks an add that something else overtakes.
func TestAddRaces(t *testing.T) {
	for _, tc := range []struct {
		name, answer, msg, run string
	}{
		{"name taken", "exists", `already has a project named "app"`, "paddock project add --name <name>"},
		{"branch moved", "moved", `branch "main" changed`, "paddock project add"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm, _ := setup(t)
			vm.Before("add", "cat >/dev/null; echo 'paddock: "+tc.answer+"'; exit 0")
			wantError(t, clierr.ExitConflict, tc.msg, tc.run, "add")
		})
	}
}

// TestAddAfterDestroy checks that a record of a project that no longer exists
// does not get in the way.
func TestAddAfterDestroy(t *testing.T) {
	vm, repo := setup(t)
	mustRun(t, "add", "--name", "old")
	if err := os.RemoveAll(vm.Project("old")); err != nil {
		t.Fatal(err)
	}
	wantError(t, clierr.ExitNotFound, "no longer in instance", "paddock project add", "push")
	mustRun(t, "add")
	if got := gitIn(t, repo, "for-each-ref", "--format=%(refname)", "refs/paddock"); got != "refs/paddock/paddock/app/sent/main" {
		t.Errorf("the refs after adding again are %q", got)
	}
}

func TestAddRenames(t *testing.T) {
	_, repo := setup(t)
	dir := filepath.Join(filepath.Dir(repo), "My App")
	if err := os.Rename(repo, dir); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if _, stderr := mustRun(t, "add", "-n"); !strings.Contains(stderr, `Warning: naming the project "My-App"`) {
		t.Errorf("add printed %q to stderr, want a warning about the name", stderr)
	}
	if _, stderr := mustRun(t, "add", "--name", "app"); strings.Contains(stderr, "Warning") {
		t.Errorf("add --name printed %q to stderr, want no warning", stderr)
	}
}

// TestAddAgainWithOtherCase replaces a stale record by one whose name differs
// only in case, which is the same file on most Macs.
func TestAddAgainWithOtherCase(t *testing.T) {
	vm, repo := setup(t)
	mustRun(t, "add")
	if err := os.RemoveAll(vm.Project("app")); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", "--name", "App")
	commit(t, repo, "README", "two\n")
	mustRun(t, "push")
}
