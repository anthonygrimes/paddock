package preset

import (
	"os"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/provision"
)

func always(any) bool { return true }
func never(any) bool  { return false }

// usePresets gives the test presets of its own: "web", and "bad", which is damaged.
func usePresets(t *testing.T) preset.Store {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := preset.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("web", provision.Config{CPUs: 1, MemoryGiB: 4, DiskGiB: 20, Tools: []string{"node", "codex"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path("bad"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestList(t *testing.T) {
	store := usePresets(t)
	stdout, _, err := clitest.Run(t.Context(), newListCommand(never), "")
	if want := "bad  (unreadable)\nweb  1 CPU, 4 GiB memory, 20 GiB disk  Node.js, Codex\n"; err != nil || stdout != want {
		t.Errorf("list = %v and printed %q, want nil and %q", err, stdout, want)
	}
	stdout, _, err = clitest.Run(t.Context(), newListCommand(always), "")
	if want := "NAME  SIZE                              TOOLS\nbad   (unreadable)\nweb   1 CPU, 4 GiB memory, 20 GiB disk  Node.js, Codex\n"; err != nil || stdout != want {
		t.Errorf("list at a terminal = %v and printed\n%s\nwant\n%s", err, stdout, want)
	}
	stdout, _, err = clitest.Run(t.Context(), newListCommand(never), "", "--json")
	want := `{"presets":[{"name":"bad","path":"` + store.Path("bad") + `","error":"it has version 0, but this paddock reads version 1"},` +
		`{"name":"web","path":"` + store.Path("web") + `","cpus":1,"memory_gib":4,"disk_gib":20,"tools":["node","codex"]}]}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("list --json = %v and printed %q, want nil and %q", err, stdout, want)
	}
}

func TestToolNames(t *testing.T) {
	if got := toolNames(provision.Config{}); got != "none" {
		t.Errorf("toolNames of no tools = %q, want none", got)
	}
}

func TestListEmpty(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const want = "No presets found.\nHint: run \"paddock instance create\" first; it offers to save your answers as a preset\n"
	if stdout, stderr, err := clitest.Run(t.Context(), newListCommand(always), ""); err != nil || stdout != "" || stderr != want {
		t.Errorf("list = %v and printed %q, and %q to stderr", err, stdout, stderr)
	}
	if stdout, stderr, err := clitest.Run(t.Context(), newListCommand(never), "", "--json"); err != nil || stdout != `{"presets":[]}`+"\n" || stderr != "" {
		t.Errorf("list --json = %v and printed %q, and %q to stderr", err, stdout, stderr)
	}
}

func TestShow(t *testing.T) {
	store := usePresets(t)
	stdout, _, err := clitest.Run(t.Context(), newShowCommand(), "", "web")
	if want := "1 CPU, 4 GiB memory, 20 GiB disk\nLanguages: Node.js\nAI tooling: Codex\n"; err != nil || stdout != want {
		t.Errorf("show = %v and printed %q, want nil and %q", err, stdout, want)
	}
	stdout, _, err = clitest.Run(t.Context(), newShowCommand(), "", "web", "--json")
	want := `{"preset":{"name":"web","path":"` + store.Path("web") + `","cpus":1,"memory_gib":4,"disk_gib":20,"tools":["node","codex"]}}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("show --json = %v and printed %q, want nil and %q", err, stdout, want)
	}
	for name, code := range map[string]int{"nope": clierr.ExitNotFound, "bad": clierr.ExitRuntime, "../web": clierr.ExitUsage} {
		if _, _, err := clitest.Run(t.Context(), newShowCommand(), "", name); clierr.ExitCode(err) != code {
			t.Errorf("show %s = %v, want exit code %d", name, err, code)
		}
	}
	for _, args := range [][]string{{}, {"web", "bad"}} {
		if _, _, err := clitest.Run(t.Context(), newShowCommand(), "", args...); clierr.ExitCode(err) != clierr.ExitUsage {
			t.Errorf("show %q = %v, want a usage error", args, err)
		}
	}
}

func TestRemove(t *testing.T) {
	for _, tc := range []struct {
		name       string
		isTerminal func(any) bool
		stdin      string
		args       []string
		wantCode   int
		wantStdout string
	}{
		{"confirmed", always, "y\n", []string{"web"}, clierr.ExitOK, "Deleted preset \"web\"\n"},
		{"declined", always, "\n", []string{"web"}, clierr.ExitConflict, ""},
		{"nobody to ask", never, "y\n", []string{"web"}, clierr.ExitUsage, ""},
		{"no input", always, "y\n", []string{"web", "--no-input"}, clierr.ExitUsage, ""},
		{"yes", never, "", []string{"web", "--yes"}, clierr.ExitOK, "Deleted preset \"web\"\n"},
		{"damaged", never, "", []string{"bad", "--yes"}, clierr.ExitOK, "Deleted preset \"bad\"\n"},
		{"missing", always, "y\n", []string{"nope"}, clierr.ExitNotFound, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := usePresets(t)
			stdout, _, err := clitest.Run(t.Context(), newRemoveCommand(tc.isTerminal), tc.stdin, tc.args...)
			if clierr.ExitCode(err) != tc.wantCode || stdout != tc.wantStdout {
				t.Errorf("remove %q = %v and printed %q, want exit code %d and %q", tc.args, err, stdout, tc.wantCode, tc.wantStdout)
			}
			names, err := store.Names()
			if kept := len(names) == 2; err != nil || kept != (tc.wantCode != clierr.ExitOK) {
				t.Errorf("remove %q left %q, %v", tc.args, names, err)
			}
		})
	}

	store := usePresets(t)
	stdout, stderr, err := clitest.Run(t.Context(), newRemoveCommand(always), "", "web", "--yes", "--json")
	if want := `{"outcome":"removed","preset":{"name":"web","path":"` + store.Path("web") + `"}}` + "\n"; err != nil || stdout != want || stderr != "" {
		t.Errorf("remove --json = %v and printed %q, and %q to stderr, want %q", err, stdout, stderr, want)
	}
}
