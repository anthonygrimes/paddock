package lima

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseState(t *testing.T) {
	sha := strings.Repeat("a", 40)
	for _, tc := range []struct {
		answer string
		want   ProjectState
		wantOK bool
	}{
		{"absent 1", ProjectState{Git: true}, true},
		{"absent 0", ProjectState{}, true},
		{"present 0 0 - - - - 0 0", ProjectState{Exists: true}, true},
		{
			"present 1 1 2 3 " + sha + " " + sha + " 1 4",
			ProjectState{Git: true, Exists: true, HasCommit: true, UnsavedKnown: true, UnsavedCommits: 2, UnsavedChanges: 3, Tip: sha, Host: sha, Merged: true, Ahead: 4},
			true,
		},
		{"", ProjectState{}, false},
		{"present 1 1", ProjectState{}, false},
		{"present 1 1 -5 0 - - 0 0", ProjectState{}, false},
		{"present 1 1 0 0 --output=/tmp/x - 0 0", ProjectState{}, false},
		{"present 1 1 0 0 - main 0 0", ProjectState{}, false},
		{"present 1 1 0 0 - - 0 x", ProjectState{}, false},
	} {
		got, err := parseState(strings.Fields(tc.answer))
		if got != tc.want || (err == nil) != tc.wantOK {
			t.Errorf("parseState(%q) = %+v, %v, want %+v, ok %v", tc.answer, got, err, tc.want, tc.wantOK)
		}
	}
}

func TestLimitedBuffer(t *testing.T) {
	var b limitedBuffer
	for range 3 {
		if n, err := b.Write(make([]byte, maxGuestOutput/2+1)); n != maxGuestOutput/2+1 || err != nil {
			t.Fatalf("Write() = %d, %v", n, err)
		}
	}
	if b.Len() != maxGuestOutput {
		t.Errorf("Len() = %d, want %d", b.Len(), maxGuestOutput)
	}
}

func TestProjects(t *testing.T) {
	newStub(t, "Welcome!\npaddock: branch my-app refs/heads/\x1b[2Jx\npaddock: branch b~d refs/heads/main\n"+
		"paddock: detached app\npaddock: listed\n", "")
	got, err := client.Projects(t.Context(), "paddock")
	want := []Project{{Name: "app", Detached: true}, {Name: "my-app", Branch: `\x1b[2Jx`}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Projects() = %+v, %v, want %+v", got, err, want)
	}

	newStub(t, "paddock: detached app\n", "")
	if got, err := client.Projects(t.Context(), "paddock"); err == nil {
		t.Errorf("Projects() with a list cut short = %+v, want an error", got)
	}
}

// TestMakeProjectsDir checks that the folder is made, and left alone if it is there.
func TestMakeProjectsDir(t *testing.T) {
	limactl := newStub(t, "", "")
	if err := client.MakeProjectsDir(t.Context(), "paddock"); err != nil {
		t.Fatal(err)
	}
	script := limactl.args()[5]
	home := filepath.Join(t.TempDir(), "a home")
	app := filepath.Join(home, "projects", "app")
	for range 2 {
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append(os.Environ(), "HOME="+home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the script failed: %v\n%s", err, out)
		}
		// This fails unless the folder was made.
		if err := os.Mkdir(app, 0o755); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(app); err != nil {
		t.Errorf("the script removed a project: %v", err)
	}

	newStub(t, "", "exit 1")
	if err := client.MakeProjectsDir(t.Context(), "paddock"); err == nil {
		t.Error("MakeProjectsDir() = nil when limactl fails")
	}
}

// TestUndoScript checks that undoing an add removes only what that add made.
func TestUndoScript(t *testing.T) {
	home := t.TempDir()
	app := filepath.Join(home, "projects", "app")
	building := filepath.Join(home, ".paddock", "adding-mine")
	for _, dir := range []string{filepath.Join(app, ".git"), building} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(app, ".git", "paddock-add"), []byte("theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	undo := func(id string) {
		cmd := exec.Command("sh", "-c", undoScript, "paddock", "app", id)
		cmd.Env = append(os.Environ(), "HOME="+home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("undo %s: %v\n%s", id, err, out)
		}
	}
	undo("mine")
	if _, err := os.Stat(app); err != nil {
		t.Errorf("undo removed another add's project: %v", err)
	}
	if _, err := os.Stat(building); err == nil {
		t.Error("undo left what the add was building")
	}
	undo("theirs")
	if _, err := os.Stat(app); err == nil {
		t.Error("undo left the project it was for")
	}
}
