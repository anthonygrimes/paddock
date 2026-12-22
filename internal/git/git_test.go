package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAvailable(t *testing.T) {
	if err := (Client{}).Available(t.Context()); err != nil {
		t.Errorf("Available() = %v, want nil", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := (Client{}).Available(t.Context()); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Available() without git = %v, want %v", err, ErrNotInstalled)
	}
}

// TestApplePlaceholder checks that macOS's own git only counts if the developer
// tools are installed.
func TestApplePlaceholder(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS has a placeholder")
	}
	for script, want := range map[string]error{"exit 0": nil, "exit 2": ErrNoDeveloperTools} {
		bin := t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "xcode-select"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Dir(applePlaceholder))
		if err := (Client{}).Available(t.Context()); !errors.Is(err, want) {
			t.Errorf("Available() when xcode-select does %q = %v, want %v", script, err, want)
		}
	}
}

// TestIgnoresGitVariables checks that git's own variables, which are set in
// hooks, do not make paddock read another repository.
func TestIgnoresGitVariables(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	t.Setenv("GIT_DIR", "/nowhere")
	if _, err := (Client{}).Open(t.Context(), dir); err != nil {
		t.Errorf("Open() = %v, want nil", err)
	}
	if _, err := (Client{}).Open(t.Context(), t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Errorf("Open() outside a repository = %v, want %v", err, ErrNotRepo)
	}
}
