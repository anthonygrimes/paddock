package project

import (
	"context"
	"os"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestList(t *testing.T) {
	vm, repo := setup(t)
	if stdout, stderr := mustRun(t, "list"); stdout != "" || stderr != "" {
		t.Errorf("list of nothing printed %q, and %q to stderr, want nothing", stdout, stderr)
	}
	if stdout, _ := mustRun(t, "list", "--json"); stdout != `{"projects":[]}`+"\n" {
		t.Errorf("list --json of nothing printed %q", stdout)
	}

	mustRun(t, "add")
	gitIn(t, vm.Project("app"), "switch", "-q", "-c", "ai/login") // not a branch of the host's
	for _, name := range []string{"loose", "damaged", "not ours"} {
		if err := os.MkdirAll(vm.Project(name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, vm.Home, "clone", "-q", repo, vm.Project("loose"))
	gitIn(t, vm.Project("loose"), "checkout", "-q", "--detach")

	if stdout, _ := mustRun(t, "list"); stdout != "app      ai/login\ndamaged  (unknown)\nloose    (detached)\n" {
		t.Errorf("list printed\n%s", stdout)
	}
	stdout, _, err := clitest.Run(t.Context(), newListCommand(lima.Client{}, func(any) bool { return true }), "")
	if want := "NAME     BRANCH\napp      ai/login\ndamaged  (unknown)\nloose    (detached)\n"; err != nil || stdout != want {
		t.Errorf("list at a terminal = %v and printed\n%s\nwant\n%s", err, stdout, want)
	}
	want := `{"projects":[{"name":"app","instance":"paddock","path":"~/projects/app","branch":"ai/login","detached":false},` +
		`{"name":"damaged","instance":"paddock","path":"~/projects/damaged","detached":false},` +
		`{"name":"loose","instance":"paddock","path":"~/projects/loose","detached":true}]}` + "\n"
	if stdout, _ := mustRun(t, "list", "--json"); stdout != want {
		t.Errorf("list --json printed\n%s\nwant\n%s", stdout, want)
	}

	wantError(t, clierr.ExitUsage, "takes no arguments", "project list --help", "list", "app")
	vm.SetStatus("Stopped")
	wantError(t, clierr.ExitConflict, "is not running", "paddock instance start", "list")
}

func TestListEmptyAtTerminal(t *testing.T) {
	limatest.Install(t)
	cmd := newListCommand(lima.Client{}, func(any) bool { return true })
	stdout, stderr, err := clitest.Run(context.Background(), cmd, "")
	if want := "No projects found in instance \"paddock\".\nHint: run \"paddock project add\" in a git repository to add one\n"; err != nil || stdout != "" || stderr != want {
		t.Errorf("list = %v and printed %q, and %q to stderr, want nil, nothing and %q", err, stdout, stderr, want)
	}
}
