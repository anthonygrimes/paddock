package instance

import (
	"context"
	"errors"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestStop(t *testing.T) {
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
			name:       "Running",
			status:     "Running",
			wantStdout: "Stopped instance \"paddock\"\n",
			wantStderr: "==> Stopping instance \"paddock\"...\n",
			wantCalled: true,
		},
		{
			name:       "other status is left to limactl",
			status:     "Broken",
			wantStdout: "Stopped instance \"paddock\"\n",
			wantStderr: "==> Stopping instance \"paddock\"...\n",
			wantCalled: true,
		},
		{
			name:       "already Stopped",
			status:     "Stopped",
			wantStdout: "Instance \"paddock\" is already stopped\n",
		},
		{
			name:       "JSON",
			status:     "Running",
			args:       []string{"--json"},
			wantStdout: `{"outcome":"stopped","instance":{"name":"paddock","vm_name":"paddock","status":"Stopped",` + details,
			wantCalled: true,
		},
		{
			name:       "already Stopped as JSON",
			status:     "Stopped",
			args:       []string{"--json"},
			wantStdout: `{"outcome":"already_stopped","instance":{"name":"paddock","vm_name":"paddock","status":"Stopped",` + details,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := limatest.New(tc.status)
			stdout, stderr, err := clitest.Run(context.Background(), newStopCommand(f), "", tc.args...)
			if err != nil {
				t.Fatalf("stop %q = %v, want nil", tc.args, err)
			}
			if stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("stop %q printed %q, and %q to stderr, want %q and %q", tc.args, stdout, stderr, tc.wantStdout, tc.wantStderr)
			}
			if got := f.Called("Stop"); got != tc.wantCalled {
				t.Errorf("stop %q called Stop: %v, want %v", tc.args, got, tc.wantCalled)
			}
		})
	}
}

func TestStopErrors(t *testing.T) {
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
			wantRun:  "stop --help",
		},
		{
			name:     "no instance",
			client:   &limatest.Fake{},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create",
		},
		{
			name:       "limactl fails",
			client:     &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, Errs: map[string]error{"Stop": errors.New("boom")}},
			wantCode:   clierr.ExitRuntime,
			wantReport: true,
		},
		{
			name:     "arguments",
			client:   limatest.New("Running"),
			args:     []string{"extra", "more"},
			wantCode: clierr.ExitUsage,
			wantRun:  "stop --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, err := clitest.Run(context.Background(), newStopCommand(tc.client), "", tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("stop %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun || e.Report != tc.wantReport {
				t.Errorf("stop %q = %#v, want code %d, run %q and report %v", tc.args, e, tc.wantCode, tc.wantRun, tc.wantReport)
			}
			if stdout != "" {
				t.Errorf("stop %q printed %q, want nothing", tc.args, stdout)
			}
		})
	}
}

func TestStopSucceedsWithoutDetails(t *testing.T) {
	f := limatest.New("Running")
	f.OnCall = func(string) { f.Errs = map[string]error{"Instance": errors.New("boom")} }
	stdout, _, err := clitest.Run(context.Background(), newStopCommand(f), "", "--json")
	want := `{"outcome":"stopped","instance":{"name":"paddock"}}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("stop --json = %v and printed %q, want nil and %q", err, stdout, want)
	}
}

func TestStopNamed(t *testing.T) {
	for _, tc := range []struct {
		args                   []string
		wantStdout, wantStderr string
	}{
		{[]string{"dev"}, "Stopped instance \"dev\"\n", "==> Stopping instance \"dev\"...\n"},
		{[]string{"dev", "--json"}, `{"outcome":"stopped","instance":{"name":"dev","vm_name":"paddock-dev","status":"Stopped","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960}}` + "\n", ""},
	} {
		f := limatest.NewNamed("dev", "Running")
		stdout, stderr, err := clitest.Run(context.Background(), newStopCommand(f), "", tc.args...)
		if err != nil || stdout != tc.wantStdout || stderr != tc.wantStderr {
			t.Errorf("stop %q = %v and printed %q, and %q to stderr, want nil, %q and %q", tc.args, err, stdout, stderr, tc.wantStdout, tc.wantStderr)
		}
	}
}
