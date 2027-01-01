package lima

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var client Client

// stub is a limactl on PATH that records how it was run.
type stub struct {
	t   *testing.T
	dir string
}

// newStub returns a limactl that prints stdout and then runs script.
func newStub(t *testing.T, stdout, script string) stub {
	t.Helper()
	s := stub{t: t, dir: t.TempDir()}
	program := "#!/bin/sh\ncd '" + s.dir + "'\nprintf '%s\\0' \"$@\" >args\ncat >stdin\ncat stdout\n" + script + "\n"
	for name, content := range map[string]string{Binary: program, "stdout": stdout} {
		if err := os.WriteFile(filepath.Join(s.dir, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", s.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return s
}

func (s stub) read(name string) string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

// args returns the arguments of the last run.
func (s stub) args() []string {
	s.t.Helper()
	return strings.Split(strings.TrimSuffix(s.read("args"), "\x00"), "\x00")
}

func TestInstanceExists(t *testing.T) {
	for _, tc := range []struct {
		list string
		want bool
	}{
		{"", false},
		{"default\npaddock-old\n", false},
		{"default\npaddock\n", true},
	} {
		limactl := newStub(t, tc.list, "")
		got, err := client.InstanceExists(t.Context(), "paddock")
		if err != nil || got != tc.want {
			t.Errorf("InstanceExists() with list %q = %v, %v, want %v, nil", tc.list, got, err, tc.want)
		}
		if !slices.Equal(limactl.args(), []string{"list", "--quiet"}) {
			t.Errorf("limactl was run with unexpected args %q", limactl.args())
		}
	}
}

func TestCreatePassesTemplateOnStdin(t *testing.T) {
	limactl := newStub(t, "", "")
	if err := client.Create(t.Context(), "paddock", strings.NewReader("cpus: 4\n")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(limactl.args(), []string{"create", "--name=paddock", "--tty=false", "-"}) {
		t.Errorf("limactl was run with unexpected args %q", limactl.args())
	}
	if stdin := limactl.read("stdin"); stdin != "cpus: 4\n" {
		t.Errorf("stdin = %q", stdin)
	}
}

func TestAvailable(t *testing.T) {
	limactl := newStub(t, "", "")
	if err := client.Available(); err != nil {
		t.Errorf("Available() = %v, want nil", err)
	}
	t.Chdir(limactl.dir)
	t.Setenv("PATH", ".")
	if err := client.Available(); !errors.Is(err, ErrNotInstalled) || !errors.Is(err, exec.ErrDot) {
		t.Errorf("Available() with limactl in the current directory = %v, want %v", err, exec.ErrDot)
	}
	t.Setenv("PATH", t.TempDir())
	if err := client.Available(); err != ErrNotInstalled {
		t.Errorf("Available() without limactl = %v, want %v", err, ErrNotInstalled)
	}
}

func TestInstance(t *testing.T) {
	out := `{"name":"paddock","status":"Stopped","dir":"/h/.lima/paddock","vmType":"vz","arch":"aarch64","cpus":4,"memory":8589934592,"disk":42949672960,"sshConfigFile":"/h/.lima/paddock/ssh.config","config":{}}` + "\n"
	limactl := newStub(t, out, "")
	got, err := client.Instance(t.Context(), "paddock")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(limactl.args(), []string{"list", "--json", "paddock"}) {
		t.Errorf("limactl was run with unexpected args %q", limactl.args())
	}
	want := Instance{
		Name:          "paddock",
		VMName:        "paddock",
		Status:        "Stopped",
		Dir:           "/h/.lima/paddock",
		VMType:        "vz",
		Arch:          "aarch64",
		CPUs:          4,
		Memory:        8 << 30,
		Disk:          40 << 30,
		SSHConfigFile: "/h/.lima/paddock/ssh.config",
	}
	if got != want {
		t.Errorf("Instance(%q) = %+v, want %+v", "paddock", got, want)
	}
}

func TestInstanceBadOutput(t *testing.T) {
	newStub(t, "not json", "")
	if _, err := client.Instance(t.Context(), "paddock"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestCapturedCommands(t *testing.T) {
	for _, tc := range []struct {
		call func(Client, context.Context, string) error
		args []string
	}{
		{Client.Start, []string{"start", "--tty=false", "--timeout=20m", "paddock"}},
		{Client.Stop, []string{"stop", "paddock"}},
		{Client.Delete, []string{"delete", "--force", "paddock"}},
		{
			func(c Client, ctx context.Context, name string) error {
				return c.Create(ctx, name, strings.NewReader(""))
			},
			[]string{"create", "--name=paddock", "--tty=false", "-"},
		},
	} {
		limactl := newStub(t, "", "")
		if err := tc.call(client, t.Context(), "paddock"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(limactl.args(), tc.args) {
			t.Errorf("args = %v, want %v", limactl.args(), tc.args)
		}
		newStub(t, "FATA[0001] no good", "exit 1")
		var e *CommandError
		if err := tc.call(client, t.Context(), "paddock"); !errors.As(err, &e) || e.Output != "FATA[0001] no good" {
			t.Errorf("limactl %q: got error %#v, want limactl's output in it", tc.args, err)
		}
	}
}

func TestFailedProvisionStep(t *testing.T) {
	for out, want := range map[string]string{"": "", "installing Go\n": "installing Go"} {
		limactl := newStub(t, out, "")
		got, err := client.FailedProvisionStep(t.Context(), "paddock")
		if err != nil || got != want {
			t.Errorf("FailedProvisionStep() = %q, %v, want %q, nil", got, err, want)
		}
		if args := limactl.args(); len(args) != 7 || !slices.Equal(args[:5], []string{"shell", "--workdir=/", "paddock", "sh", "-c"}) {
			t.Errorf("limactl was run with unexpected args %q", args)
		}
	}
	newStub(t, "", "exit 1")
	if _, err := client.FailedProvisionStep(t.Context(), "paddock"); err == nil {
		t.Error("FailedProvisionStep() = nil error when limactl fails")
	}
}

// TestFailedProvisionStepScript checks that a step that is still running has not
// failed.
func TestFailedProvisionStepScript(t *testing.T) {
	limactl := newStub(t, "", "")
	if _, err := client.FailedProvisionStep(t.Context(), "paddock"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := strings.ReplaceAll(limactl.args()[5], "/run/paddock", dir)
	for _, tc := range []struct{ file, content, want string }{
		{"", "", ""},
		{"provision-step", "installing Go\n", ""},
		{"finished", "", "installing Go\n"},
	} {
		if tc.file != "" {
			if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if out, err := exec.Command("sh", "-c", script).Output(); err != nil || string(out) != tc.want {
			t.Errorf("once there is a file %q, the script printed %q, %v, want %q", tc.file, out, err, tc.want)
		}
	}
}

func TestShellAttachesStreams(t *testing.T) {
	var out strings.Builder
	limactl := newStub(t, "hello", "")
	if err := client.Shell(t.Context(), "paddock", strings.NewReader("ls"), &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if args, stdin := limactl.args(), limactl.read("stdin"); !slices.Equal(args, []string{"shell", "paddock"}) || stdin != "ls" || out.String() != "hello" {
		t.Errorf("args = %v, stdin = %q, stdout = %q", args, stdin, out.String())
	}
}

func TestValidate(t *testing.T) {
	limactl := newStub(t, "", `cp "$3" template`)
	if err := client.Validate(t.Context(), strings.NewReader("cpus: 4\n")); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	args := limactl.args()
	if len(args) != 3 || !slices.Equal(args[:2], []string{"template", "validate"}) {
		t.Fatalf("limactl was run with unexpected args %q", args)
	}
	if got := limactl.read("template"); got != "cpus: 4\n" {
		t.Errorf("Validate() gave limactl %q, want the template", got)
	}
	if _, err := os.Stat(args[2]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Validate() left %s behind", args[2])
	}
}

func TestVersion(t *testing.T) {
	limactl := newStub(t, "limactl version 2.3.1\n", "")
	if got, err := client.Version(t.Context()); err != nil || got != "2.3.1" {
		t.Errorf("Version() = %q, %v, want 2.3.1, nil", got, err)
	}
	if !slices.Equal(limactl.args(), []string{"--version"}) {
		t.Errorf("limactl was run with unexpected args %q", limactl.args())
	}

	newStub(t, "", "echo boom >&2; exit 1")
	var e *CommandError
	if _, err := client.Version(t.Context()); !errors.As(err, &e) || e.Output != "boom" {
		t.Errorf("Version() = %v, want limactl's error", err)
	}
}

// Every method must reach the VM behind a named instance, never one that the
// user made with limactl and that happens to have the instance's name.
func TestNamedInstance(t *testing.T) {
	ctx := t.Context()
	for list, want := range map[string]bool{"dev\npaddock\n": false, "dev\npaddock-dev\n": true} {
		newStub(t, list, "")
		if got, err := client.InstanceExists(ctx, "dev"); err != nil || got != want {
			t.Errorf("InstanceExists(dev) with list %q = %v, %v, want %v, nil", list, got, err, want)
		}
	}

	limactl := newStub(t, `{"name":"paddock-dev","status":"Stopped"}`, "")
	got, err := client.Instance(ctx, "dev")
	if want := (Instance{Name: "dev", VMName: "paddock-dev", Status: "Stopped"}); err != nil || got != want {
		t.Errorf("Instance(dev) = %+v, %v, want %+v, nil", got, err, want)
	}
	if !slices.Contains(limactl.args(), "paddock-dev") {
		t.Errorf("Instance(dev) ran limactl %q, want paddock-dev in it", limactl.args())
	}

	for name, call := range map[string]func() error{
		"Create":          func() error { return client.Create(ctx, "dev", strings.NewReader("")) },
		"Start":           func() error { return client.Start(ctx, "dev") },
		"Stop":            func() error { return client.Stop(ctx, "dev") },
		"Delete":          func() error { return client.Delete(ctx, "dev") },
		"Shell":           func() error { return client.Shell(ctx, "dev", nil, io.Discard, io.Discard) },
		"MakeProjectsDir": func() error { return client.MakeProjectsDir(ctx, "dev") },
		"FailedProvisionStep": func() error {
			_, err := client.FailedProvisionStep(ctx, "dev")
			return err
		},
	} {
		if err := call(); err != nil {
			t.Errorf("%s(dev) = %v, want nil", name, err)
		}
		if !slices.Contains(limactl.args(), "paddock-dev") && !slices.Contains(limactl.args(), "--name=paddock-dev") || slices.Contains(limactl.args(), "dev") {
			t.Errorf("%s(dev) ran limactl %q, want it to name paddock-dev", name, limactl.args())
		}
	}
}

// TestInstances checks that only paddock's own VMs are listed: those with a name
// that a user could give to a command.
func TestInstances(t *testing.T) {
	var out strings.Builder
	for _, name := range []string{"paddock", "default", "paddock-dev", "paddockdev", "paddock-Old", "paddock-paddock", "paddock-paddock-x", "paddock-"} {
		out.WriteString(`{"name":"` + name + `","status":"Stopped"}` + "\n")
	}
	limactl := newStub(t, out.String(), "")
	got, err := client.Instances(t.Context())
	want := []Instance{{Name: "dev", VMName: "paddock-dev", Status: "Stopped"}, {Name: "paddock", VMName: "paddock", Status: "Stopped"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Instances() = %+v, %v, want %+v", got, err, want)
	}
	if !slices.Equal(limactl.args(), []string{"list", "--json"}) {
		t.Errorf("limactl was run with unexpected args %q", limactl.args())
	}

	newStub(t, "", "")
	if got, err := client.Instances(t.Context()); len(got) != 0 || err != nil {
		t.Errorf("Instances() without any = %+v, %v", got, err)
	}
	newStub(t, `{"name":"paddock"}`+"\nnot json", "")
	if got, err := client.Instances(t.Context()); err == nil {
		t.Errorf("Instances() with bad output = %+v, want an error", got)
	}
}

// TestShellStopsPromptly checks that a VM that does not answer cannot hold paddock
// up once it is interrupted.
func TestShellStopsPromptly(t *testing.T) {
	newStub(t, "", "trap '' INT\nsleep 30")
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := client.guest(ctx, "paddock", nil, "true"); err == nil {
		t.Error("guest() = nil, want an error")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("guest() took %v to stop", d)
	}
}
