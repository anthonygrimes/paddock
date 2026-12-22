package instance

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestConnectAttachesStreams(t *testing.T) {
	stdout, stderr, err := clitest.Run(context.Background(), newConnectCommand(limatest.New(lima.StatusRunning)), "in")
	if err != nil || stdout != "in" || stderr != "err" {
		t.Errorf("connect = %v and printed %q, and %q to stderr, want nil, %q and %q", err, stdout, stderr, "in", "err")
	}
}

func TestConnectPassesOnExitCode(t *testing.T) {
	f := limatest.New(lima.StatusRunning)
	f.Errs = map[string]error{"Shell": exec.Command("sh", "-c", "exit 7").Run()}
	_, _, err := clitest.Run(context.Background(), newConnectCommand(f), "")
	if !errors.Is(err, clierr.Exit(7)) {
		t.Errorf("connect = %#v, want Exit(7)", err)
	}
}

func TestConnectErrors(t *testing.T) {
	broken := limatest.New(lima.StatusRunning)
	broken.Errs = map[string]error{"Shell": errors.New("boom")}
	for _, tc := range []struct {
		name          string
		client        *limatest.Fake
		args          []string
		wantCode      int
		wantRun       string
		wantConnected bool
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
			wantRun:  "connect --help",
		},
		{
			name:     "named and stopped",
			client:   limatest.NewNamed("dev", "Stopped"),
			args:     []string{"dev"},
			wantCode: clierr.ExitConflict,
			wantRun:  "paddock instance start dev",
		},
		{
			name:     "no instance",
			client:   &limatest.Fake{},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create",
		},
		{
			name:     "stopped",
			client:   limatest.New(lima.StatusStopped),
			wantCode: clierr.ExitConflict,
			wantRun:  "paddock instance start",
		},
		{
			name:          "limactl cannot run",
			client:        broken,
			wantCode:      clierr.ExitRuntime,
			wantConnected: true,
		},
		{
			name:     "arguments",
			client:   limatest.New(lima.StatusRunning),
			args:     []string{"extra", "more"},
			wantCode: clierr.ExitUsage,
			wantRun:  "connect --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := clitest.Run(context.Background(), newConnectCommand(tc.client), "", tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("connect %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun {
				t.Errorf("connect %q = %#v, want code %d and run %q", tc.args, e, tc.wantCode, tc.wantRun)
			}
			if got := tc.client.Called("Shell"); got != tc.wantConnected {
				t.Errorf("connect %q opened a shell: %v, want %v", tc.args, got, tc.wantConnected)
			}
		})
	}
}

func TestConnectNamed(t *testing.T) {
	stdout, _, err := clitest.Run(context.Background(), newConnectCommand(limatest.NewNamed("dev", lima.StatusRunning)), "in", "dev")
	if err != nil || stdout != "in" {
		t.Errorf("connect dev = %v and printed %q, want nil and %q", err, stdout, "in")
	}
}
