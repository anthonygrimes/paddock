package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
)

func wantStatus(t *testing.T, want string, args ...string) {
	t.Helper()
	if got, _ := mustRun(t, append([]string{"status"}, args...)...); got != want {
		t.Errorf("status %q printed\n%s\nwant\n%s", args, got, want)
	}
}

// TestStatus follows a project through its life.
func TestStatus(t *testing.T) {
	vm, repo := setup(t)
	first := gitIn(t, repo, "rev-parse", "HEAD")
	wantError(t, clierr.ExitNotFound, "has not been added", "paddock project add", "status")
	mustRun(t, "add")
	work := vm.Project("app")
	wantStatus(t, "app in paddock: on main, no uncommitted changes\n\nmain at "+first[:7]+": nothing new\n")

	// Work on a branch of the VM's, and on the host's main.
	gitIn(t, work, "switch", "-q", "-c", "ai/x")
	var hashes []string
	for i := range 7 {
		hashes = append(hashes, commitAll(t, work, fmt.Sprintf("\x1b[2Jwork %d", i)))
	}
	if err := os.WriteFile(filepath.Join(work, "draft"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, "host")
	before := gitIn(t, repo, "count-objects")
	list := func(n int) string {
		var b strings.Builder
		for i := 6; i > 6-n; i-- {
			fmt.Fprintf(&b, "  %s \\x1b[2Jwork %d\n", hashes[i][:7], i)
		}
		return b.String()
	}
	head := "app in paddock: on ai/x, uncommitted changes to 1 file\n\nai/x at " + hashes[6][:7] + ": 7 commits to review\n"
	wantStatus(t, head+list(5)+"  ... and 2 more\n\nmain at "+first[:7]+": 1 commit to push\n")
	wantStatus(t, head+list(7), "--branch", "ai/x")
	if after := gitIn(t, repo, "count-objects"); after != before {
		t.Errorf("status copied objects to the host: %s, then %s", before, after)
	}

	var res statusResult
	stdout, _ := mustRun(t, "status", "--json")
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if b := res.Branches[0]; len(res.Branches) != 2 || res.Uncommitted != 1 || b.Name != "ai/x" || !b.CheckedOut || b.ToReview != 7 || len(b.Commits) != 5 || res.Branches[1].ToPush != 1 {
		t.Errorf("status --json = %+v", res)
	}

	mustRun(t, "pull", "--commit", hashes[6])
	mustRun(t, "push")
	wantStatus(t, "app in paddock: on ai/x, uncommitted changes to 1 file\n\nai/x at "+hashes[6][:7]+": accepted\n", "--branch", "ai/x")
	gitIn(t, work, "switch", "-q", "--detach")
	if got, _ := mustRun(t, "status", "--branch", "main"); !strings.HasPrefix(got, "app in paddock: no branch checked out, ") || !strings.HasSuffix(got, ": nothing new\n") {
		t.Errorf("status with a detached HEAD printed %q", got)
	}

	wantError(t, clierr.ExitNotFound, `named "ai"`, "", "status", "--branch", "ai") // only a part of a name
	wantError(t, clierr.ExitUsage, "not a valid branch name", "", "status", "--branch", "a..b")
	wantError(t, clierr.ExitUsage, "is empty", "project status --help", "status", "--branch", "")
	vm.SetStatus("Stopped")
	wantError(t, clierr.ExitConflict, "is not running", "paddock instance start", "status")
}
