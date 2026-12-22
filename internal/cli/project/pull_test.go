package project

import (
	"path/filepath"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
)

func TestPullRefusals(t *testing.T) {
	e := setupReview(t, nil)
	write(t, e.work, "a", "1\n")
	old := commitAll(t, e.work, "one")
	_ = e.fails(newPullCommand(lima.Client{}), clierr.ExitUsage, "--commit")
	_ = e.fails(newPullCommand(lima.Client{}), clierr.ExitUsage, "not the full hash", "--commit", old[:12])
	if _, _, err := paddock("pull", "--commit", old); err != nil {
		t.Fatal(err)
	}
	write(t, e.work, "a", "2\n")
	tip := commitAll(t, e.work, "two")
	if err := e.fails(newPullCommand(lima.Client{}), clierr.ExitConflict, "review it again", "--commit", old); err.Run != "paddock project review --branch ai/x" {
		t.Errorf("accepting an old commit suggests %q", err.Run)
	}

	tree := filepath.Join(t.TempDir(), "tree")
	gitIn(t, e.repo, "worktree", "add", "-q", tree, "paddock/ai/x")
	for _, preview := range []string{"--preview", "--preview=false"} {
		_ = e.fails(newPullCommand(lima.Client{}), clierr.ExitConflict, "is checked out in", "--commit", tip, preview)
	}
	write(t, tree, "mine", "x\n")
	mine := commitAll(t, tree, "mine")
	for _, preview := range []string{"--preview", "--preview=false"} {
		_ = e.fails(newPullCommand(lima.Client{}), clierr.ExitConflict, "has commits that", "--commit", tip, preview)
	}
	if got := gitIn(t, e.repo, "rev-parse", "paddock/ai/x"); got != mine {
		t.Errorf("the branch is at %s, want it left at %s", got, mine)
	}
	gitIn(t, e.repo, "worktree", "remove", "--force", tree)
	gitIn(t, e.repo, "branch", "-q", "-m", "paddock/ai/x", "paddock-old")
	gitIn(t, e.repo, "branch", "paddock")
	if err := e.fails(newPullCommand(lima.Client{}), clierr.ExitConflict, "git cannot create", "--commit", tip); err.Run != "git branch -m paddock <name>" {
		t.Errorf("a branch in the way suggests %q", err.Run)
	}
}

func TestPullJSON(t *testing.T) {
	e := setupReview(t, nil)
	write(t, e.work, "plain.go", "package plain\n")
	write(t, e.work, "script.sh", "x\n")
	tip := commitAll(t, e.work, "one")
	pull := func(args ...string) string {
		t.Helper()
		stdout, stderr := mustRun(t, append([]string{"pull", "--json", "--commit", tip}, args...)...)
		if stderr != "" {
			t.Errorf("pull --json %q printed %q to stderr, want nothing", args, stderr)
		}
		return stdout
	}
	want := func(outcome, preview, before, commits, flagged string) string {
		return `{"outcome":"` + outcome + `","preview":` + preview + `,"project":{"name":"app","instance":"paddock","path":"~/projects/app","branch":"ai/x","commit":"` + tip + `"},` +
			`"branch":"paddock/ai/x",` + before + `"commits":` + commits + `,"flagged":[` + flagged + `],"next":"git merge paddock/ai/x"}` + "\n"
	}
	const flagged = `{"path":"script.sh","status":"A","added":1,"deleted":0,"level":"when_used","reasons":["shell script"]}`
	if got, want := pull("--preview"), want("accepted", "true", "", "1", flagged); got != want {
		t.Errorf("pull --preview --json printed\n%s\nwant\n%s", got, want)
	}
	if got := gitIn(t, e.repo, "branch", "--list", "paddock/*"); got != "" {
		t.Errorf("pull --preview made the branch %q", got)
	}
	if got, want := pull(), want("accepted", "false", "", "1", flagged); got != want {
		t.Errorf("pull --json printed\n%s\nwant\n%s", got, want)
	}
	if got, want := pull(), want("up_to_date", "false", `"before":"`+tip+`",`, "0", ""); got != want {
		t.Errorf("pull --json again printed\n%s\nwant\n%s", got, want)
	}
}
