package preflight

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

func TestInstance(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name     string
		client   *limatest.Fake
		wantErr  error // the cause, if any
		wantCode int
		wantRun  string
	}{
		{
			name:   "exists",
			client: limatest.New(lima.StatusRunning),
		},
		{
			name:     "no Lima",
			client:   &limatest.Fake{Errs: map[string]error{"Available": lima.ErrNotInstalled}},
			wantErr:  lima.ErrNotInstalled,
			wantCode: clierr.ExitConflict,
		},
		{
			name:     "no instance",
			client:   &limatest.Fake{},
			wantCode: clierr.ExitNotFound,
			wantRun:  "paddock instance create",
		},
		{
			name:     "list fails",
			client:   &limatest.Fake{Errs: map[string]error{"InstanceExists": boom}},
			wantErr:  boom,
			wantCode: clierr.ExitRuntime,
		},
		{
			name:     "unreadable instance",
			client:   &limatest.Fake{VM: &lima.Instance{Name: "paddock"}, Errs: map[string]error{"Instance": boom}},
			wantErr:  boom,
			wantCode: clierr.ExitRuntime,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Instance(context.Background(), tc.client, "paddock")
			if tc.wantCode == clierr.ExitOK {
				if err != nil || got != *tc.client.VM {
					t.Errorf("Instance() = %+v, %v, want %+v, nil", got, err, *tc.client.VM)
				}
				return
			}
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("Instance() = %#v, want a *clierr.Error", err)
			}
			if e.Code != tc.wantCode || e.Run != tc.wantRun || !errors.Is(err, tc.wantErr) && tc.wantErr != nil {
				t.Errorf("Instance() = %#v, want code %d, run %q and cause %v", e, tc.wantCode, tc.wantRun, tc.wantErr)
			}
		})
	}
}

func TestLimaVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		lima limatest.Fake
		want string // a part of the error, or empty for none
	}{
		{"supported", limatest.Fake{}, ""},
		{"unknown version", limatest.Fake{LimaVersion: "HEAD-abc123"}, ""},
		{"too old", limatest.Fake{LimaVersion: "2.2.9"}, "Lima 2.2.9 is too old; install Lima " + lima.MinVersion},
		{"missing", limatest.Fake{Errs: map[string]error{"Available": lima.ErrNotInstalled}}, "not installed"},
		{"broken", limatest.Fake{Errs: map[string]error{"Version": errors.New("boom")}}, "could not run Lima"},
	} {
		err := LimaVersion(context.Background(), &tc.lima)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: LimaVersion() = %v, want nil", tc.name, err)
			}
			continue
		}
		if clierr.ExitCode(err) != clierr.ExitConflict || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: LimaVersion() = %v, want a conflict with %q in it", tc.name, err, tc.want)
		}
	}
}

func TestRunningInstance(t *testing.T) {
	if _, err := RunningInstance(context.Background(), limatest.New(lima.StatusRunning), "paddock"); err != nil {
		t.Errorf("RunningInstance() = %v, want nil", err)
	}
	_, err := RunningInstance(context.Background(), limatest.New(lima.StatusStopped), "paddock")
	var e *clierr.Error
	if !errors.As(err, &e) || e.Code != clierr.ExitConflict || e.Run != "paddock instance start" {
		t.Errorf("RunningInstance() of a stopped instance = %#v, want a conflict that suggests starting it", err)
	}
}

// fakeGit is a gitChecker.
type fakeGit struct {
	version             string
	missing, versionErr error
}

func (g fakeGit) Available(context.Context) error         { return g.missing }
func (g fakeGit) Version(context.Context) (string, error) { return g.version, g.versionErr }

func TestGit(t *testing.T) {
	for _, tc := range []struct {
		name string
		git  fakeGit
		want string // a part of the error, or empty for none
	}{
		{"supported", fakeGit{version: git.MinVersion}, ""},
		{"unknown version", fakeGit{version: "next"}, ""},
		{"too old", fakeGit{version: "2.45.9"}, "too old"},
		{"missing", fakeGit{missing: git.ErrNotInstalled}, "not installed"},
		{"no developer tools", fakeGit{missing: git.ErrNoDeveloperTools}, "not installed"},
		{"broken", fakeGit{versionErr: errors.New("boom")}, "could not run git"},
	} {
		err := Git(context.Background(), tc.git)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: Git() = %v, want nil", tc.name, err)
			}
			continue
		}
		if clierr.ExitCode(err) != clierr.ExitConflict || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Git() = %v, want a conflict with %q in it", tc.name, err, tc.want)
		}
	}
}
