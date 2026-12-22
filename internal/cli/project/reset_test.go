package project

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
	"github.com/spf13/cobra"
)

// setupAdded returns a repository, which is made the current directory, and the
// project in the VM that it was added as.
func setupAdded(t *testing.T) (vm limatest.VM, repo, work string) {
	t.Helper()
	vm, repo = setup(t)
	write(t, repo, ".gitignore", "cache/\n")
	commitAll(t, repo, "ignore the cache")
	mustRun(t, "add")
	return vm, repo, vm.Project("app")
}

// checkMatches checks that the project is on main at commit, with nothing else.
func checkMatches(t *testing.T, work, commit string) {
	t.Helper()
	if on, at := gitIn(t, work, "symbolic-ref", "HEAD"), gitIn(t, work, "rev-parse", "HEAD"); on != "refs/heads/main" || at != commit {
		t.Errorf("the project is on %s at %s, want main at %s", on, at, commit)
	}
	if status := gitIn(t, work, "status", "--porcelain"); status != "" {
		t.Errorf("the project still has changes:\n%s", status)
	}
}

func TestReset(t *testing.T) {
	_, repo, work := setupAdded(t)
	first := gitIn(t, repo, "rev-parse", "HEAD")
	if stdout, _ := mustRun(t, "reset"); !strings.Contains(stdout, "already matches: main at "+first[:7]) {
		t.Errorf("reset of nothing printed %q", stdout)
	}

	// Work that was accepted, but then not merged.
	accepted := commit(t, work, "agent", "x\n")
	mustRun(t, "pull", "--commit", accepted)
	gitIn(t, repo, "branch", "-q", "-D", "paddock/main")
	second := commit(t, repo, "README", "two\n") // so that they diverge
	write(t, work, "README", "agent's\n")
	write(t, work, "staged", "x\n")
	gitIn(t, work, "add", "staged")
	write(t, work, "new/file", "x\n")
	write(t, work, "cache/keep", "x\n")
	write(t, work, "nested/file", "x\n")
	gitIn(t, filepath.Join(work, "nested"), "init", "-q")
	gitIn(t, work, "branch", "other")

	stdout, _ := mustRun(t, "reset", "--preview")
	for _, want := range []string{
		"take away 1 commit that", accepted[:7] + " change agent", "uncommitted changes to 4 files", "M README", "?? new/",
		"move main: " + accepted[:7] + " -> " + second[:7],
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("reset --preview printed %q, want %q in it", stdout, want)
		}
	}
	wantError(t, clierr.ExitUsage, "pass --yes", "paddock project reset --yes", "reset")
	wantError(t, clierr.ExitUsage, "pass --yes", "paddock project reset --yes --branch main", "reset", "--json", "--branch", "main")
	terminal := func() *cobra.Command { return newResetCommand(lima.Client{}, func(any) bool { return true }) }
	if _, _, err := clitest.Run(context.Background(), terminal(), "n\n"); clierr.ExitCode(err) != clierr.ExitConflict {
		t.Errorf("answering no = %v, want a conflict", err)
	}
	if got := gitIn(t, work, "rev-parse", "main"); got != accepted {
		t.Fatalf("a reset that was not confirmed moved main to %s", got)
	}

	stdout, stderr, err := clitest.Run(context.Background(), terminal(), "y\n")
	if err != nil || stdout != "Reset project \"app\" in instance \"paddock\": main at "+second[:7]+"\n" || !strings.Contains(stderr, "git for-each-ref refs/paddock/backup/") {
		t.Fatalf("reset = %v and printed %q and %q", err, stdout, stderr)
	}
	checkMatches(t, work, second)
	if _, err := os.Stat(filepath.Join(work, "cache/keep")); err != nil {
		t.Errorf("reset deleted an ignored file: %v", err)
	}
	if got := gitIn(t, work, "for-each-ref", "--format=%(objectname)", "refs/paddock/backup/"); got != accepted {
		t.Errorf("the backup has %q, want %s", got, accepted)
	}
	if got := gitIn(t, work, "rev-parse", "other"); got != accepted {
		t.Errorf("reset moved another branch to %s", got)
	}

	// If the work comes back it is reviewed again.
	if stdout, _ := mustRun(t, "review", "--branch", "other"); !strings.Contains(stdout, "change agent") {
		t.Errorf("review of accepted work that was reset printed %q, want it shown", stdout)
	}
}

func TestResetSwitchesBranch(t *testing.T) {
	_, repo, work := setupAdded(t)
	first := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, work, "switch", "-q", "-c", "ai/x")
	tip := commit(t, work, "agent", "")
	// Nothing is lost, so there is no need to ask.
	_, stderr := mustRun(t, "reset")
	if !strings.Contains(stderr, "switch branch: ai/x -> main") || strings.Contains(stderr, "for-each-ref") {
		t.Errorf("reset printed %q", stderr)
	}
	checkMatches(t, work, first)
	if got := gitIn(t, work, "rev-parse", "ai/x"); got != tip {
		t.Errorf("reset moved ai/x to %s", got)
	}

	// The commits of a detached HEAD are kept, also when main is there too.
	gitIn(t, work, "switch", "-q", "--detach")
	detached := commit(t, work, "detached", "")
	gitIn(t, work, "branch", "-f", "main")
	var res resetResult
	stdout, stderr := mustRun(t, "reset", "--yes", "--json")
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || stderr != "" || res.Outcome != "reset" || res.Lost.Commits != 1 || res.Backup == "" {
		t.Errorf("reset --json printed %q and %q", stdout, stderr)
	}
	checkMatches(t, work, first)
	if got := gitIn(t, work, "for-each-ref", "--format=%(objectname)", res.Backup); got != detached {
		t.Errorf("the backup has %q, want %s", got, detached)
	}
}

func TestResetUnfinishedWork(t *testing.T) {
	_, repo, work := setupAdded(t)
	base := gitIn(t, repo, "rev-parse", "HEAD")
	for _, operation := range []string{"merge", "rebase"} {
		gitIn(t, work, "switch", "-q", "-C", "side", base)
		commit(t, work, "README", "side\n")
		gitIn(t, work, "switch", "-q", "main")
		commit(t, work, "README", "main\n")
		cmd := exec.Command("git", operation, "side")
		cmd.Dir = work
		if cmd.Run() == nil {
			t.Fatalf("%s did not conflict", operation)
		}
		mustRun(t, "reset", "--yes")
		checkMatches(t, work, base)
		if status := gitIn(t, work, "status"); strings.Contains(status, "rebas") || strings.Contains(status, "merg") {
			t.Errorf("after a %s, reset left:\n%s", operation, status)
		}
	}
}

func TestResetRefusals(t *testing.T) {
	vm, _, work := setupAdded(t)
	tip := commit(t, work, "agent", "")
	// The project changes after paddock looked at it.
	vm.Before("reset", `[ "$9" = - ] || echo x >'`+filepath.Join(work, "later")+`'`)
	wantError(t, clierr.ExitConflict, "in the meantime", "paddock project reset", "reset", "--yes")
	vm.SetProfile("")
	if _, err := os.Stat(filepath.Join(work, "later")); err != nil || gitIn(t, work, "rev-parse", "main") != tip {
		t.Errorf("a refused reset changed the project (%v)", err)
	}

	gitIn(t, work, "switch", "-q", "-c", "ai/x")
	gitIn(t, work, "worktree", "add", "-q", filepath.Join(t.TempDir(), "tree"), "main")
	wantError(t, clierr.ExitConflict, "git worktree remove", "paddock instance connect", "reset", "--yes")
	if _, err := os.Stat(filepath.Join(work, "later")); err != nil {
		t.Errorf("a refused reset deleted a file: %v", err)
	}
	wantError(t, clierr.ExitUsage, "is empty", "project reset --help", "reset", "--branch", "")
}
