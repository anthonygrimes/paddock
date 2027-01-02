package instance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/provision"
)

// neverAsk is the form for when there is nobody to fill it in.
func neverAsk(context.Context, string, io.Reader, io.Writer) (answers, error) {
	return answers{}, errors.New("the form was shown")
}

// answer returns a form that is filled in with a.
func answer(a answers) asker {
	return func(context.Context, string, io.Reader, io.Writer) (answers, error) { return a, nil }
}

// runCreate runs create with no terminal attached.
func runCreate(f *limatest.Fake, stdin string, args ...string) (stdout, stderr string, err error) {
	return clitest.Run(context.Background(), newCreateCommand(f, never, neverAsk), stdin, args...)
}

// small is the configuration in the preset that usePresets saves.
var small = provision.Config{CPUs: 2, MemoryGiB: 4, DiskGiB: 20, Tools: []string{"go"}}

// usePresets gives the test presets of its own, with one called "web".
func usePresets(t *testing.T) preset.Store {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := preset.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("web", small); err != nil {
		t.Fatal(err)
	}
	return store
}

func rendered(t *testing.T, c provision.Config) string {
	t.Helper()
	data, err := provision.Render(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreate(t *testing.T) {
	usePresets(t)
	const (
		summary  = "Created instance \"paddock\": 4 CPUs, 8 GiB memory, 40 GiB disk (vz, aarch64)\n"
		creating = "==> Creating instance \"paddock\" from preset \"web\"...\n"
		deleting = "==> Deleting existing instance \"paddock\"...\n"
		warning  = "This will permanently delete:\n" +
			"  - the Lima VM \"paddock\" (Running)\n" +
			"  - its disk and all data in it, including any projects\n"
		instance = `"instance":{"name":"paddock","vm_name":"paddock","status":"Stopped","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960,"preset":"web"},"next":"paddock instance start"}` + "\n"
	)
	for _, tc := range []struct {
		name       string
		client     *limatest.Fake
		args       []string
		wantStdout string
		wantStderr string
		wantCalls  []string
	}{
		{
			name:       "no instance",
			client:     &limatest.Fake{},
			wantStdout: summary,
			wantStderr: creating,
			wantCalls:  []string{"Create"},
		},
		{
			name:       "JSON",
			client:     &limatest.Fake{},
			args:       []string{"--json"},
			wantStdout: `{"outcome":"created","template":"preset","preset":"web",` + instance,
			wantCalls:  []string{"Create"},
		},
		{
			name:       "overwrite",
			client:     limatest.New(lima.StatusRunning),
			args:       []string{"--overwrite", "--confirm", "paddock"},
			wantStdout: summary,
			wantStderr: warning + deleting + creating,
			wantCalls:  []string{"Delete", "Create"},
		},
		{
			name:       "overwrite as JSON",
			client:     limatest.New(lima.StatusRunning),
			args:       []string{"--overwrite", "--confirm=paddock", "--json"},
			wantStdout: `{"outcome":"replaced","template":"preset","preset":"web",` + instance,
			wantCalls:  []string{"Delete", "Create"},
		},
		{
			name:       "overwrite without an instance needs no confirmation",
			client:     &limatest.Fake{},
			args:       []string{"--overwrite", "--json"},
			wantStdout: `{"outcome":"created","template":"preset","preset":"web",` + instance,
			wantCalls:  []string{"Create"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := runCreate(tc.client, "", append(tc.args, "--preset", "web")...)
			if err != nil {
				t.Fatalf("create %q = %v, want nil", tc.args, err)
			}
			if stdout != tc.wantStdout {
				t.Errorf("create %q printed %q, want %q", tc.args, stdout, tc.wantStdout)
			}
			if stderr != tc.wantStderr {
				t.Errorf("create %q printed %q to stderr, want %q", tc.args, stderr, tc.wantStderr)
			}
			if !slices.Equal(tc.client.Calls, tc.wantCalls) {
				t.Errorf("create %q called %q, want %q", tc.args, tc.client.Calls, tc.wantCalls)
			}
			if want := rendered(t, small); tc.client.Template != want {
				t.Errorf("create %q used template %q, want %q", tc.args, tc.client.Template, want)
			}
		})
	}
}

func TestCreateCustomTemplate(t *testing.T) {
	const template = "cpus: 2\n"
	path := filepath.Join(t.TempDir(), "custom.yaml")
	if err := os.WriteFile(path, []byte(template), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{path, "-"} {
		f := &limatest.Fake{}
		if _, _, err := runCreate(f, template, "--template", arg); err != nil {
			t.Errorf("create --template %s = %v, want nil", arg, err)
		}
		if f.Template != template {
			t.Errorf("create --template %s used template %q, want %q", arg, f.Template, template)
		}
	}
}

// Every error here must leave an existing instance alone.
func TestCreateErrors(t *testing.T) {
	store := usePresets(t)
	if err := os.WriteFile(store.Path("bad"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "nope.yaml")
	invalid := map[string]error{"Validate": &lima.CommandError{Output: "bad", Err: errors.New("exit status 1")}}

	for _, tc := range []struct {
		name     string
		client   *limatest.Fake
		stdin    string
		args     []string
		wantCode int
		wantRun  string
	}{
		{
			name:     "named instance exists",
			client:   limatest.NewNamed("dev", "Running"),
			args:     []string{"dev"},
			wantCode: clierr.ExitConflict,
			wantRun:  "paddock instance create dev --overwrite",
		},
		{
			name:     "named without confirmation",
			client:   limatest.NewNamed("dev", "Running"),
			args:     []string{"dev", "--overwrite", "--preset", "web"},
			wantCode: clierr.ExitUsage,
			wantRun:  "paddock instance create dev --overwrite --confirm dev --preset web",
		},
		{
			name:     "confirms the default instead of the named",
			client:   limatest.NewNamed("dev", "Running"),
			args:     []string{"dev", "--overwrite", "--confirm", "paddock"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "invalid name",
			client:   &limatest.Fake{},
			args:     []string{"Dev"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "no Lima",
			client:   &limatest.Fake{Errs: map[string]error{"Available": lima.ErrNotInstalled}},
			wantCode: clierr.ExitConflict,
		},
		{
			name:     "old Lima",
			client:   &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, LimaVersion: "2.2.9"},
			args:     []string{"--overwrite", "--confirm", "paddock"},
			wantCode: clierr.ExitConflict,
		},
		{
			name:     "instance exists",
			client:   limatest.New(lima.StatusRunning),
			wantCode: clierr.ExitConflict,
			wantRun:  "paddock instance create --overwrite",
		},
		{
			name:     "overwrite without confirmation",
			client:   limatest.New(lima.StatusRunning),
			stdin:    "paddock\n", // not a terminal, so not an answer
			args:     []string{"--overwrite", "--preset", "web"},
			wantCode: clierr.ExitUsage,
			wantRun:  "paddock instance create --overwrite --confirm paddock --preset web",
		},
		{
			name:     "nobody to ask",
			client:   &limatest.Fake{},
			wantCode: clierr.ExitUsage,
			wantRun:  "paddock instance create --preset <name>",
		},
		{
			name:     "nobody to ask what to overwrite with",
			client:   limatest.NewNamed("dev", "Running"),
			args:     []string{"dev", "--overwrite", "--confirm", "dev"},
			wantCode: clierr.ExitUsage,
			wantRun:  "paddock instance create dev --preset <name>",
		},
		{
			name:     "preset and template",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--overwrite", "--confirm", "paddock", "--preset", "web", "--template", "-"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "missing preset",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--overwrite", "--confirm", "paddock", "--preset", "nope"},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock preset list",
		},
		{
			name:     "damaged preset",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--overwrite", "--confirm", "paddock", "--preset", "bad"},
			wantCode: clierr.ExitRuntime,
			wantRun:  "paddock preset remove bad",
		},
		{
			name:     "invalid preset name",
			client:   &limatest.Fake{},
			args:     []string{"--preset", "../web"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "empty preset name",
			client:   &limatest.Fake{},
			args:     []string{"--preset="},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "empty template path",
			client:   &limatest.Fake{},
			args:     []string{"--template="},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "wrong name",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--overwrite", "--confirm", "other"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "empty name",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--overwrite", "--confirm=", "--template", "-"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
		{
			name:     "confirm without overwrite",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--confirm", "paddock"},
			wantCode: clierr.ExitConflict,
			wantRun:  "paddock instance create --overwrite",
		},
		{
			name:     "missing template",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"--overwrite", "--confirm", "paddock", "--template", missing},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create --template <path>",
		},
		{
			name:     "empty template",
			client:   limatest.New(lima.StatusRunning),
			stdin:    "  \n",
			args:     []string{"--overwrite", "--confirm", "paddock", "--template", "-"},
			wantCode: clierr.ExitUsage,
			wantRun:  "paddock instance create --template <path>",
		},
		{
			name:     "invalid template",
			client:   &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, Errs: invalid},
			stdin:    "cpus: [bad\n",
			args:     []string{"--overwrite", "--confirm", "paddock", "--template", "-"},
			wantCode: clierr.ExitUsage,
		},
		{
			name:     "arguments",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"extra", "more"},
			wantCode: clierr.ExitUsage,
			wantRun:  "create --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := runCreate(tc.client, tc.stdin, tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("create %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun {
				t.Errorf("create %q = %#v, want code %d and run %q", tc.args, e, tc.wantCode, tc.wantRun)
			}
			if tc.client.Called("Delete") || tc.client.Called("Create") {
				t.Errorf("create %q called %q, want nothing changed", tc.args, tc.client.Calls)
			}
		})
	}
}

func TestCreateUnreadableTemplate(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	path := filepath.Join(t.TempDir(), "secret.yaml")
	if err := os.WriteFile(path, []byte("cpus: 1\n"), 0); err != nil {
		t.Fatal(err)
	}
	f := limatest.New(lima.StatusRunning)
	_, _, err := runCreate(f, "", "--overwrite", "--confirm", "paddock", "--template", path)
	if clierr.ExitCode(err) != clierr.ExitAuth || len(f.Calls) > 0 {
		t.Errorf("create = %v and called %q, want exit code %d and nothing changed", err, f.Calls, clierr.ExitAuth)
	}
}

func TestCreateOverwritePrompt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		errs     map[string]error
		answer   string
		wantVM   string
		wantCode int
	}{
		{name: "the name", answer: "paddock\n", wantVM: `the Lima VM "paddock" (Running)`, wantCode: clierr.ExitOK},
		{name: "yes is not enough", answer: "yes\n", wantVM: `the Lima VM "paddock" (Running)`, wantCode: clierr.ExitConflict},
		{name: "status unknown", errs: map[string]error{"Instance": errors.New("boom")}, answer: "paddock\n", wantVM: `the instance "paddock"`, wantCode: clierr.ExitOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := limatest.New(lima.StatusRunning)
			f.Errs = tc.errs
			_, stderr, err := clitest.Run(context.Background(), newCreateCommand(f, always, answer(answers{config: small})), tc.answer, "--overwrite")
			if code := clierr.ExitCode(err); code != tc.wantCode {
				t.Errorf("create --overwrite answered %q = %v (exit code %d), want exit code %d", tc.answer, err, code, tc.wantCode)
			}
			want := "This will permanently delete:\n  - " + tc.wantVM + "\n" +
				"  - its disk and all data in it, including any projects\n" +
				`Type "paddock" to confirm: `
			if !strings.HasPrefix(stderr, want) {
				t.Errorf("create --overwrite printed %q to stderr, want it to start with %q", stderr, want)
			}
			if got, want := f.Called("Delete"), tc.wantCode == clierr.ExitOK; got != want {
				t.Errorf("create --overwrite answered %q: deleted = %v, want %v", tc.answer, got, want)
			}
		})
	}
}

// A failure with a template that paddock made is paddock's fault; with the user's own
// template, it is most likely theirs.
func TestCreateFailure(t *testing.T) {
	usePresets(t)
	for _, tc := range []struct {
		name       string
		args       []string
		deleteErr  error
		wantReport bool
	}{
		{name: "preset", args: []string{"--preset", "web"}, wantReport: true},
		{name: "own template", args: []string{"--template", "-"}},
		{name: "rollback fails", args: []string{"--preset", "web", "--json"}, deleteErr: errors.New("stuck"), wantReport: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boom := errors.New("boom")
			f := &limatest.Fake{LeavesVM: true, Errs: map[string]error{"Create": boom, "Delete": tc.deleteErr}}
			_, stderr, err := runCreate(f, "cpus: 1\n", tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("create %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != clierr.ExitRuntime || e.Report != tc.wantReport || !errors.Is(err, boom) {
				t.Errorf("create %q = %#v, want code %d, report %v and cause %v", tc.args, e, clierr.ExitRuntime, tc.wantReport, boom)
			}
			if !f.Called("Delete") {
				t.Errorf("create %q did not remove the partly created instance", tc.args)
			}
			if tc.deleteErr != nil {
				if !errors.Is(err, tc.deleteErr) {
					t.Errorf("create %q = %v, want it to include %v", tc.args, err, tc.deleteErr)
				}
				if stderr != "" {
					t.Errorf("create %q printed %q to stderr, want nothing under --json", tc.args, stderr)
				}
			}
		})
	}
}

func TestCreateInterrupted(t *testing.T) {
	usePresets(t)
	cause := errors.New("interrupted")
	ctx, cancel := context.WithCancelCause(context.Background())
	f := &limatest.Fake{
		LeavesVM: true,
		Errs:     map[string]error{"Create": errors.New("signal: interrupt")},
		OnCall:   func(string) { cancel(cause) },
	}
	_, _, err := clitest.Run(ctx, newCreateCommand(f, never, neverAsk), "", "--preset", "web")
	if !errors.Is(err, cause) {
		t.Errorf("create = %v, want %v", err, cause)
	}
	if f.VM != nil {
		t.Error("create left the partly created instance behind")
	}
}

func TestCreateSucceedsWithoutDetails(t *testing.T) {
	usePresets(t)
	for _, tc := range []struct {
		name       string
		args       []string
		wantStderr string // a part of it, or empty for nothing at all
	}{
		{name: "text", wantStderr: "Warning: created paddock, but could not read its details"},
		{name: "JSON", args: []string{"--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &limatest.Fake{Errs: map[string]error{"Instance": errors.New("list failed")}}
			stdout, stderr, err := runCreate(f, "", append(tc.args, "--preset", "web")...)
			if err != nil {
				t.Fatalf("create %q = %v, want nil", tc.args, err)
			}
			if f.Called("Delete") {
				t.Errorf("create %q rolled back an instance it created", tc.args)
			}
			if tc.wantStderr == "" {
				if !json.Valid([]byte(stdout)) || stderr != "" {
					t.Errorf("create %q printed %q, and %q to stderr, want only JSON on stdout", tc.args, stdout, stderr)
				}
			} else if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("create %q printed %q to stderr, want %q in it", tc.args, stderr, tc.wantStderr)
			}
		})
	}
}

func TestCreateFromForm(t *testing.T) {
	store := usePresets(t)
	create := func(f *limatest.Fake, ask asker, stdin string, args ...string) (stderr string, err error) {
		t.Helper()
		_, stderr, err = clitest.Run(context.Background(), newCreateCommand(f, always, ask), stdin, args...)
		return stderr, err
	}

	f := &limatest.Fake{}
	stderr, err := create(f, answer(answers{config: small}), "")
	if want := "==> Creating instance \"paddock\"...\n"; err != nil || !strings.HasPrefix(stderr, want) {
		t.Errorf("create = %v and printed %q to stderr, want nil and %q first", err, stderr, want)
	}
	if want := rendered(t, small); f.Template != want {
		t.Errorf("create used template %q, want %q", f.Template, want)
	}

	// What is saved can be used again.
	f = &limatest.Fake{}
	stderr, err = create(f, answer(answers{config: small, saveAs: "mine"}), "", "dev")
	if want := "==> Saved preset \"mine\"\nHint: next time, run \"paddock instance create dev --preset mine\" to skip the questions\n"; err != nil || !strings.HasPrefix(stderr, want) {
		t.Errorf("create = %v and printed %q to stderr, want nil and %q first", err, stderr, want)
	}
	if f.VM.Preset != "mine" {
		t.Errorf("the instance's preset is %q, want mine", f.VM.Preset)
	}
	if got, err := store.Load("mine"); err != nil || got.CPUs != small.CPUs {
		t.Errorf("the preset is %+v, %v, want %+v", got, err, small)
	}
	if _, err := create(&limatest.Fake{}, neverAsk, "", "dev", "--preset", "mine"); err != nil {
		t.Errorf("create --preset mine = %v, want nil", err)
	}

	// Anything that stops the form leaves an existing instance alone.
	cancelled := errors.New("cancelled")
	for name, ask := range map[string]asker{
		"cancelled":    func(context.Context, string, io.Reader, io.Writer) (answers, error) { return answers{}, cancelled },
		"preset taken": answer(answers{config: small, saveAs: "web"}),
	} {
		f := limatest.New(lima.StatusRunning)
		if _, err := create(f, ask, "", "--overwrite", "--confirm", "paddock"); err == nil || len(f.Calls) > 0 {
			t.Errorf("%s: create = %v and called %q, want an error and nothing changed", name, err, f.Calls)
		}
	}

	// Each of these means that there is nobody to fill it in.
	for _, flag := range []string{"--json", "--no-input"} {
		if _, err := create(&limatest.Fake{}, neverAsk, "", flag); clierr.ExitCode(err) != clierr.ExitUsage {
			t.Errorf("create %s = %v, want a usage error", flag, err)
		}
	}
}

func TestCreateCannotRecordPreset(t *testing.T) {
	usePresets(t)
	f := &limatest.Fake{Errs: map[string]error{"RecordPreset": errors.New("disk full")}}
	stdout, stderr, err := runCreate(f, "", "--preset", "web")
	if err != nil || !strings.HasPrefix(stdout, "Created instance") || !strings.Contains(stderr, "Warning: could not note which preset") {
		t.Errorf("create = %v and printed %q, and %q to stderr, want a warning only", err, stdout, stderr)
	}
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[int64]string{8 << 30: "8 GiB", 3 << 29: "1.5 GiB", 512 << 20: "512 MiB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestCreateNamed(t *testing.T) {
	usePresets(t)
	f := &limatest.Fake{}
	stdout, _, err := runCreate(f, "", "dev", "--json", "--preset", "web")
	const want = `{"outcome":"created","template":"preset","preset":"web","instance":{"name":"dev","vm_name":"paddock-dev","status":"Stopped","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960,"preset":"web"},"next":"paddock instance start dev"}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("create dev --json = %v and printed %q, want nil and %q", err, stdout, want)
	}

	f.VM.Status = lima.StatusRunning
	_, stderr, err := clitest.Run(context.Background(), newCreateCommand(f, always, neverAsk), "dev\n", "dev", "--overwrite", "--preset", "web")
	const wantStderr = "This will permanently delete:\n  - the Lima VM \"paddock-dev\" (Running)\n  - its disk and all data in it, including any projects\nType \"dev\" to confirm: " +
		"==> Deleting existing instance \"dev\"...\n==> Creating instance \"dev\" from preset \"web\"...\n" +
		"Hint: run \"paddock instance start dev\" to boot it\n"
	if err != nil || stderr != wantStderr {
		t.Errorf("create dev --overwrite = %v and printed %q to stderr, want nil and %q", err, stderr, wantStderr)
	}
}
