package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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

func TestIsAncestor(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo, err := Client{}.Init(t.Context(), t.TempDir(), "main", "sha1")
	if err != nil {
		t.Fatal(err)
	}
	commit := func(message string) string {
		t.Helper()
		if _, err := repo.run(t.Context(), "-c", "user.name=a", "-c", "user.email=a@localhost", "commit", "-q", "--allow-empty", "-m", message); err != nil {
			t.Fatal(err)
		}
		hash, err := repo.run(t.Context(), "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
	first, second := commit("first"), commit("second")
	for _, tc := range []struct {
		name, commit, descendant string
		want                     bool
	}{
		{"ancestor", first, second, true},
		{"descendant", second, first, false},
		{"missing", strings.Repeat("1", 40), second, false},
	} {
		if got, err := repo.IsAncestor(t.Context(), tc.commit, tc.descendant); got != tc.want || err != nil {
			t.Errorf("%s: IsAncestor() = %v, %v, want %v, nil", tc.name, got, err, tc.want)
		}
	}

	object := filepath.Join(repo.Root, ".git", "objects", first[:2], first[2:])
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(object, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.IsAncestor(t.Context(), first, second); err == nil {
		t.Errorf("IsAncestor() of a damaged commit = %v, nil, want an error", got)
	}
}
