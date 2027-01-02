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

func TestList(t *testing.T) {
	two := &limatest.Fake{
		Others: []lima.Instance{{Name: "dev", VMName: "paddock-dev", Status: "Stopped"}},
		VM:     &lima.Instance{Name: "paddock", VMName: "paddock", Status: "Running", CPUs: 4, Preset: "web"},
	}
	const hint = "No instances found.\nHint: run \"paddock instance create\" to create one\n"
	for _, tc := range []struct {
		name           string
		client         *limatest.Fake
		terminal       bool
		args           []string
		stdout, stderr string
	}{
		{"two", two, false, nil, "dev      Stopped\npaddock  Running\n", ""},
		{"two at a terminal", two, true, nil, "NAME     STATUS   PRESET\ndev      Stopped  -\npaddock  Running  web\n", ""},
		{"two as JSON", two, false, []string{"--json"}, `{"instances":[{"name":"dev","vm_name":"paddock-dev","status":"Stopped"},` +
			`{"name":"paddock","vm_name":"paddock","status":"Running","cpus":4,"preset":"web"}]}` + "\n", ""},
		{"none", &limatest.Fake{}, false, nil, "", ""},
		{"none at a terminal", &limatest.Fake{}, true, nil, "", hint},
		{"none as JSON", &limatest.Fake{}, true, []string{"--json"}, `{"instances":[]}` + "\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newListCommand(tc.client, func(any) bool { return tc.terminal })
			stdout, stderr, err := clitest.Run(context.Background(), cmd, "", tc.args...)
			if err != nil || stdout != tc.stdout || stderr != tc.stderr {
				t.Errorf("list %q = %v and printed %q, and %q to stderr, want nil, %q and %q", tc.args, err, stdout, stderr, tc.stdout, tc.stderr)
			}
		})
	}
}

func TestListErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		client *limatest.Fake
		args   []string
		want   int
	}{
		{"no Lima", &limatest.Fake{Errs: map[string]error{"Available": lima.ErrNotInstalled}}, nil, clierr.ExitConflict},
		{"broken Lima", &limatest.Fake{Errs: map[string]error{"Instances": errors.New("boom")}}, nil, clierr.ExitRuntime},
		{"argument", &limatest.Fake{}, []string{"dev"}, clierr.ExitUsage},
	} {
		stdout, _, err := clitest.Run(context.Background(), newListCommand(tc.client, always), "", tc.args...)
		if code := clierr.ExitCode(err); err == nil || code != tc.want || stdout != "" {
			t.Errorf("%s: list = %v (exit code %d) and printed %q, want exit code %d and nothing", tc.name, err, code, stdout, tc.want)
		}
	}
}
