package instance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestRestart(t *testing.T) {
	const (
		details  = `"status":"Running","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960}}` + "\n"
		stopping = "==> Stopping instance \"paddock\"...\n"
		starting = "==> Starting instance \"paddock\"...\n"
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
			name:       "Running",
			client:     limatest.New("Running"),
			wantStdout: "Restarted instance \"paddock\"\n",
			wantStderr: stopping + starting,
			wantCalls:  []string{"Stop", "Start"},
		},
		{
			name:       "other status is left to limactl",
			client:     limatest.New("Broken"),
			wantStdout: "Restarted instance \"paddock\"\n",
			wantStderr: stopping + starting,
			wantCalls:  []string{"Stop", "Start"},
		},
		{
			name:       "Stopped",
			client:     limatest.New("Stopped"),
			wantStdout: "Started instance \"paddock\"\n",
			wantStderr: starting,
			wantCalls:  []string{"Start"},
		},
		{
			name:       "JSON",
			client:     limatest.New("Running"),
			args:       []string{"--json"},
			wantStdout: `{"outcome":"restarted","instance":{"name":"paddock","vm_name":"paddock",` + details,
			wantCalls:  []string{"Stop", "Start"},
		},
		{
			name:       "Stopped as JSON",
			client:     limatest.New("Stopped"),
			args:       []string{"--json"},
			wantStdout: `{"outcome":"started","instance":{"name":"paddock","vm_name":"paddock",` + details,
			wantCalls:  []string{"Start"},
		},
		{
			name:       "named",
			client:     limatest.NewNamed("dev", "Running"),
			args:       []string{"dev"},
			wantStdout: "Restarted instance \"dev\"\n",
			wantStderr: "==> Stopping instance \"dev\"...\n==> Starting instance \"dev\"...\n",
			wantCalls:  []string{"Stop", "Start"},
		},
		{
			name:       "named as JSON",
			client:     limatest.NewNamed("dev", "Running"),
			args:       []string{"dev", "--json"},
			wantStdout: `{"outcome":"restarted","instance":{"name":"dev","vm_name":"paddock-dev",` + details,
			wantCalls:  []string{"Stop", "Start"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := clitest.Run(context.Background(), newRestartCommand(tc.client), "", tc.args...)
			if err != nil {
				t.Fatalf("restart %q = %v, want nil", tc.args, err)
			}
			if stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("restart %q printed %q, and %q to stderr, want %q and %q", tc.args, stdout, stderr, tc.wantStdout, tc.wantStderr)
			}
			if !slices.Equal(tc.client.Calls, tc.wantCalls) {
				t.Errorf("restart %q called %q, want %q", tc.args, tc.client.Calls, tc.wantCalls)
			}
			if !tc.client.ProjectsDir {
				t.Errorf("restart %q did not make ~/projects", tc.args)
			}
		})
	}
}

func TestRestartErrors(t *testing.T) {
	failing := func(method string) *limatest.Fake {
		f := limatest.New(lima.StatusRunning)
		f.Errs = map[string]error{method: errors.New("boom")}
		return f
	}
	oldLima := limatest.New(lima.StatusRunning)
	oldLima.LimaVersion = "2.2.9"

	for _, tc := range []struct {
		name       string
		client     *limatest.Fake
		args       []string
		wantCode   int
		wantRun    string
		wantReport bool
		wantCalls  []string
	}{
		{
			name:     "no instance of that name",
			client:   limatest.New("Running"),
			args:     []string{"dev"},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create dev",
		},
		{
			name:     "no instance",
			client:   &limatest.Fake{},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create",
		},
		{
			name:     "invalid name",
			client:   limatest.New("Running"),
			args:     []string{""},
			wantCode: clierr.ExitUsage,
			wantRun:  "restart --help",
		},
		{
			name:     "arguments",
			client:   limatest.New("Running"),
			args:     []string{"extra", "more"},
			wantCode: clierr.ExitUsage,
			wantRun:  "restart --help",
		},
		{
			name:     "old Lima leaves it running",
			client:   oldLima,
			wantCode: clierr.ExitConflict,
		},
		{
			name:       "stopping fails",
			client:     failing("Stop"),
			wantCode:   clierr.ExitRuntime,
			wantReport: true,
			wantCalls:  []string{"Stop"},
		},
		{
			name:       "starting fails",
			client:     failing("Start"),
			wantCode:   clierr.ExitRuntime,
			wantReport: true,
			wantCalls:  []string{"Stop", "Start"},
		},
		{
			// It is restarted even though provisioning had failed before.
			name:      "provisioning fails again",
			client:    notSetUp(),
			wantCode:  clierr.ExitRuntime,
			wantRun:   "paddock instance restart",
			wantCalls: []string{"Stop", "Start"},
		},
		{
			name:       "provisioning cannot be checked",
			client:     failing("FailedProvisionStep"),
			wantCode:   clierr.ExitRuntime,
			wantReport: true,
			wantCalls:  []string{"Stop", "Start"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, err := clitest.Run(context.Background(), newRestartCommand(tc.client), "", tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("restart %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun || e.Report != tc.wantReport {
				t.Errorf("restart %q = %#v, want code %d, run %q and report %v", tc.args, e, tc.wantCode, tc.wantRun, tc.wantReport)
			}
			if stdout != "" {
				t.Errorf("restart %q printed %q, want nothing", tc.args, stdout)
			}
			if !slices.Equal(tc.client.Calls, tc.wantCalls) {
				t.Errorf("restart %q called %q, want %q", tc.args, tc.client.Calls, tc.wantCalls)
			}
		})
	}
}

// TestRestartRetriesSetup checks that restarting fixes an instance whose tools
// could not be installed before.
func TestRestartRetriesSetup(t *testing.T) {
	f := notSetUp()
	f.OnCall = func(method string) {
		if method == "Start" {
			f.FailedStep = ""
		}
	}
	stdout, _, err := clitest.Run(context.Background(), newRestartCommand(f), "")
	if err != nil || stdout != "Restarted instance \"paddock\"\n" {
		t.Errorf("restart = %v and printed %q, want it restarted", err, stdout)
	}
}

func TestRestartSucceedsWithoutDetails(t *testing.T) {
	f := limatest.New(lima.StatusRunning)
	f.OnCall = func(string) { f.Errs = map[string]error{"Instance": errors.New("boom")} }
	stdout, _, err := clitest.Run(context.Background(), newRestartCommand(f), "", "--json")
	want := `{"outcome":"restarted","instance":{"name":"paddock"}}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("restart --json = %v and printed %q, want nil and %q", err, stdout, want)
	}
}

func TestRestartInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name        string
		during      string
		errs        map[string]error
		wantCalls   []string
		wantWarning bool
	}{
		{
			name:      "stopping",
			during:    "Stop",
			errs:      map[string]error{"Stop": errors.New("signal: interrupt")},
			wantCalls: []string{"Stop"},
		},
		{
			name:      "just as it stopped",
			during:    "Stop",
			wantCalls: []string{"Stop"},
		},
		{
			name:        "starting",
			during:      "Start",
			errs:        map[string]error{"Start": errors.New("signal: interrupt")},
			wantCalls:   []string{"Stop", "Start"},
			wantWarning: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cause := errors.New("interrupted")
			ctx, cancel := context.WithCancelCause(context.Background())
			defer cancel(nil)
			f := limatest.New(lima.StatusRunning)
			f.Errs = tc.errs
			f.OnCall = func(method string) {
				if method == tc.during {
					cancel(cause)
				}
			}
			_, stderr, err := clitest.Run(ctx, newRestartCommand(f), "")
			if !errors.Is(err, cause) {
				t.Errorf("restart = %v, want %v", err, cause)
			}
			if !slices.Equal(f.Calls, tc.wantCalls) {
				t.Errorf("restart called %q, want %q", f.Calls, tc.wantCalls)
			}
			if got := strings.Contains(stderr, "may still be booting"); got != tc.wantWarning {
				t.Errorf("restart printed %q to stderr, want warning: %v", stderr, tc.wantWarning)
			}
		})
	}
}
