package provision

import (
	"bytes"
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/lima"
)

var update = flag.Bool("update", false, "write the golden files anew")

// goldens are the configurations whose templates are kept in testdata, where CI
// checks them with limactl and ShellCheck.
func goldens() map[string]Config {
	with := func(tools ...string) Config {
		c := Default()
		c.Tools = tools
		return c
	}
	all := Default()
	all.Tools = nil
	for _, t := range catalog {
		all.Tools = append(all.Tools, t.ID)
	}
	return map[string]Config{
		"all":    all,
		"none":   with(),
		"java":   with(Java),
		"docker": with("docker"),
	}
}

func TestRender(t *testing.T) {
	for name, c := range goldens() {
		got, err := Render(c)
		if err != nil {
			t.Errorf("Render(%s) = %v, want nil", name, err)
			continue
		}
		path := filepath.Join("testdata", name+".yaml")
		if *update {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("Render(%s) differs from %s; if that is right, run: go test ./internal/provision -update", name, path)
		}
	}
}

// TestRenderIsValid checks the templates with the real limactl.
func TestRenderIsValid(t *testing.T) {
	if _, err := exec.LookPath(lima.Binary); err != nil {
		t.Skip("limactl is not installed")
	}
	for name, c := range goldens() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, err := Render(c)
			if err != nil {
				t.Fatal(err)
			}
			if err := (lima.Client{}).Validate(context.Background(), bytes.NewReader(data)); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}

func TestRenderSizes(t *testing.T) {
	got, err := Render(Config{CPUs: 2, MemoryGiB: 3, DiskGiB: 25})
	if err != nil {
		t.Fatal(err)
	}
	if want := "\ncpus: 2\nmemory: 3GiB\ndisk: 25GiB\n"; !strings.Contains(string(got), want) {
		t.Errorf("Render() = %s\nwant %q in it", got, want)
	}
}

// TestRenderIsolates checks that no choice opens the VM up to the host.
func TestRenderIsolates(t *testing.T) {
	for name, c := range goldens() {
		got, err := Render(c)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"\nmounts: []\n", "\n  forwardAgent: false\n", "\n  hostLoopback: false\n", "\n  ignore: true\n", "\npropagateProxyEnv: false\n"} {
			if !strings.Contains(string(got), want) {
				t.Errorf("Render(%s) does not have %q", name, want)
			}
		}
	}
}

func TestValidate(t *testing.T) {
	change := func(f func(c *Config)) Config {
		c := Default()
		f(&c)
		return c
	}
	for _, tc := range []struct {
		name   string
		config Config
		want   string // a part of the error, or "" for none
	}{
		{"default", Default(), ""},
		{"no tools", change(func(c *Config) { c.Tools = nil }), ""},
		{"no CPUs", change(func(c *Config) { c.CPUs = 0 }), "1 CPU"},
		{"no memory", change(func(c *Config) { c.MemoryGiB = -1 }), "1 GiB"},
		{"small disk", change(func(c *Config) { c.DiskGiB = 9 }), "10 GiB"},
		{"unknown tool", change(func(c *Config) { c.Tools = []string{"cobol"} }), `unknown tool "cobol"`},
		{"twice", change(func(c *Config) { c.Tools = []string{"go", "go"} }), "twice"},
		{"Maven without Java", change(func(c *Config) { c.Tools = []string{"maven"} }), `"maven" needs "java"`},
	} {
		err := tc.config.Validate()
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want %q", tc.name, err, tc.want)
		}
		if _, renderErr := Render(tc.config); (renderErr == nil) != (err == nil) {
			t.Errorf("%s: Render() = %v, want it to fail as Validate does", tc.name, renderErr)
		}
	}
}

// TestCatalog checks what the template and the form take for granted.
func TestCatalog(t *testing.T) {
	var listed int
	for _, category := range Categories {
		listed += len(Tools(category))
	}
	if listed != len(catalog) {
		t.Errorf("the categories have %d tools, want all %d", listed, len(catalog))
	}
	for _, tool := range catalog {
		if (tool.Mise == "") != (tool.Version == "") {
			t.Errorf("%s has only one of Mise and Version", tool.ID)
		}
		if tool.Mise == "" && !strings.Contains(templateText, `.Has "`+tool.ID+`"`) {
			t.Errorf("nothing installs %s", tool.ID)
		}
	}
	if d := Default(); d.Has("codex") || d.Has("pi") || d.Has("antigravity") || !d.Has("claude-code") || !slices.IsSortedFunc(d.Selected(), func(a, b Tool) int {
		return slices.IndexFunc(catalog, func(t Tool) bool { return t.ID == a.ID }) - slices.IndexFunc(catalog, func(t Tool) bool { return t.ID == b.ID })
	}) {
		t.Errorf("Default() selects %q", d.Tools)
	}
}
