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

func TestDestroy(t *testing.T) {
	const warning = "This will permanently delete:\n" +
		"  - the Lima VM \"paddock\" (Running)\n" +
		"  - its disk and all data in it, including any projects\n" +
		"  - its directory, /lima/paddock\n"
	const hint = "Hint: run \"paddock instance create\" to make a new one\n"
	for _, tc := range []struct {
		name       string
		isTerminal func(any) bool
		args       []string
		wantStdout string
		wantStderr string
	}{
		{
			name:       "confirmed",
			isTerminal: never,
			args:       []string{"--confirm", "paddock"},
			wantStdout: "Destroyed instance \"paddock\"\n",
			wantStderr: warning + "==> Destroying instance \"paddock\"...\n",
		},
		{
			name:       "confirmed at a terminal",
			isTerminal: always,
			args:       []string{"--confirm=paddock"},
			wantStdout: "Destroyed instance \"paddock\"\n",
			wantStderr: warning + "==> Destroying instance \"paddock\"...\n" + hint,
		},
		{
			name:       "JSON",
			isTerminal: always,
			args:       []string{"--confirm", "paddock", "--json"},
			wantStdout: `{"outcome":"destroyed","preview":false,"instance":{"name":"paddock","vm_name":"paddock","status":"Running"},"next":"paddock instance create"}` + "\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := limatest.New(lima.StatusRunning)
			f.VM.Dir = "/lima/paddock"
			stdout, stderr, err := clitest.Run(context.Background(), newDestroyCommand(f, tc.isTerminal), "", tc.args...)
			if err != nil {
				t.Fatalf("destroy %q = %v, want nil", tc.args, err)
			}
			if stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("destroy %q printed %q, and %q to stderr, want %q and %q", tc.args, stdout, stderr, tc.wantStdout, tc.wantStderr)
			}
			if f.VM != nil {
				t.Errorf("destroy %q did not delete the instance", tc.args)
			}
		})
	}
}

func TestDestroyPreview(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--preview"}, "  - the Lima VM \"paddock\" (Running)\n  - its disk and all data in it, including any projects\n"},
		{[]string{"--preview", "--json"}, `{"outcome":"destroyed","preview":true,"instance":{"name":"paddock","vm_name":"paddock","status":"Running"},"next":"paddock instance create"}` + "\n"},
	} {
		f := limatest.New(lima.StatusRunning)
		stdout, stderr, err := clitest.Run(context.Background(), newDestroyCommand(f, never), "", tc.args...)
		if err != nil || stdout != tc.want || stderr != "" {
			t.Errorf("destroy %q = %v and printed %q and %q, want %q", tc.args, err, stdout, stderr, tc.want)
		}
		if f.VM == nil || len(f.Calls) > 0 {
			t.Errorf("destroy %q changed something: it called %q", tc.args, f.Calls)
		}
	}
}

func TestDestroyNoInput(t *testing.T) {
	t.Setenv("CI", "")
	f := limatest.New(lima.StatusRunning)
	_, stderr, err := clitest.Run(context.Background(), newDestroyCommand(f, always), "paddock\n", "--no-input")
	if code := clierr.ExitCode(err); code != clierr.ExitUsage || strings.Contains(stderr, "to confirm") || f.VM == nil {
		t.Errorf("destroy --no-input = %v (exit code %d) and printed %q, want exit code %d and no question", err, code, stderr, clierr.ExitUsage)
	}
}

func TestDestroyPrompt(t *testing.T) {
	t.Setenv("CI", "")
	unreadable := map[string]error{"Instance": errors.New("boom")}
	for _, tc := range []struct {
		name     string
		errs     map[string]error
		answer   string
		wantVM   string
		wantCode int
	}{
		{name: "the name", answer: "paddock\n", wantVM: `the Lima VM "paddock" (Running)`, wantCode: clierr.ExitOK},
		{name: "yes is not enough", answer: "yes\n", wantVM: `the Lima VM "paddock" (Running)`, wantCode: clierr.ExitConflict},
		{name: "no answer", answer: "", wantVM: `the Lima VM "paddock" (Running)`, wantCode: clierr.ExitConflict},
		{name: "status unknown", errs: unreadable, answer: "paddock\n", wantVM: `the instance "paddock"`, wantCode: clierr.ExitOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := limatest.New(lima.StatusRunning)
			f.Errs = tc.errs
			_, stderr, err := clitest.Run(context.Background(), newDestroyCommand(f, always), tc.answer)
			if code := clierr.ExitCode(err); code != tc.wantCode {
				t.Errorf("destroy answered %q = %v (exit code %d), want exit code %d", tc.answer, err, code, tc.wantCode)
			}
			want := "This will permanently delete:\n  - " + tc.wantVM + "\n" +
				"  - its disk and all data in it, including any projects\n" +
				`Type "paddock" to confirm: `
			if !strings.HasPrefix(stderr, want) {
				t.Errorf("destroy printed %q to stderr, want it to start with %q", stderr, want)
			}
			if got, want := f.Called("Delete"), tc.wantCode == clierr.ExitOK; got != want {
				t.Errorf("destroy answered %q: deleted = %v, want %v", tc.answer, got, want)
			}
		})
	}
}

func TestDestroyErrors(t *testing.T) {
	t.Setenv("CI", "")
	for _, tc := range []struct {
		name       string
		client     *limatest.Fake
		isTerminal func(any) bool
		args       []string
		wantCode   int
		wantRun    string
	}{
		{
			name:       "no instance of that name",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: never,
			args:       []string{"dev", "--confirm", "dev"},
			wantCode:   clierr.ExitNotFound,
			wantRun:    "paddock instance create dev",
		},
		{
			name:       "invalid name",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: never,
			args:       []string{"", "--confirm", "paddock"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "destroy --help",
		},
		{
			name:       "confirms the default instead of the named",
			client:     limatest.NewNamed("dev", "Running"),
			isTerminal: never,
			args:       []string{"dev", "--confirm", "paddock"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "destroy --help",
		},
		{
			name:       "confirms another without naming it",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: never,
			args:       []string{"--confirm", "dev"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "destroy --help",
		},
		{
			name:       "named without confirmation",
			client:     limatest.NewNamed("dev", "Running"),
			isTerminal: never,
			args:       []string{"dev"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "paddock instance destroy dev --confirm dev",
		},
		{
			name:       "no Lima",
			client:     &limatest.Fake{Errs: map[string]error{"Available": lima.ErrNotInstalled}},
			isTerminal: never,
			args:       []string{"--confirm", "paddock"},
			wantCode:   clierr.ExitConflict,
		},
		{
			name:       "no instance",
			client:     &limatest.Fake{},
			isTerminal: never,
			args:       []string{"--confirm", "paddock"},
			wantCode:   clierr.ExitNotFound,
			wantRun:    "paddock instance create",
		},
		{
			name:       "no terminal to ask at",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: never,
			wantCode:   clierr.ExitUsage,
			wantRun:    "paddock instance destroy --confirm paddock",
		},
		{
			name:       "JSON does not ask",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: always,
			args:       []string{"--json"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "paddock instance destroy --confirm paddock",
		},
		{
			name:       "wrong name",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: always,
			args:       []string{"--confirm", "other"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "destroy --help",
		},
		{
			name:       "empty name",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: always,
			args:       []string{"--confirm="},
			wantCode:   clierr.ExitUsage,
			wantRun:    "destroy --help",
		},
		{
			name:       "arguments",
			client:     limatest.New(lima.StatusRunning),
			isTerminal: never,
			args:       []string{"--confirm", "paddock", "paddock", "extra"},
			wantCode:   clierr.ExitUsage,
			wantRun:    "destroy --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := clitest.Run(context.Background(), newDestroyCommand(tc.client, tc.isTerminal), "y\n", tc.args...)
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("destroy %q = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun {
				t.Errorf("destroy %q = %#v, want code %d and run %q", tc.args, e, tc.wantCode, tc.wantRun)
			}
			if tc.client.Called("Delete") {
				t.Errorf("destroy %q deleted the instance", tc.args)
			}
		})
	}
}

func TestDestroyHasNoYesFlag(t *testing.T) {
	for _, flag := range []string{"--yes", "-y"} {
		f := limatest.New(lima.StatusRunning)
		_, _, err := clitest.Run(context.Background(), newDestroyCommand(f, always), "paddock\n", flag)
		if err == nil || f.Called("Delete") {
			t.Errorf("destroy %s = %v, deleted = %v, want an error and nothing deleted", flag, err, f.Called("Delete"))
		}
	}
}

func TestDestroyDeleteFails(t *testing.T) {
	boom := errors.New("boom")
	f := limatest.New(lima.StatusRunning)
	f.Errs = map[string]error{"Delete": boom}
	_, _, err := clitest.Run(context.Background(), newDestroyCommand(f, never), "", "--confirm", "paddock")
	var e *clierr.Error
	if !errors.As(err, &e) || e.Code != clierr.ExitRuntime || !e.Report || !errors.Is(err, boom) {
		t.Errorf("destroy --confirm paddock = %#v, want an unexpected error caused by %v", err, boom)
	}
}

func TestDestroyNamed(t *testing.T) {
	t.Setenv("CI", "")
	f := limatest.NewNamed("dev", lima.StatusRunning)
	_, _, err := clitest.Run(context.Background(), newDestroyCommand(f, always), "paddock\n", "dev")
	if clierr.ExitCode(err) != clierr.ExitConflict || f.VM == nil {
		t.Errorf("destroy dev answered paddock = %v, want exit code %d and nothing deleted", err, clierr.ExitConflict)
	}
	stdout, stderr, err := clitest.Run(context.Background(), newDestroyCommand(f, always), "dev\n", "dev")
	const wantStderr = "This will permanently delete:\n  - the Lima VM \"paddock-dev\" (Running)\n  - its disk and all data in it, including any projects\nType \"dev\" to confirm: " +
		"==> Destroying instance \"dev\"...\nHint: run \"paddock instance create dev\" to make a new one\n"
	if err != nil || f.VM != nil || stdout != "Destroyed instance \"dev\"\n" || stderr != wantStderr {
		t.Errorf("destroy dev = %v and printed %q, and %q to stderr, want nil, %q and %q", err, stdout, stderr, "Destroyed instance \"dev\"\n", wantStderr)
	}

	f = limatest.NewNamed("dev", lima.StatusRunning)
	stdout, _, err = clitest.Run(context.Background(), newDestroyCommand(f, never), "", "dev", "--confirm=dev", "--json")
	const want = `{"outcome":"destroyed","preview":false,"instance":{"name":"dev","vm_name":"paddock-dev","status":"Running"},"next":"paddock instance create dev"}` + "\n"
	if err != nil || stdout != want {
		t.Errorf("destroy dev --json = %v and printed %q, want nil and %q", err, stdout, want)
	}
}
