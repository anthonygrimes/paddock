package project

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
)

func TestJSON(t *testing.T) {
	_, repo := setup(t)
	head := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "branch", "next")
	write(t, repo, "README", "not committed\n") // a warning, if this were not JSON
	project := `"project":{"name":"app","instance":"paddock","path":"~/projects/app"`
	sent := project + `,"branch":"main","commit":"` + head + `"},"next":"paddock instance connect"}`
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"add", "--preview"}, `{"outcome":"added","preview":true,` + sent},
		{[]string{"add"}, `{"outcome":"added","preview":false,` + sent},
		{[]string{"push"}, `{"outcome":"up_to_date","preview":false,` + strings.Replace(sent, `"next"`, `"ahead":0,"next"`, 1)},
		{[]string{"push", "--preview", "--branch", "next"}, `{"outcome":"pushed","preview":true,` + strings.Replace(sent, `"main"`, `"next"`, 1)},
		{[]string{"remove", "--preview"}, `{"outcome":"removed","preview":true,` + project + `},"unsaved":{"commits":0,"changes":0},"next":"paddock project add"}`},
		{[]string{"remove", "--yes"}, `{"outcome":"removed","preview":false,` + project + `},"unsaved":{"commits":0,"changes":0},"next":"paddock project add"}`},
	} {
		stdout, stderr := mustRun(t, append(tc.args, "--json")...)
		if stdout != tc.want+"\n" || stderr != "" || !json.Valid([]byte(stdout)) {
			t.Errorf("%q --json printed %s and %q to stderr, want %s and nothing", tc.args, stdout, stderr, tc.want)
		}
	}
}

// TestGitHubNames takes projects whose names GitHub allows, but git does not
// always allow in a ref, through every command.
func TestGitHubNames(t *testing.T) {
	for _, name := range []string{".github", "Next.js", "a..b", "x.lock", "..odd", "-dash", "My_App"} {
		t.Run(name, func(t *testing.T) {
			vm, repo := setup(t)
			dir := filepath.Join(filepath.Dir(repo), name)
			if err := os.Rename(repo, dir); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)

			stdout, stderr := mustRun(t, "add")
			if !strings.HasPrefix(stdout, "Added project \""+name+"\" to instance \"paddock\"") || strings.Contains(stderr, "Warning") {
				t.Errorf("add printed %q, and %q to stderr", stdout, stderr)
			}
			wantError(t, clierr.ExitConflict, "as project \""+name+"\"", "paddock project push", "add")
			commit(t, dir, "README", "two\n")
			mustRun(t, "push")
			if stdout, _ := mustRun(t, "list"); stdout != name+"  main\n" {
				t.Errorf("list printed %q", stdout)
			}
			if got := inProgress(t, vm); len(got) != 0 {
				t.Errorf("add and push left %v in the VM", got)
			}

			mustRun(t, "remove", "--yes", "--", name)
			if got := projects(t, vm); len(got) != 0 {
				t.Errorf("remove left %q in the VM", got)
			}
			if got := gitIn(t, dir, "for-each-ref", "refs/paddock"); got != "" {
				t.Errorf("remove left the refs %q", got)
			}
		})
	}
}

// TestUntrustedVM checks that a VM cannot send escape sequences to the terminal
// or have a damaged repository pass for one without work in it.
func TestUntrustedVM(t *testing.T) {
	vm, _ := setup(t)
	mustRun(t, "add")
	if err := os.RemoveAll(filepath.Join(vm.Project("app"), ".git")); err != nil {
		t.Fatal(err)
	}
	if stdout, _ := mustRun(t, "remove", "app", "--preview"); !strings.Contains(stdout, "could not tell") {
		t.Errorf("remove --preview of a damaged project printed %q", stdout)
	}

	vm.SetProfile(`echo "Welcome!"`)
	mustRun(t, "remove", "app", "--preview")

	vm.SetProfile(`printf 'paddock: present 1 1 0 0 --all \033[2J 1\n'; exit 0`)
	_, _, err := paddock("push")
	if err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), "does not understand") {
		t.Errorf("push with a hostile answer = %q, want an error without escape sequences", err)
	}
	vm.SetProfile(`printf '\033[2Jgone' >&2; exit 1`)
	_, _, err = paddock("push")
	if err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), `\x1b[2Jgone`) {
		t.Errorf("push with a hostile error = %q, want it escaped", err)
	}
}

// TestCancelled checks that commands change nothing once they are interrupted.
// Package cmd gives the error that users see.
func TestCancelled(t *testing.T) {
	vm, _ := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, args := range [][]string{{"add"}, {"push"}, {"remove", "app", "--yes"}} {
		if stdout, _, err := clitest.Run(ctx, New(), "", args...); err == nil || stdout != "" {
			t.Errorf("cancelled %q = %v and printed %q, want an error and nothing", args, err, stdout)
		}
	}
	if got := projects(t, vm); len(got) != 0 {
		t.Errorf("a cancelled add left %q", got)
	}
}
