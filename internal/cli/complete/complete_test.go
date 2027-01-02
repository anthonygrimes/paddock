package complete_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/cli/instance"
	"github.com/anthonygrimes/paddock/internal/cli/port"
	"github.com/anthonygrimes/paddock/internal/cli/preset"
	"github.com/anthonygrimes/paddock/internal/cli/project"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
	"github.com/spf13/cobra"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

// complete returns what a shell would suggest for the last of args.
func complete(t *testing.T, args ...string) []string {
	t.Helper()
	root := &cobra.Command{Use: "paddock"}
	root.AddCommand(instance.New(), port.New(), preset.New(), project.New())
	stdout, _, err := clitest.Run(t.Context(), root, "", append([]string{cobra.ShellCompNoDescRequestCmd}, args...)...)
	if err != nil {
		t.Fatalf("completing %q = %v", args, err)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if last := lines[len(lines)-1]; last != ":4" { // cobra.ShellCompDirectiveNoFileComp
		t.Errorf("completing %q ends with %q, want no files to be suggested", args, last)
	}
	return lines[:len(lines)-1]
}

func TestCompletion(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	vm := limatest.Install(t)
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	gitIn(t, repo, "branch", "dev")
	t.Chdir(repo)
	if _, _, err := clitest.Run(t.Context(), project.New(), "", "add", "--name", "app"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, vm.Project("app"), "branch", "ai/x")
	gitIn(t, vm.Project("app"), "branch", "bad\u202ename") // not safe to print

	check := func(want []string, args ...string) {
		t.Helper()
		if got := complete(t, args...); !slices.Equal(got, want) {
			t.Errorf("completing %q suggests %q, want %q", args, got, want)
		}
	}
	check([]string{"paddock"}, "instance", "stop", "")
	check(nil, "instance", "stop", "paddock", "")
	check([]string{"paddock"}, "project", "list", "--instance", "")
	check([]string{"dev", "main"}, "project", "push", "--branch", "")
	check([]string{"ai/x", "main"}, "project", "review", "--branch", "")
	check([]string{"app"}, "project", "remove", "")

	check(nil, "preset", "show", "")
	presets := filepath.Join(config, "paddock", "presets")
	if err := os.MkdirAll(presets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(presets, "web.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check([]string{"web"}, "preset", "show", "")
	check(nil, "preset", "remove", "web", "")
	check([]string{"web"}, "instance", "create", "--preset", "")

	vm.InstallSSH()
	if err := os.WriteFile(filepath.Join(vm.Dir(), "1f900bb8"), []byte("live"), 0o600); err != nil {
		t.Fatal(err)
	}
	check([]string{"3000"}, "port", "remove", "")
	check(nil, "port", "remove", "3000", "")
	check(nil, "port", "add", "")
	check(nil, "port", "add", "--host-port", "")

	// There is nowhere to show an error.
	vm.SetStatus("Stopped")
	check(nil, "project", "review", "--branch", "")
	check(nil, "project", "remove", "")
	t.Chdir(t.TempDir())
	check(nil, "project", "push", "--branch", "")
	check(nil, "project", "review", "--branch", "")
}
