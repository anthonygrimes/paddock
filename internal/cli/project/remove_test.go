package project

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestRemove(t *testing.T) {
	vm, repo := setup(t)
	mustRun(t, "add")
	copied := vm.Project("app")
	commit(t, copied, "agent", "")
	write(t, copied, "scratch", "")

	items := "  - project \"app\" in instance \"paddock\", with everything in ~/projects/app\n" +
		"  - 1 commit that the host did not send\n" +
		"  - uncommitted changes to 1 file\n" +
		"  - this repository's record of it, refs/paddock/paddock/app/\n"
	if stdout, _ := mustRun(t, "remove", "--preview"); stdout != items {
		t.Errorf("remove --preview printed\n%s\nwant\n%s", stdout, items)
	}
	wantError(t, clierr.ExitUsage, "pass --yes", "paddock project remove app --yes", "remove")
	if !exists(copied) {
		t.Fatal("remove deleted the project without confirmation")
	}

	stdout, stderr := mustRun(t, "remove", "--yes")
	if want := "This will permanently delete:\n" + items + "==> Removing project \"app\"...\n"; stdout != "Removed project \"app\" from instance \"paddock\"\n" || stderr != want {
		t.Errorf("remove --yes printed %q, and to stderr\n%s\nwant\n%s", stdout, stderr, want)
	}
	if exists(copied) {
		t.Error("remove left the project in the VM")
	}
	if got := gitIn(t, repo, "for-each-ref", "refs/paddock"); got != "" {
		t.Errorf("remove left the refs %q", got)
	}
	wantError(t, clierr.ExitNotFound, "has not been added", "paddock project list", "remove", "--yes")
	wantError(t, clierr.ExitNotFound, `no project named "app"`, "paddock project list", "remove", "app", "--yes")
}

func TestRemoveElsewhere(t *testing.T) {
	vm, repo := setup(t)
	mustRun(t, "add")
	t.Chdir(t.TempDir())
	wantError(t, clierr.ExitUsage, "name the project", "paddock project remove <name>", "remove", "--yes")
	mustRun(t, "remove", "app", "--yes")
	if exists(vm.Project("app")) {
		t.Error("remove left the project in the VM")
	}
	// Back in the repository, only its record is left: nothing to confirm.
	t.Chdir(repo)
	mustRun(t, "remove")
	if got := gitIn(t, repo, "for-each-ref", "refs/paddock"); got != "" {
		t.Errorf("remove left the refs %q", got)
	}
}

func TestRemovePrompt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ci       string
		answer   string
		args     []string
		wantAsk  bool
		wantCode int
	}{
		{name: "yes", answer: "y\n", wantAsk: true},
		{name: "no", answer: "n\n", wantAsk: true, wantCode: clierr.ExitConflict},
		{name: "no answer", wantAsk: true, wantCode: clierr.ExitConflict},
		{name: "--yes", args: []string{"--yes"}},
		{name: "JSON", answer: "y\n", args: []string{"--json"}, wantCode: clierr.ExitUsage},
		{name: "--no-input", answer: "y\n", args: []string{"--no-input"}, wantCode: clierr.ExitUsage},
		{name: "CI", ci: "true", answer: "y\n", wantCode: clierr.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vm := limatest.Install(t)
			t.Setenv("CI", tc.ci)
			t.Chdir(t.TempDir())
			if err := os.MkdirAll(vm.Project("app"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := newRemoveCommand(lima.Client{}, func(any) bool { return true })
			_, stderr, err := clitest.Run(context.Background(), cmd, tc.answer, append([]string{"app"}, tc.args...)...)
			if code := clierr.ExitCode(err); code != tc.wantCode {
				t.Errorf("remove = %v (exit code %d), want exit code %d", err, code, tc.wantCode)
			}
			if asked := strings.Contains(stderr, `Remove project "app"? [y/N] `); asked != tc.wantAsk {
				t.Errorf("remove printed %q to stderr, want asked = %v", stderr, tc.wantAsk)
			}
			if _, err := os.Stat(vm.Project("app")); os.IsNotExist(err) != (tc.wantCode == 0) {
				t.Errorf("after remove, the project's folder: %v", err)
			}
		})
	}
}

// TestRemoveUnreadableRepository checks that remove does not delete the project
// and then leave its refs behind without a word.
func TestRemoveUnreadableRepository(t *testing.T) {
	vm, repo := setup(t)
	mustRun(t, "add")
	write(t, repo, ".git/config", "[broken\n")
	wantError(t, clierr.ExitRuntime, "nothing was removed", "", "remove", "app", "--yes")
	if !exists(vm.Project("app")) {
		t.Fatal("remove deleted the project")
	}
	t.Chdir(t.TempDir())
	mustRun(t, "remove", "app", "--yes")
	if exists(vm.Project("app")) {
		t.Error("remove outside the repository left the project in the VM")
	}
}
