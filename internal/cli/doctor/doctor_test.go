package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

// fakeHost is a hostInfo. If err is set, no fact can be read.
type fakeHost struct {
	os           string
	macOS        string
	silicon      bool
	virtualize   bool
	memory, disk uint64
	err          error
}

func (h fakeHost) OS() string                      { return h.os }
func (h fakeHost) MacOSVersion() (string, error)   { return h.macOS, h.err }
func (h fakeHost) AppleSilicon() (bool, error)     { return h.silicon, h.err }
func (h fakeHost) Virtualization() (bool, error)   { return h.virtualize, h.err }
func (h fakeHost) Memory() (uint64, error)         { return h.memory, h.err }
func (h fakeHost) FreeDisk(string) (uint64, error) { return h.disk, h.err }

// fakeGit is a gitClient.
type fakeGit struct {
	version             string
	missing, versionErr error
}

func (g fakeGit) Available(context.Context) error         { return g.missing }
func (g fakeGit) Version(context.Context) (string, error) { return g.version, g.versionErr }

// fixture is a host and its programs.
type fixture struct {
	host    fakeHost
	lima    *limatest.Fake
	git     fakeGit
	missing string // a program that is not on PATH
}

// healthy returns a fixture that passes every check.
func healthy() *fixture {
	return &fixture{
		host: fakeHost{os: "darwin", macOS: "15.1", silicon: true, virtualize: true, memory: 16 * gib, disk: 100 * gib},
		lima: &limatest.Fake{},
		git:  fakeGit{version: git.MinVersion},
	}
}

func (f *fixture) checker() checker {
	return checker{client: f.lima, git: f.git, host: f.host, lookPath: func(name string) (string, error) {
		if name == f.missing {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/" + name, nil
	}}
}

func TestDoctorHealthy(t *testing.T) {
	stdout, stderr, err := clitest.Run(context.Background(), newCommand(healthy().checker()), "")
	want := `ok    platform
ok    virtualization
ok    lima
ok    ssh
ok    ssh-keygen
ok    git
ok    less
ok    disk
ok    memory
`
	if err != nil || stdout != want || stderr != "" {
		t.Errorf("doctor = %v and printed\n%s\nand %q to stderr, want nil,\n%s\nand nothing", err, stdout, stderr, want)
	}
}

func TestDoctorProblems(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*fixture)
		// want are the starts of the lines that are not ok.
		want       []string
		wantFailed int
		wantNote   bool
	}{
		{
			name:       "Intel Mac",
			setup:      func(f *fixture) { f.host.silicon = false },
			want:       []string{"fail  platform        paddock needs a Mac with Apple Silicon"},
			wantFailed: 1,
		},
		{
			name:       "old macOS",
			setup:      func(f *fixture) { f.host.macOS = "12.7.6" },
			want:       []string{"fail  platform        macOS 12.7.6 is too old"},
			wantFailed: 1,
		},
		{
			name:       "no virtualization",
			setup:      func(f *fixture) { f.host.virtualize = false },
			want:       []string{"fail  virtualization  not available"},
			wantFailed: 1,
		},
		{
			name:       "no Lima",
			setup:      func(f *fixture) { f.lima.Errs = map[string]error{"Available": lima.ErrNotInstalled} },
			want:       []string{"fail  lima            not installed; install Lima 2.3.0 or later (see https://lima-vm.io)"},
			wantFailed: 1,
		},
		{
			name: "unusable Lima",
			setup: func(f *fixture) {
				f.lima.Errs = map[string]error{"Available": fmt.Errorf("%w: %w", lima.ErrNotInstalled, errors.New("permission denied"))}
			},
			want:       []string{"fail  lima            not installed; install Lima 2.3.0 or later (see https://lima-vm.io): limactl not found on PATH: permission denied"},
			wantFailed: 1,
		},
		{
			name: "unusable git",
			setup: func(f *fixture) {
				f.git.missing = fmt.Errorf("%w: %w", git.ErrNotInstalled, errors.New("permission denied"))
			},
			want:       []string{"fail  git             not installed; install git 2.46.0 or later (see https://git-scm.com): git not found on PATH: permission denied"},
			wantFailed: 1,
		},
		{
			name:       "old Lima",
			setup:      func(f *fixture) { f.lima.LimaVersion = "2.1.0" },
			want:       []string{"fail  lima            2.1.0 is too old; install Lima 2.3.0 or later (see https://lima-vm.io)"},
			wantFailed: 1,
		},
		{
			name: "broken Lima",
			setup: func(f *fixture) {
				f.lima.Errs = map[string]error{"Version": &lima.CommandError{Output: "two\nlines", Err: errors.New("exit status 1")}}
			},
			want:       []string{"fail  lima            limactl --version failed: exit status 1"},
			wantFailed: 1,
		},
		{
			name:  "development build of Lima",
			setup: func(f *fixture) { f.lima.LimaVersion = "HEAD-abc123" },
			want:  []string{`warn  lima            could not understand Lima's version "HEAD-abc123"`},
		},
		{
			name:       "no ssh",
			setup:      func(f *fixture) { f.missing = "ssh" },
			want:       []string{"fail  ssh             ssh not found on PATH"},
			wantFailed: 1,
		},
		{
			name:       "no ssh-keygen",
			setup:      func(f *fixture) { f.missing = "ssh-keygen" },
			want:       []string{"fail  ssh-keygen      ssh-keygen not found on PATH"},
			wantFailed: 1,
		},
		{
			name:       "no git",
			setup:      func(f *fixture) { f.git.missing = git.ErrNotInstalled },
			want:       []string{"fail  git             not installed; install git 2.46.0 or later"},
			wantFailed: 1,
		},
		{
			name:       "no developer tools",
			setup:      func(f *fixture) { f.git.missing = git.ErrNoDeveloperTools },
			want:       []string{"fail  git             not installed; install git 2.46.0 or later, or Apple's with: xcode-select --install"},
			wantFailed: 1,
		},
		{
			name:       "old git",
			setup:      func(f *fixture) { f.git.version = "2.39.5 (Apple Git-154)" },
			want:       []string{"fail  git             2.39.5 (Apple Git-154) is too old"},
			wantFailed: 1,
		},
		{
			name: "broken git",
			setup: func(f *fixture) {
				f.git.versionErr = &git.CommandError{Output: "two\nlines", Err: errors.New("exit status 1")}
			},
			want:       []string{"fail  git             git --version failed: exit status 1;"},
			wantFailed: 1,
		},
		{
			name:  "no less",
			setup: func(f *fixture) { f.missing = "less" },
			want:  []string{"warn  less            not found on PATH"},
		},
		{
			name:     "low disk space",
			setup:    func(f *fixture) { f.host.disk = 40*gib - 1 },
			want:     []string{"warn  disk            39 GiB free; the default template's VM disk can grow to 40 GiB"},
			wantNote: true,
		},
		{
			name:     "little memory",
			setup:    func(f *fixture) { f.host.memory = 8 * gib },
			want:     []string{"warn  memory          8 GiB in total; the default template gives the VM 8 GiB"},
			wantNote: true,
		},
		{
			name:  "unreadable facts",
			setup: func(f *fixture) { f.host.err = errors.New("boom") },
			want:  []string{"warn  platform", "warn  virtualization", "warn  disk", "warn  memory"},
		},
		{
			name:       "not a Mac",
			setup:      func(f *fixture) { f.host = fakeHost{os: "linux", err: errors.New("boom")} },
			want:       []string{"fail  platform", "fail  virtualization", "warn  disk", "warn  memory"},
			wantFailed: 2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := healthy()
			tc.setup(f)
			stdout, stderr, err := clitest.Run(context.Background(), newCommand(f.checker()), "")

			var problems []string
			lines := strings.Split(strings.TrimSpace(stdout), "\n")
			for _, line := range lines {
				if !strings.HasPrefix(line, "ok ") {
					problems = append(problems, line)
				}
			}
			if len(lines) != 9 || len(problems) != len(tc.want) {
				t.Fatalf("doctor printed\n%s\nwant 9 lines, with problems %q", stdout, tc.want)
			}
			for i, want := range tc.want {
				if !strings.HasPrefix(problems[i], want) {
					t.Errorf("doctor printed %q, want it to start with %q", problems[i], want)
				}
			}

			wantStderr := ""
			if tc.wantNote {
				wantStderr = "Note: " + templateNote
			}
			if stderr != wantStderr {
				t.Errorf("doctor printed %q to stderr, want %q", stderr, wantStderr)
			}

			if tc.wantFailed == 0 {
				if err != nil {
					t.Errorf("doctor = %v, want nil", err)
				}
				return
			}
			wantErr := fmt.Sprintf("%d of 6 required checks failed", tc.wantFailed)
			if clierr.ExitCode(err) != clierr.ExitConflict || err.Error() != wantErr {
				t.Errorf("doctor = %v (exit code %d), want %q (%d)", err, clierr.ExitCode(err), wantErr, clierr.ExitConflict)
			}
		})
	}
}

func TestDoctorJSON(t *testing.T) {
	for _, tc := range []struct {
		name     string
		version  string
		wantOK   bool
		wantCode int
		wantLima string
	}{
		{"warning only", "2.3.0", true, clierr.ExitOK, statusOK},
		{"failure", "2.1.0", false, clierr.ExitConflict, statusFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := healthy()
			f.lima.LimaVersion = tc.version
			f.host.memory = 8 * gib
			stdout, stderr, err := clitest.Run(context.Background(), newCommand(f.checker()), "", "--json")
			if code := clierr.ExitCode(err); code != tc.wantCode || stderr != "" {
				t.Errorf("doctor --json = %v (exit code %d) and printed %q to stderr, want exit code %d and nothing", err, code, stderr, tc.wantCode)
			}
			var got result
			if err := json.Unmarshal([]byte(stdout), &got); err != nil {
				t.Fatalf("doctor --json printed %q: %v", stdout, err)
			}
			if got.OK != tc.wantOK || len(got.Checks) != 9 {
				t.Fatalf("doctor --json printed %+v, want ok %v and 9 checks", got, tc.wantOK)
			}
			if ck := got.Checks[2]; ck.Name != "lima" || ck.Status != tc.wantLima || !ck.Required || ck.Hint != "" {
				t.Errorf("Lima's check = %+v, want status %s, required, without a hint", ck, tc.wantLima)
			}
			if ck := got.Checks[8]; ck.Name != "memory" || ck.Status != statusWarn || ck.Required || ck.Hint != templateHint {
				t.Errorf("memory's check = %+v, want a warning, not required, with the template hint", ck)
			}
		})
	}
}

func TestDoctorInterrupted(t *testing.T) {
	cause := errors.New("interrupted")
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(cause)
	stdout, _, err := clitest.Run(ctx, newCommand(healthy().checker()), "")
	if err != cause || stdout != "" {
		t.Errorf("doctor = %v and printed %q, want %v and nothing", err, stdout, cause)
	}
}

func TestNearestExisting(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{dir, filepath.Join(dir, "a", "b")} {
		if got := nearestExisting(path); got != dir {
			t.Errorf("nearestExisting(%q) = %q, want %q", path, got, dir)
		}
	}
}

// TestMatchesTemplate checks that doctor asks for what the built-in template
// needs.
func TestMatchesTemplate(t *testing.T) {
	template, err := os.ReadFile("../instance/paddock.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"minimumLimaVersion: " + lima.MinVersion,
		fmt.Sprintf("memory: %dGiB", templateMemoryGiB),
		fmt.Sprintf("disk: %dGiB", templateDiskGiB),
	} {
		if !strings.Contains("\n"+string(template), "\n"+want+"\n") {
			t.Errorf("the built-in template does not have the line %q", want)
		}
	}
}
