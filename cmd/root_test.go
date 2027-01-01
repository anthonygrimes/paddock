package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/spf13/cobra"
)

// runRoot runs paddock with args and any extra commands. None of the arguments
// in these tests reach limactl.
func runRoot(args []string, extra ...*cobra.Command) (stdout, stderr string, code int) {
	var out, errOut strings.Builder
	root := newRootCommand()
	root.AddCommand(extra...)
	root.SetOut(&out)
	root.SetErr(&errOut)
	code = execute(root, args, &errOut)
	return out.String(), errOut.String(), code
}

func TestExecute(t *testing.T) {
	const statusHelp = "Print the status of an instance"
	for _, tc := range []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string // a part of it, or empty for nothing at all
		wantStderr string // likewise
	}{
		{name: "bare", args: []string{}, wantStdout: "Usage:"},
		{name: "bare noun", args: []string{"instance"}, wantStdout: "Usage:"},
		{name: "help ends with the documentation", args: []string{"project", "add", "--help"}, wantStdout: "\nDocumentation: " + docsURL + "\n"},
		{name: "help", args: []string{"help", "instance", "status"}, wantStdout: statusHelp},
		{name: "help flag", args: []string{"instance", "status", "--help"}, wantStdout: statusHelp},
		{name: "version", args: []string{"version"}, wantStdout: "paddock "},
		{name: "version as JSON", args: []string{"version", "--json"}, wantStdout: `{"version":"`},
		{name: "version flag", args: []string{"--version"}, wantStdout: "paddock "},
		{
			name:       "unknown command",
			args:       []string{"versoin"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `unknown command "versoin" for "paddock"; did you mean "version"?`,
		},
		{
			name:       "verb without its noun",
			args:       []string{"start"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `did you mean "instance"?`,
		},
		{
			name:       "restart without its noun",
			args:       []string{"restart"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `did you mean "instance"?`,
		},
		{
			name:       "project verb without its noun",
			args:       []string{"add"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `did you mean "project"?`,
		},
		{
			name:       "port verb without its noun",
			args:       []string{"forward"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `did you mean "port"?`,
		},
		{
			name:       "another word for a port verb",
			args:       []string{"port", "unbind"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `did you mean "remove"?`,
		},
		{
			name:       "unknown subcommand",
			args:       []string{"instance", "statsu"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `unknown command "statsu" for "paddock instance"; did you mean "status"?`,
		},
		{
			name:       "unknown command with a flag",
			args:       []string{"instance", "statsu", "--json"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `unknown command \"statsu\"`,
		},
		{
			name:       "help for an unknown command",
			args:       []string{"help", "instance", "statsu"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `did you mean "status"?`,
		},
		{
			name:       "unknown shell",
			args:       []string{"completion", "bsh"},
			wantCode:   clierr.ExitUsage,
			wantStderr: `unknown command "bsh" for "paddock completion"; did you mean "bash"`,
		},
		{
			name:       "completion with an argument",
			args:       []string{"completion", "bash", "extra"},
			wantCode:   clierr.ExitUsage,
			wantStderr: "Run: paddock completion bash --help",
		},
		{
			name:       "unknown flag",
			args:       []string{"instance", "status", "--bogus"},
			wantCode:   clierr.ExitUsage,
			wantStderr: "Run: paddock instance status --help",
		},
		{
			name:       "arguments",
			args:       []string{"instance", "status", "extra", "more"},
			wantCode:   clierr.ExitUsage,
			wantStderr: "Run: paddock instance status --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runRoot(tc.args)
			if code != tc.wantCode {
				t.Errorf("paddock %q exited with %d, want %d", tc.args, code, tc.wantCode)
			}
			for _, stream := range []struct{ name, got, want string }{
				{"stdout", stdout, tc.wantStdout},
				{"stderr", stderr, tc.wantStderr},
			} {
				if !strings.Contains(stream.got, stream.want) || stream.want == "" && stream.got != "" {
					t.Errorf("paddock %q printed %q to %s, want %q in it", tc.args, stream.got, stream.name, stream.want)
				}
			}
		})
	}
}

func TestExecuteJSONErrors(t *testing.T) {
	for _, args := range [][]string{
		{"instance", "status", "--json", "--bogus"},
		{"instance", "status", "--bogus", "--json"},
		{"instance", "status", "--json=maybe"},
		{"statsu", "--json"},
	} {
		stdout, stderr, code := runRoot(args)
		var got struct {
			Error struct {
				Code     string `json:"code"`
				ExitCode int    `json:"exit_code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(stderr), &got); err != nil {
			t.Errorf("paddock %q printed %q to stderr, want JSON: %v", args, stderr, err)
			continue
		}
		if code != clierr.ExitUsage || got.Error.ExitCode != code || got.Error.Code != "USAGE" || stdout != "" {
			t.Errorf("paddock %q exited with %d and printed %q, and %q to stderr, want usage error %d", args, code, stdout, stderr, clierr.ExitUsage)
		}
	}
}

func TestWantsFlag(t *testing.T) {
	for _, tc := range []struct {
		args string
		want bool
	}{
		{"status", false},
		{"status --json", true},
		{"status --json=true", true},
		{"status --json=false", false},
		{"status -- --json", false},
		{"status --jsonx", false},
	} {
		if got := wantsFlag(strings.Fields(tc.args), "--json"); got != tc.want {
			t.Errorf("wantsFlag(%q, --json) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestExecuteInterrupted(t *testing.T) {
	same := func(cause error) error { return cause }
	for _, tc := range []struct {
		name       string
		signal     syscall.Signal
		err        func(cause error) error // what the command returns
		wantCode   int
		wantStderr string
	}{
		{name: "SIGINT", signal: syscall.SIGINT, err: same, wantCode: 130, wantStderr: "Error: interrupted\n"},
		{name: "SIGTERM", signal: syscall.SIGTERM, err: same, wantCode: 143, wantStderr: "Error: terminated\n"},
		{
			name:       "another error",
			signal:     syscall.SIGINT,
			err:        func(error) error { return clierr.Unexpected(errors.New("signal: interrupt"), "could not start") },
			wantCode:   130,
			wantStderr: "Error: interrupted\n",
		},
		{
			name:       "cleanup fails",
			signal:     syscall.SIGINT,
			err:        func(cause error) error { return errors.Join(cause, errors.New("stuck")) },
			wantCode:   130,
			wantStderr: "Error: interrupted\n  interrupted\n  stuck\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wait := &cobra.Command{
				Use: "wait",
				RunE: func(cmd *cobra.Command, args []string) error {
					if err := syscall.Kill(os.Getpid(), tc.signal); err != nil {
						return err
					}
					<-cmd.Context().Done()
					return tc.err(context.Cause(cmd.Context()))
				},
			}
			_, stderr, code := runRoot([]string{"wait"}, wait)
			if code != tc.wantCode || stderr != tc.wantStderr {
				t.Errorf("paddock wait exited with %d and printed %q to stderr, want %d and %q", code, stderr, tc.wantCode, tc.wantStderr)
			}
		})
	}
}

func TestExecutePanic(t *testing.T) {
	crash := &cobra.Command{Use: "crash", Run: func(*cobra.Command, []string) { panic("oh no") }}
	_, stderr, code := runRoot([]string{"crash"}, crash)
	if code != clierr.ExitRuntime {
		t.Errorf("paddock crash exited with %d, want %d", code, clierr.ExitRuntime)
	}
	for _, want := range []string{"Error: paddock crashed\n", "panic: oh no", "root_test.go", "Please report it"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("paddock crash printed %q to stderr, want %q in it", stderr, want)
		}
	}
}

func TestNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	t.Cleanup(func() { style.SetNoColor(false) })
	for _, tc := range []struct {
		args     string
		wantCode int
		allowed  bool
	}{
		{"version", clierr.ExitOK, true},
		{"version --no-color", clierr.ExitOK, false},
		{"--no-color version", clierr.ExitOK, false},
		{"version --bad --no-color", clierr.ExitUsage, false},
	} {
		_, stderr, code := runRoot(strings.Fields(tc.args))
		if code != tc.wantCode || style.Allowed() != tc.allowed {
			t.Errorf("paddock %s exited with %d (stderr %q) and allowed color = %v, want %d and %v", tc.args, code, stderr, style.Allowed(), tc.wantCode, tc.allowed)
		}
	}
}
