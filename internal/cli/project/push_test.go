package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
)

func TestPush(t *testing.T) {
	vm, repo := setup(t)
	copied := vm.Project("app")
	wantError(t, clierr.ExitNotFound, "has not been added", "paddock project add", "push")
	first := gitIn(t, repo, "rev-parse", "HEAD")
	mustRun(t, "add")

	if stdout, _ := mustRun(t, "push"); stdout != "Project \"app\" is already up to date: main at "+first[:7]+"\n" {
		t.Errorf("push of nothing printed %q", stdout)
	}

	second := commit(t, repo, "README", "two\n")
	want := "~ app main: " + first[:7] + " -> " + second[:7] + " (1 commit)\n  " + second[:7] + " change README\n"
	if stdout, _ := mustRun(t, "push", "--preview"); stdout != want {
		t.Errorf("push --preview printed %q, want %q", stdout, want)
	}
	if got := gitIn(t, copied, "rev-parse", "HEAD"); got != first {
		t.Errorf("push --preview moved the VM's branch to %s", got)
	}

	if stdout, _ := mustRun(t, "push"); stdout != "Pushed project \"app\" to instance \"paddock\": main at "+second[:7]+"\n" {
		t.Errorf("push printed %q", stdout)
	}
	if got, _ := os.ReadFile(filepath.Join(copied, "README")); string(got) != "two\n" {
		t.Errorf("README in the VM = %q after push, want the new one", got)
	}
	if got := gitIn(t, repo, "rev-parse", "refs/paddock/paddock/app/sent/main"); got != second {
		t.Errorf("push recorded %s, want %s", got, second)
	}

	// A branch the project does not have yet, and then more commits on it, while
	// another branch is checked out in the VM.
	gitIn(t, repo, "switch", "-q", "-c", "feature/x")
	if stdout, _ := mustRun(t, "push", "-n"); stdout != "+ app feature/x: "+second[:7]+" (new branch)\n" {
		t.Errorf("push -n of a new branch printed %q", stdout)
	}
	mustRun(t, "push")
	third := commit(t, repo, "new", "")
	mustRun(t, "push")
	if got := gitIn(t, copied, "rev-parse", "feature/x"); got != third {
		t.Errorf("feature/x in the VM = %s, want %s", got, third)
	}
	if got := gitIn(t, copied, "symbolic-ref", "HEAD"); got != "refs/heads/main" {
		t.Errorf("push checked out %s in the VM", got)
	}

	// The VM being ahead is fine.
	ahead := commit(t, copied, "agent", "")
	if stdout, _ := mustRun(t, "push", "--branch", "main"); !strings.Contains(stdout, "up to date") || !strings.Contains(stdout, "the instance has 1 commit that") {
		t.Errorf("push to a branch that is ahead printed %q", stdout)
	}
	if got := gitIn(t, copied, "rev-parse", "main"); got != ahead {
		t.Errorf("push moved a branch that was ahead to %s", got)
	}
	if got := projects(t, vm); len(got) != 1 {
		t.Errorf("the VM's projects folder holds %q, want only app", got)
	}
}

func TestPushKeepsWorkInVM(t *testing.T) {
	t.Run("diverged", func(t *testing.T) {
		vm, repo := setup(t)
		copied := vm.Project("app")
		mustRun(t, "add")
		theirs := commit(t, copied, "agent", "")
		ours := commit(t, repo, "README", "two\n")

		wantError(t, clierr.ExitConflict, "has commits that the host's does not", "paddock instance connect", "push", "--preview")
		// Twice, because the first one leaves the new commits in the VM.
		for range 2 {
			wantError(t, clierr.ExitConflict, "git merge host/main", "paddock instance connect", "push")
			if got := gitIn(t, copied, "rev-parse", "main"); got != theirs {
				t.Fatalf("push moved the VM's branch to %s", got)
			}
		}
		if got := gitIn(t, copied, "rev-parse", "host/main"); got != ours {
			t.Errorf("host/main in the VM = %s, want %s", got, ours)
		}
		wantError(t, clierr.ExitConflict, "paddock project reset --branch main", "paddock instance connect", "push")
		// Following the advice works.
		gitIn(t, copied, "merge", "-q", "--no-edit", "host/main")
		if stdout, _ := mustRun(t, "push"); !strings.Contains(stdout, "up to date") {
			t.Errorf("push after merging printed %q", stdout)
		}
	})

	t.Run("uncommitted changes in the way", func(t *testing.T) {
		vm, repo := setup(t)
		copied := vm.Project("app")
		mustRun(t, "add")
		write(t, copied, "README", "agent's\n")
		commit(t, repo, "README", "two\n")
		if _, stderr := mustRun(t, "push", "--preview"); !strings.Contains(stderr, "has uncommitted changes in the instance") {
			t.Errorf("push --preview printed %q to stderr, want a warning", stderr)
		}
		wantError(t, clierr.ExitConflict, "in the way", "paddock instance connect", "push")
		if got, _ := os.ReadFile(filepath.Join(copied, "README")); string(got) != "agent's\n" {
			t.Errorf("README in the VM = %q after a refused push, want it unchanged", got)
		}
	})

	t.Run("another project of that name", func(t *testing.T) {
		vm, repo := setup(t)
		mustRun(t, "add")
		if err := os.RemoveAll(vm.Project("app")); err != nil {
			t.Fatal(err)
		}
		other := vm.Project("app")
		write(t, other, "x", "")
		gitIn(t, other, "init", "-q")
		commit(t, other, "x", "other")
		commit(t, repo, "README", "two\n")
		wantError(t, clierr.ExitConflict, "may be another project", "", "push")
		wantError(t, clierr.ExitConflict, "may be another project", "paddock project remove app", "remove", "--yes")
		if !exists(filepath.Join(other, "x")) {
			t.Error("remove deleted another project")
		}
	})
}
