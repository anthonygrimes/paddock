package instance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestStart(t *testing.T) {
	const details = `"vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960}}` + "\n"
	for _, tc := range []struct {
		name       string
		status     string
		args       []string
		wantStdout string
		wantStderr string
		wantCalled bool
	}{
		{
			name:       "Stopped",
			status:     "Stopped",
			wantStdout: "Started instance \"paddock\"\n",
			wantStderr: "==> Starting instance \"paddock\"...\n",
			wantCalled: true,
		},
		{
			name:       "other status is left to limactl",
			status:     "Broken",
			wantStdout: "Started instance \"paddock\"\n",
			wantStderr: "==> Starting instance \"paddock\"...\n",
			wantCalled: true,
		},
		{
			name:       "already Running",
			status:     "Running",
			wantStdout: "Instance \"paddock\" is already running\n",
		},
		{
			name:       "JSON",
			status:     "Stopped",
			args:       []string{"--json"},
			wantStdout: `{"outcome":"started","instance":{"name":"paddock","vm_name":"paddock","status":"Running",` + details,
			wantCalled: true,
		},
		{
			name:       "already Running as JSON",
			status:     "Running",
			args:       []string{"--json"},
			wantStdout: `{"outcome":"already_running","instance":{"name":"paddock","vm_name":"paddock","status":"Running",` + details,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := limatest.New(tc.status)
			stdout, stderr, err := clitest.Run(context.Background(), newStartCommand(f), "", tc.args...)
			if err != nil {
				t.Fatalf("start %q = %v, want nil", tc.args, err)
			}
			if stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("start %q printed %q, and %q to stderr, want %q and %q", tc.args, stdout, stderr, tc.wantStdout, tc.wantStderr)
			}
			if got := f.Called("Start"); got != tc.wantCalled {
				t.Errorf("start %q called Start: %v, want %v", tc.args, got, tc.wantCalled)
			}
			if f.ProjectsDir != tc.wantCalled {
				t.Errorf("start %q made ~/projects: %v, want %v", tc.args, f.ProjectsDir, tc.wantCalled)
			}
		})
	}
}

func TestStartErrors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		client     *limatest.Fake
		args       []string
		wantCode   int
		wantRun    string
		wantReport bool
	}{
		{
			name:     "no instance of that name",
			client:   limatest.New("Running"),
			args:     []string{"dev"},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create dev",
		},
		{
			name:     "only another instance",
			client:   limatest.NewNamed("dev", "Running"),
			args:     []string{},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create",
		},
		{
			name:     "invalid name",
			client:   limatest.New("Running"),
			args:     []string{""},
			wantCode: clierr.ExitUsage,
			wantRun:  "start --help",
		},
		{
			name:     "named and provisioning fails",
			client:   &limatest.Fake{VM: &lima.Instance{Name: "dev"}, FailedStep: "installing Go"},
			args:     []string{"dev"},
			wantCode: clierr.ExitRuntime,
			wantRun:  "paddock instance restart dev",
		},
		{
			name:     "no instance",
			client:   &limatest.Fake{},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create",
		},
		{
			name:       "limactl fails",
			client:     &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, Errs: map[string]error{"Start": errors.New("boom")}},
			wantCode:   clierr.ExitRuntime,
			wantReport: true,
		},
		{
			name:     "provisioning fails",
			client:   &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, FailedStep: "installing Go"},
			wantCode: clierr.ExitRuntime,
			wantRun:  "paddock instance restart",
		},
		{
			name:     "provisioning failed earlier",
			client:   notSetUp(),
			wantCode: clierr.ExitRuntime,
			wantRun:  "paddock instance restart",
		},
		{
			name:     "provisioning failed earlier, as JSON",
			client:   notSetUp(),
			args:     []string{"--json"},
			wantCode: clierr.ExitRuntime,
			wantRun:  "paddock instance restart",
		},
		{
			name:     "old Lima",
			client:   &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, LimaVersion: "2.2.9"},
			wantCode: clierr.ExitConflict,
		},
		{
			name:       "provisioning cannot be checked",
			client:     &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, Errs: map[string]error{"FailedProvisionStep": errors.New("boom")}},
			wantCode:   clierr.ExitRuntime,
			wantReport: true,
		},
		{
			name:     "arguments",
			client:   limatest.New("Stopped"),
			args:     []string{"extra", "more"},
			wantCode: clierr.ExitUsage,
			wantRun:  "start --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, err := clitest.Run(context.Background(), newStartCommand(tc.client), "", tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("start %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun || e.Report != tc.wantReport {
				t.Errorf("start %q = %#v, want code %d, run %q and report %v", tc.args, e, tc.wantCode, tc.wantRun, tc.wantReport)
			}
			if stdout != "" {
				t.Errorf("start %q printed %q, want nothing", tc.args, stdout)
			}
		})
	}
}

// TestStartMakesProjectsDir checks that the folder for projects is there even if
// provisioning failed, and that start succeeds without it.
func TestStartMakesProjectsDir(t *testing.T) {
	f := limatest.New(lima.StatusStopped)
	f.FailedStep = "installing Go"
	if _, _, err := clitest.Run(context.Background(), newStartCommand(f), ""); err == nil || !f.ProjectsDir {
		t.Errorf("start = %v and made ~/projects: %v, want an error and true", err, f.ProjectsDir)
	}

	f = limatest.New(lima.StatusStopped)
	f.Errs = map[string]error{"MakeProjectsDir": errors.New("boom")}
	stdout, stderr, err := clitest.Run(context.Background(), newStartCommand(f), "")
	if err != nil || stdout != "Started instance \"paddock\"\n" || !strings.Contains(stderr, "could not create ~/projects in the instance: boom") {
		t.Errorf("start = %v and printed %q and %q, want nil and a warning", err, stdout, stderr)
	}

	cause := errors.New("interrupted")
	ctx, cancel := context.WithCancelCause(context.Background())
	f.VM.Status = lima.StatusStopped
	f.OnCall = func(string) { cancel(cause) }
	if _, _, err := clitest.Run(ctx, newStartCommand(f), ""); !errors.Is(err, cause) {
		t.Errorf("interrupted start = %v, want %v", err, cause)
	}
}

// notSetUp returns a running instance whose tools could not be installed.
func notSetUp() *limatest.Fake {
	f := limatest.New(lima.StatusRunning)
	f.FailedStep = "installing Go"
	return f
}

// TestStartAlreadyRunning checks that start has no reason to fail if it cannot
// tell whether an instance that is already running was set up.
func TestStartAlreadyRunning(t *testing.T) {
	f := limatest.New(lima.StatusRunning)
	f.LimaVersion = "2.2.9" // only booting needs a newer one
	f.Errs = map[string]error{"FailedProvisionStep": errors.New("boom")}
	stdout, stderr, err := clitest.Run(context.Background(), newStartCommand(f), "")
	if err != nil || stdout != "Instance \"paddock\" is already running\n" || !strings.Contains(stderr, "could not check that its tools were installed") {
		t.Errorf("start = %v and printed %q and %q, want nil and a warning", err, stdout, stderr)
	}
}

func TestStartSucceedsWithoutDetails(t *testing.T) {
	f := limatest.New("Stopped")
	f.OnCall = func(string) { f.Errs = map[string]error{"Instance": errors.New("boom")} }
	stdout, _, err := clitest.Run(context.Background(), newStartCommand(f), "", "--json")
	want := `{"outcome":"started","instance":{"name":"paddock"}}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("start --json = %v and printed %q, want nil and %q", err, stdout, want)
	}
}

func TestStartInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		wantWarning bool
	}{
		{name: "text", wantWarning: true},
		{name: "JSON", args: []string{"--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cause := errors.New("interrupted")
			ctx, cancel := context.WithCancelCause(context.Background())
			f := limatest.New(lima.StatusStopped)
			f.Errs = map[string]error{"Start": errors.New("signal: interrupt")}
			f.OnCall = func(string) { cancel(cause) }
			_, stderr, err := clitest.Run(ctx, newStartCommand(f), "", tc.args...)
			if !errors.Is(err, cause) {
				t.Errorf("start %q = %v, want %v", tc.args, err, cause)
			}
			if got := strings.Contains(stderr, "may still be booting"); got != tc.wantWarning {
				t.Errorf("start %q printed %q to stderr, want warning: %v", tc.args, stderr, tc.wantWarning)
			}
			if !tc.wantWarning && stderr != "" {
				t.Errorf("start %q printed %q to stderr, want nothing", tc.args, stderr)
			}
		})
	}
}

func TestStartNamed(t *testing.T) {
	for _, tc := range []struct {
		args                   []string
		wantStdout, wantStderr string
	}{
		{[]string{"dev"}, "Started instance \"dev\"\n", "==> Starting instance \"dev\"...\n"},
		{[]string{"dev", "--json"}, `{"outcome":"started","instance":{"name":"dev","vm_name":"paddock-dev","status":"Running","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960}}` + "\n", ""},
	} {
		f := limatest.NewNamed("dev", "Stopped")
		stdout, stderr, err := clitest.Run(context.Background(), newStartCommand(f), "", tc.args...)
		if err != nil || stdout != tc.wantStdout || stderr != tc.wantStderr {
			t.Errorf("start %q = %v and printed %q, and %q to stderr, want nil, %q and %q", tc.args, err, stdout, stderr, tc.wantStdout, tc.wantStderr)
		}
	}
}

// TestOldLimaCleansUp checks that an instance can be stopped and deleted with a
// Lima that is too old to boot it.
func TestOldLimaCleansUp(t *testing.T) {
	f := limatest.New(lima.StatusRunning)
	f.LimaVersion = "2.2.9"
	if _, _, err := clitest.Run(context.Background(), newStopCommand(f), ""); err != nil {
		t.Errorf("stop = %v, want nil", err)
	}
	if _, _, err := clitest.Run(context.Background(), newDestroyCommand(f, func(any) bool { return false }), "", "--confirm", "paddock"); err != nil || f.VM != nil {
		t.Errorf("destroy = %v, want the instance deleted", err)
	}
}
