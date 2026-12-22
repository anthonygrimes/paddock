package instance

import (
	"context"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestStatus(t *testing.T) {
	for _, status := range []string{lima.StatusRunning, lima.StatusStopped, "Broken"} {
		stdout, stderr, err := clitest.Run(context.Background(), newStatusCommand(limatest.New(status)), "")
		if err != nil || stdout != status+"\n" || stderr != "" {
			t.Errorf("status of a %s instance = %v and printed %q, and %q to stderr, want nil, the status and nothing", status, err, stdout, stderr)
		}
	}
}

func TestStatusJSON(t *testing.T) {
	stdout, stderr, err := clitest.Run(context.Background(), newStatusCommand(limatest.New(lima.StatusRunning)), "", "--json")
	want := `{"instance":{"name":"paddock","vm_name":"paddock","status":"Running","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960}}` + "\n"
	if err != nil || stdout != want || stderr != "" {
		t.Errorf("status --json = %v and printed %q, and %q to stderr, want nil, %q and nothing", err, stdout, stderr, want)
	}
}

func TestStatusNoInstance(t *testing.T) {
	stdout, _, err := clitest.Run(context.Background(), newStatusCommand(&limatest.Fake{}), "")
	if code := clierr.ExitCode(err); code != clierr.ExitNotFound || stdout != "" {
		t.Errorf("status = %v (exit code %d) and printed %q, want exit code %d and nothing", err, code, stdout, clierr.ExitNotFound)
	}
}

func TestStatusNamed(t *testing.T) {
	f := limatest.NewNamed("dev", lima.StatusRunning)
	if stdout, _, err := clitest.Run(context.Background(), newStatusCommand(f), "", "dev"); err != nil || stdout != "Running\n" {
		t.Errorf("status dev = %v and printed %q, want nil and Running", err, stdout)
	}
	for _, args := range [][]string{{}, {"other"}} {
		if _, _, err := clitest.Run(context.Background(), newStatusCommand(f), "", args...); clierr.ExitCode(err) != clierr.ExitNotFound {
			t.Errorf("status %q = %v, want exit code %d", args, err, clierr.ExitNotFound)
		}
	}
}
