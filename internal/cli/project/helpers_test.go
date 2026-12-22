package project

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

// These tests run the commands with real git and the real guest scripts, in a
// folder that stands in for the VM.

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commit writes a file in the repository dir and commits everything there.
func commit(t *testing.T, dir, name, content string) string {
	t.Helper()
	write(t, dir, name, content)
	return commitAll(t, dir, "change "+name)
}

// commitAll commits everything in the repository dir, even if nothing changed.
func commitAll(t *testing.T, dir, message string) string {
	t.Helper()
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", message)
	return gitIn(t, dir, "rev-parse", "HEAD")
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// setup returns a VM and a repository called app with one commit on main, which
// is made the current directory.
func setup(t *testing.T) (vm limatest.VM, repo string) {
	t.Helper()
	vm = limatest.Install(t)
	t.Setenv("CI", "")
	repo = filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q")
	commit(t, repo, "README", "one\n")
	t.Chdir(repo)
	return vm, repo
}

func paddock(args ...string) (stdout, stderr string, err error) {
	return clitest.Run(context.Background(), New(), "", args...)
}

func mustRun(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	stdout, stderr, err := paddock(args...)
	if err != nil {
		t.Fatalf("project %q = %v, want nil", args, err)
	}
	return stdout, stderr
}

// wantError checks that the command fails with code, says msg, suggests run, and
// prints nothing to stdout.
func wantError(t *testing.T, code int, msg, run string, args ...string) {
	t.Helper()
	stdout, _, err := paddock(args...)
	var e *clierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("project %q = %v, want a *clierr.Error", args, err)
	}
	if e.Code != code || !strings.Contains(e.Error(), msg) || e.Run != run || stdout != "" {
		t.Errorf("project %q = %q (exit code %d, run %q) and printed %q, want %q in it (%d, %q) and nothing",
			args, e, e.Code, e.Run, stdout, msg, code, run)
	}
}

// projects returns what is in the VM's projects folder, hidden files included.
func projects(t *testing.T, vm limatest.VM) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(vm.Home, "projects"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// inProgress returns what adds and pushes left behind in the VM.
func inProgress(t *testing.T, vm limatest.VM) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(vm.Home, ".paddock"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return entries
}

// cancelOn returns a context that is cancelled once there is a file at path.
func cancelOn(t *testing.T, path string) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for ctx.Err() == nil {
			if exists(path) {
				cancel()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return ctx
}
