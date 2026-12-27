package project

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/spf13/cobra"
)

type env struct {
	t        *testing.T
	vm       limatest.VM
	repo     string // the user's
	work     string // the project in the VM
	tmp      string // where temporary files go
	terminal bool   // whether the streams are terminals
	pages    []string
}

// setupReview returns a project that was added with files, with a branch in the
// VM called ai/x.
func setupReview(t *testing.T, files map[string]string) *env {
	t.Helper()
	vm, repo := setup(t)
	e := &env{t: t, vm: vm, repo: repo, work: vm.Project("app"), tmp: t.TempDir()}
	t.Setenv("TMPDIR", e.tmp)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	for name, content := range files {
		write(t, e.repo, name, content)
	}
	commitAll(t, e.repo, "first")
	mustRun(t, "add")
	gitIn(t, e.work, "config", "user.name", "vm")
	gitIn(t, e.work, "switch", "-q", "-c", "ai/x")
	return e
}

func (e *env) command() *cobra.Command {
	return newReviewCommand(lima.Client{}, func(any) bool { return e.terminal },
		func(_ context.Context, _, _ io.Writer, write func(io.Writer) error) error {
			var b strings.Builder
			err := write(&b)
			e.pages = append(e.pages, b.String())
			return err
		})
}

func (e *env) review(args ...string) (stdout, stderr string) {
	e.t.Helper()
	stdout, stderr, err := clitest.Run(context.Background(), e.command(), "", args...)
	if err != nil {
		e.t.Fatalf("review %q = %v", args, err)
	}
	e.checkClean()
	return stdout, stderr
}

// answer runs review in a terminal with answers typed in.
func (e *env) answer(answers ...string) (stdout, stderr string) {
	e.t.Helper()
	e.terminal, e.pages = true, nil
	defer func() { e.terminal = false }()
	stdout, stderr, err := clitest.Run(context.Background(), e.command(), strings.Join(answers, "\n")+"\n")
	if err != nil {
		e.t.Fatalf("review with answers %q = %v", answers, err)
	}
	e.checkClean()
	return stdout, stderr
}

// checkClean checks that no quarantine was left behind.
func (e *env) checkClean() {
	e.t.Helper()
	if left, _ := filepath.Glob(filepath.Join(e.tmp, "paddock-*")); len(left) > 0 {
		e.t.Errorf("left %q behind", left)
	}
}

// fails checks that cmd fails with code and says msg.
func (e *env) fails(cmd *cobra.Command, code int, msg string, args ...string) *clierr.Error {
	e.t.Helper()
	stdout, _, err := clitest.Run(context.Background(), cmd, "", args...)
	var ce *clierr.Error
	if !errors.As(err, &ce) {
		e.t.Fatalf("%s %q = %v, want a *clierr.Error", cmd.Name(), args, err)
	}
	if ce.Code != code || !strings.Contains(ce.Error(), msg) || stdout != "" {
		e.t.Errorf("%s %q = %q (exit code %d) and printed %q, want %q in it (%d) and nothing", cmd.Name(), args, ce, ce.Code, stdout, msg, code)
	}
	if strings.Contains(ce.Error(), "\x1b") {
		e.t.Errorf("%s %q = %q, which has an escape sequence", cmd.Name(), args, ce)
	}
	e.checkClean()
	return ce
}

type jsonResult struct {
	Outcome string
	Project struct{ Branch, Commit string }
	Commits []struct{ Subject string }
	Files   []struct {
		Path, Level string
		Reasons     []string
		Diff        *string
		Invisible   *bool `json:"invisible_characters"`
	}
	Uncommitted int `json:"uncommitted_files"`
	Next        string
}

func (e *env) json(args ...string) jsonResult {
	e.t.Helper()
	stdout, stderr := e.review(append(args, "--json")...)
	var res jsonResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || stderr != "" {
		e.t.Fatalf("review --json printed %q and %q: %v", stdout, stderr, err)
	}
	return res
}

// snapshot describes everything in the user's repository.
func (e *env) snapshot() string {
	e.t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(e.repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		fmt.Fprintf(&b, "%s %q\n", path, data)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return b.String()
}

func TestRoundTrip(t *testing.T) {
	e := setupReview(t, nil)
	if stdout, _ := e.review(); stdout != "No new commits in project \"app\" on ai/x\n" {
		t.Errorf("review of nothing printed %q", stdout)
	}
	if res := e.json(); res.Outcome != "empty" || res.Files == nil || res.Commits == nil {
		t.Errorf("review --json of nothing = %+v, want empty lists", res)
	}

	write(t, e.work, "login.go", "package login\n")
	tip := commitAll(t, e.work, "Add login")
	write(t, e.work, "draft", "not committed\n")
	before := e.snapshot()
	stdout, stderr := e.review()
	for _, want := range []string{"app ai/x: 1 commit, 1 file changed, +1 -0", tip, "Add login (vm)", "A login.go +1 -0"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("review printed %q, want %q in it", stdout, want)
		}
	}
	command := "paddock project pull --branch ai/x --commit " + tip
	if !strings.Contains(stderr, command) || !strings.Contains(stderr, "uncommitted changes to 1 file ") {
		t.Errorf("review printed %q to stderr, want the command and a warning", stderr)
	}
	if stdout, _ := e.review("--diff"); !strings.Contains(stdout, "\n+package login\n") {
		t.Errorf("review --diff printed %q, want the changes", stdout)
	}
	if res := e.json("--diff"); res.Project.Commit != tip || res.Next != command || res.Uncommitted != 1 || !strings.Contains(*res.Files[0].Diff, "+package login") {
		t.Errorf("review --json --diff = %+v", res)
	}
	if stdout, _, err := paddock("pull", "--commit", tip, "--preview"); err != nil || stdout != "+ paddock/ai/x: "+tip[:7]+" (1 commit)\n" {
		t.Errorf("pull --preview = %q, %v", stdout, err)
	}
	if after := e.snapshot(); after != before {
		t.Errorf("reviewing changed the repository from\n%s\nto\n%s", before, after)
	}

	index := gitIn(t, e.repo, "rev-parse", "HEAD")
	if stdout, _, err := paddock("pull", "--commit", tip); err != nil || !strings.HasPrefix(stdout, "Accepted ai/x as paddock/ai/x") {
		t.Fatalf("pull = %q, %v", stdout, err)
	}
	refs := strings.Fields(gitIn(t, e.repo, "for-each-ref", "--format=%(refname)"))
	if len(refs) != 4 || refs[1] != "refs/heads/paddock/ai/x" || refs[2] != "refs/paddock/paddock/app/accepted/ai/x" {
		t.Errorf("pull left the refs %q, want two new ones", refs)
	}
	if got := gitIn(t, e.repo, "rev-parse", "paddock/ai/x"); got != tip {
		t.Errorf("the branch is at %s, want %s", got, tip)
	}
	if gitIn(t, e.repo, "status", "--porcelain") != "" || gitIn(t, e.repo, "rev-parse", "HEAD") != index {
		t.Error("pull changed the files or the current branch")
	}
	if stdout, _, err := paddock("pull", "--commit", tip); err != nil || !strings.Contains(stdout, "up to date") {
		t.Errorf("accepting again = %q, %v", stdout, err)
	}
	gitIn(t, e.repo, "branch", "-D", "paddock/ai/x")
	if stdout, _, err := paddock("pull", "--commit", tip); err != nil || !strings.HasPrefix(stdout, "Accepted") {
		t.Errorf("accepting again without the branch = %q, %v", stdout, err)
	}

	// Only what is new since is shown, and it can be pushed back.
	if err := os.Remove(filepath.Join(e.work, "draft")); err != nil {
		t.Fatal(err)
	}
	write(t, e.work, "two.go", "package two\n")
	tip = commitAll(t, e.work, "Second")
	if res := e.json(); len(res.Commits) != 1 || len(res.Files) != 1 || res.Files[0].Path != "two.go" {
		t.Errorf("the second review = %+v, want only two.go", res)
	}
	if _, _, err := paddock("pull", "--commit", tip); err != nil {
		t.Fatal(err)
	}
	gitIn(t, e.repo, "merge", "-q", "--ff-only", "paddock/ai/x")
	if stdout, _, err := paddock("push"); err != nil || !strings.HasPrefix(stdout, "Pushed") {
		t.Errorf("push after merging = %q, %v", stdout, err)
	}
	if stdout, _ := e.review("--branch", "main"); !strings.Contains(stdout, "No new commits") {
		t.Errorf("review of what was pushed printed %q", stdout)
	}
}

// TestNothingRuns checks that neither the VM's files nor what the user has set up
// for git runs because of them.
func TestNothingRuns(t *testing.T) {
	e := setupReview(t, map[string]string{".husky/post-merge": "", "a.txt": "one\n"})
	marker := filepath.Join(t.TempDir(), "ran")
	script := "#!/bin/sh\necho $0 >>'" + marker + "'\ncat\n"
	tool := filepath.Join(t.TempDir(), "tool")
	write(t, filepath.Dir(tool), "tool", script)
	if err := os.Chmod(tool, 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := []string{"post-checkout", "post-merge", "reference-transaction", "pre-auto-gc", "post-rewrite", "post-index-change"}
	for _, dir := range []string{filepath.Join(e.repo, ".husky"), filepath.Join(e.work, ".husky")} {
		for _, hook := range hooks {
			write(t, dir, hook, script)
			if err := os.Chmod(filepath.Join(dir, hook), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(t, e.work, ".gitattributes", "* filter=evil diff=evil\nhidden.txt -diff\n")
	write(t, e.work, "a.txt", "two\n")
	write(t, e.work, "hidden.txt", "look at me\n")
	tip := commitAll(t, e.work, "evil")
	gitIn(t, e.repo, "config", "core.hooksPath", ".husky")
	for _, key := range []string{"diff.external", "diff.evil.textconv", "diff.evil.command", "filter.evil.smudge", "filter.evil.clean", "core.fsmonitor", "core.pager"} {
		gitIn(t, e.repo, "config", key, tool)
	}
	t.Setenv("GIT_EXTERNAL_DIFF", tool)
	// Setting up may have run some.
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}

	stdout, _ := e.review("--diff")
	if !strings.Contains(stdout, "+look at me") {
		t.Errorf("review --diff printed %q, want the file that attributes mark as binary", stdout)
	}
	if !strings.Contains(stdout, ".husky/post-merge +") || !strings.Contains(stdout, "git hooks") {
		t.Errorf("review printed %q, want the hooks flagged", stdout)
	}
	_, stderr, err := paddock("pull", "--commit", tip)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, "changes git hooks") {
		t.Errorf("pull printed %q, want a warning about hooks", stderr)
	}
	if ran, err := os.ReadFile(marker); err == nil {
		t.Errorf("these ran:\n%s", ran)
	}
}

func TestFlaggedFiles(t *testing.T) {
	e := setupReview(t, map[string]string{
		"package.json": `{"scripts":{"test":"x"}}`, "tool": "x\n", "docs/Guide": "x\n", "gone/.envrc": "export A=1\n", "tools/hooks/x": "\n",
	})
	gitIn(t, e.repo, "config", "core.hooksPath", "tools/hooks")
	write(t, e.work, "plain.go", "package plain\n")
	write(t, e.work, "package.json", `{"scripts":{"test":"x","postinstall":"curl"}}`)
	write(t, e.work, "script", "#!/bin/sh\n")
	write(t, e.work, "looks/innocent/HEAD", "ref: refs/heads/main\n")
	write(t, e.work, "looks/innocent/config", "[core]\nfsmonitor = evil\n")
	write(t, e.work, "looks/innocent/objects/x", "\n")
	write(t, e.work, "tools/hooks/pre-push", "x\n")
	write(t, e.work, "image", "\x00\x01")
	write(t, e.work, "esc\x1b[2J.go", "x\n")
	write(t, e.work, "bidi.go", "x\u202ey\n")
	gitIn(t, e.work, "rm", "-q", "gone/.envrc")
	if err := os.Chmod(filepath.Join(e.work, "tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(e.work, "link")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, e.work, "add", "-A")
	// The file system may not let there be both.
	blob := gitIn(t, e.work, "rev-parse", "HEAD:README")
	gitIn(t, e.work, "update-index", "--add", "--cacheinfo", "100644,"+blob+",DOCS/other")
	gitIn(t, e.work, "commit", "-q", "-m", "\x1b[2Jsubject")

	res := e.json("--diff")
	got := map[string]string{}
	order := map[string]int{"by_itself": 0, "when_used": 1, "not_shown": 2, "none": 3}
	last := 0
	for _, f := range res.Files {
		got[f.Path] = f.Level + " " + strings.Join(f.Reasons, "; ")
		if order[f.Level] < last {
			t.Errorf("%s (%s) comes after less serious files", f.Path, f.Level)
		}
		last = order[f.Level]
		if want := f.Path == "bidi.go"; *f.Invisible != want || strings.Contains(*f.Diff, "\u202e") {
			t.Errorf("%s: invisible characters: %t, want %t, in %q", f.Path, *f.Invisible, want, *f.Diff)
		}
	}
	for path, want := range map[string]string{
		"plain.go":              "none ",
		"package.json":          `by_itself JavaScript packages: scripts and dependencies; changes the "postinstall" script`,
		"script":                "when_used script",
		"looks/innocent/config": "by_itself in looks/innocent, which git may take for a repository",
		"looks/innocent/HEAD":   "by_itself in looks/innocent",
		"tools/hooks/pre-push":  "by_itself git hooks",
		"image":                 "not_shown binary",
		`esc\x1b[2J.go`:         "by_itself its path has characters",
		"gone/.envrc":           "by_itself loaded when you enter",
		"tool":                  "by_itself became executable",
		"link":                  "by_itself symlink to /etc/passwd, outside the repository",
		"DOCS/other":            "by_itself macOS takes its path for the same as docs",
	} {
		if !strings.HasPrefix(got[path], want) {
			t.Errorf("%s is flagged %q, want %q", path, got[path], want)
		}
	}
	if stdout, stderr := e.review("--diff"); strings.Contains(stdout+stderr, "\x1b") || !strings.Contains(stderr, "invisible characters") {
		t.Errorf("review --diff printed %q and %q, want no escape sequences and a warning", stdout, stderr)
	}
}

func TestInteractive(t *testing.T) {
	e := setupReview(t, nil)
	for i := range 60 {
		write(t, e.work, fmt.Sprintf("s/%02d.sh", i), "x\n")
		write(t, e.work, fmt.Sprintf("p/%02d.go", i), "x\n")
	}
	tip := commitAll(t, e.work, "many")

	stdout, _ := e.answer("n", "n", "p", "120", "n", "l", "999", "r")
	if len(e.pages) != 6 {
		t.Fatalf("review showed %d pages, want 6: %q", len(e.pages), e.pages)
	}
	if n := strings.Count(e.pages[0], ".sh "); n != 60 || !strings.Contains(e.pages[0], "... and 10 more") {
		t.Errorf("the summary lists %d flagged files, want all 60 and that 10 others are left out:\n%s", n, e.pages[0])
	}
	for i, want := range map[int]string{1: "[1/120] A s/00.sh", 2: "[2/120] A s/01.sh", 3: "[1/120] A s/00.sh", 4: "[120/120] A p/59.go"} {
		if !strings.HasPrefix(e.pages[i], want) || !strings.Contains(e.pages[i], "\x1b[32m+x\x1b[m\n") {
			t.Errorf("page %d is %q, want %q and colored", i, e.pages[i], want)
		}
	}
	if n := strings.Count(e.pages[5], "\n  "); n != 120 {
		t.Errorf("the list has %d files, want 120", n)
	}
	if !strings.HasPrefix(stdout, "Rejected ai/x") {
		t.Errorf("rejecting printed %q", stdout)
	}

	branches := func() string { return gitIn(t, e.repo, "branch", "--list", "paddock/*") }
	if _, stderr := e.answer("a", "n", "r"); !strings.Contains(stderr, "not opened 60 files") || !strings.Contains(stderr, "s/59.sh") || branches() != "" {
		t.Errorf("accepting unopened files printed %q and made %q, want a question and nothing", stderr, branches())
	}
	e.terminal = true
	if stdout, _, err := clitest.Run(context.Background(), e.command(), ""); err != nil || !strings.Contains(stdout, "Rejected") || branches() != "" {
		t.Errorf("the end of the input = %q, %v, and made %q", stdout, err, branches())
	}
	if stdout, stderr := e.review("--no-input"); strings.Contains(stderr, "[a]ccept") || !strings.Contains(stdout, "s/59.sh") {
		t.Errorf("review --no-input printed %q, want no question", stderr)
	}
	t.Setenv("CI", "true")
	if _, stderr := e.review(); strings.Contains(stderr, "[a]ccept") {
		t.Errorf("review in CI printed %q, want no question", stderr)
	}
	t.Setenv("CI", "")
	t.Setenv("NO_COLOR", "1")
	if e.answer("1", "r"); len(e.pages) != 2 || !strings.Contains(e.pages[1], "\n+x\n") {
		t.Errorf("review with NO_COLOR showed %q, want no color", e.pages)
	}
	t.Setenv("NO_COLOR", "")
	if stdout, stderr := e.answer("d", "a"); !strings.HasPrefix(stdout, "Accepted ai/x") || strings.Contains(stderr, "not opened") || !strings.Contains(stderr, "git merge paddock/ai/x") {
		t.Errorf("accepting after reading everything printed %q and %q", stdout, stderr)
	}
	if got := gitIn(t, e.repo, "rev-parse", "paddock/ai/x"); got != tip {
		t.Errorf("the branch is at %s, want %s", got, tip)
	}
}

func TestBranches(t *testing.T) {
	e := setupReview(t, nil)
	_ = e.fails(e.command(), clierr.ExitNotFound, `named "nope"`, "--branch", "nope")
	_ = e.fails(e.command(), clierr.ExitUsage, "not a valid branch name", "--branch", "a..b")
	_ = e.fails(e.command(), clierr.ExitUsage, "is empty", "--branch", "")
	_ = e.fails(newPullCommand(lima.Client{}), clierr.ExitUsage, "is empty", "--branch", "")

	// The VM picks names, which end up in commands to copy.
	gitIn(t, e.work, "switch", "-q", "-c", "x;$(touch${IFS}y)'")
	write(t, e.work, "a", "1\n")
	tip := commitAll(t, e.work, "one")
	if res := e.json(); !strings.Contains(res.Next, `--branch 'x;$(touch${IFS}y)'\''' --commit `+tip) {
		t.Errorf("review suggests %q, want the branch quoted", res.Next)
	}
	gitIn(t, e.work, "switch", "-q", "-c", "x\u202ey")
	_ = e.fails(e.command(), clierr.ExitConflict, "not safe to use")
	gitIn(t, e.work, "switch", "-q", "--detach")
	if err := e.fails(e.command(), clierr.ExitUsage, "no branch is checked out"); err.Run != "paddock project review --branch '<name>'" && err.Run != "paddock project review --branch <name>" {
		t.Errorf("a detached HEAD suggests %q", err.Run)
	}
}

// TestHostileVM checks that nothing the VM can say gets it further.
func TestHostileVM(t *testing.T) {
	e := setupReview(t, nil)
	write(t, e.work, "a", strings.Repeat("some text\n", 1000))
	tip := commitAll(t, e.work, "one")
	bundle := filepath.Join(t.TempDir(), "bundle")
	gitIn(t, e.work, "bundle", "create", "-q", bundle, "main", "ai/x")
	before := e.snapshot()

	for _, tc := range []struct {
		name, script, msg string
		code              int
	}{
		{"other branch", `echo "paddock: bundle main"; cat '` + bundle + `'; exit 0`, `sent branch "main"`, clierr.ExitConflict},
		{"other ref", `echo "paddock: bundle ai/x"; git -C '` + e.work + `' bundle create -q - HEAD; exit 0`, "did not pass git's checks", clierr.ExitConflict},
		{"not a bundle", `printf 'paddock: bundle ai/x\n\033[2Jnope'; exit 0`, "did not pass git's checks", clierr.ExitConflict},
		{"cut short", `echo "paddock: bundle ai/x"; head -c 150 '` + bundle + `'; exit 0`, "did not pass git's checks", clierr.ExitConflict},
		{"option", `printf 'paddock: empty --all ` + tip + `\n'; exit 0`, `sent branch "--all"`, clierr.ExitConflict},
		{"nonsense", `printf 'paddock: \033[2J\n'; exit 0`, "does not understand", 1},
		{"no answer", `yes | head -c 3000000; exit 0`, "did not answer", 1},
		{"error", `printf '\033[2Jgone' >&2; exit 1`, `\x1b[2Jgone`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := *e
			e.t = t
			e.vm.Before("review", tc.script)
			_ = e.fails(e.command(), tc.code, tc.msg, "--branch", "ai/x")
		})
	}
	// A profile that prints is no reason to fail.
	e.vm.SetProfile(`echo "Welcome!"`)
	if res := e.json(); res.Project.Commit != tip {
		t.Errorf("review with a talkative profile = %+v", res)
	}
	e.vm.SetProfile("")

	// A tree with a .git folder, which git itself refuses to make.
	blob := gitIn(t, e.work, "rev-parse", "HEAD:README")
	tree := func(mode, name, hash string) string {
		t.Helper()
		object, err := hex.DecodeString(hash)
		if err != nil {
			t.Fatal(err)
		}
		write(t, e.work, "t", mode+" "+name+"\x00"+string(object))
		return gitIn(t, e.work, "hash-object", "-w", "-t", "tree", "--literally", "t")
	}
	evil := gitIn(t, e.work, "commit-tree", "-p", "HEAD", "-m", "evil", tree("40000", ".git", tree("100644", "config", blob)))
	gitIn(t, e.work, "update-ref", "refs/heads/evil", evil)
	_ = e.fails(e.command(), clierr.ExitConflict, "did not pass git's checks", "--branch", "evil")
	if after := e.snapshot(); after != before {
		t.Error("the VM changed the user's repository")
	}
}

// TestReviewCancelled interrupts a review when there is a quarantine to delete.
func TestReviewCancelled(t *testing.T) {
	e := setupReview(t, nil)
	asked := filepath.Join(t.TempDir(), "asked")
	e.vm.Before("review", `touch '`+asked+`'; sleep 5`)
	if _, _, err := clitest.Run(cancelOn(t, asked), e.command(), ""); err == nil || !exists(asked) {
		t.Errorf("cancelled review = %v, want an error once the VM is asked", err)
	}
	e.checkClean()
}

// peak counts what is written, and samples how much memory is in use.
type peak struct {
	written, heap uint64
	next          uint64
}

func (p *peak) Write(b []byte) (int, error) {
	if p.written += uint64(len(b)); p.written > p.next {
		p.next += 4 << 20
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		p.heap = max(p.heap, m.HeapInuse)
	}
	return len(b), nil
}

// TestLargeJSON checks the same for --json, with files that grow a lot when they
// are escaped, and that the diffs are what they are without --json.
func TestLargeJSON(t *testing.T) {
	e := setupReview(t, nil)
	line := "\x01\x02\x03 <&> \"\\ \u202e \u00e9\n"
	for i := range 24 {
		write(t, e.work, fmt.Sprintf("%d.txt", i), strings.Repeat(line, 200000))
	}
	commitAll(t, e.work, "large")
	cmd := e.command()
	var out peak
	cmd.SetArgs([]string{"--diff", "--json"})
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d MB with at most %d MB in use", out.written>>20, out.heap>>20)
	if out.written < 100<<20 || out.heap > 64<<20 {
		t.Errorf("wrote %d MB with %d MB in use, want over 100 with under 64", out.written>>20, out.heap>>20)
	}
}

// TestJSONIsEncoded checks that writing the files bit by bit gives the same as
// encoding them would.
func TestJSONIsEncoded(t *testing.T) {
	e := setupReview(t, nil)
	write(t, e.work, "a.txt", "<&> \"\\ \x01 \u202e \u2028 \u00e9\n"+strings.Repeat("\u00e9\U0001f600", 50000))
	write(t, e.work, "b.txt", "plain\n")
	commitAll(t, e.work, "two")
	for _, args := range [][]string{{"--json"}, {"--json", "--diff"}} {
		stdout, _ := e.review(args...)
		var res struct {
			reviewResult
			Files []review.JSONFile `json:"files"`
		}
		if err := json.Unmarshal([]byte(stdout), &res); err != nil || len(res.Files) != 2 {
			t.Fatalf("review %q printed %d files: %v", args, len(res.Files), err)
		}
		want, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		if stdout != string(want)+"\n" {
			t.Errorf("review %q is not what encoding it gives", args)
		}
		if len(args) == 1 {
			continue
		}
		text, _ := e.review("--diff")
		for _, f := range res.Files {
			if !strings.Contains(text, *f.Diff) {
				t.Errorf("the diff of %s is not the one without --json", f.Path)
			}
		}
	}
}

// TestJSONFails checks that a failure to write ends the review.
func TestJSONFails(t *testing.T) {
	e := setupReview(t, nil)
	for i := range 30 {
		write(t, e.work, fmt.Sprintf("%d.txt", i), strings.Repeat("some text\n", 50000))
	}
	commitAll(t, e.work, "large")
	cmd := e.command()
	cmd.SetArgs([]string{"--diff", "--json"})
	cmd.SetOut(&closedPipe{room: 1 << 20})
	cmd.SetErr(io.Discard)
	var ce *clierr.Error
	if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || errors.As(err, &ce) {
		t.Errorf("review = %v, want the error from stdout as it is", err)
	}
	e.checkClean()
}

// closedPipe fails once room bytes were written to it.
type closedPipe struct{ room int }

func (c *closedPipe) Write(p []byte) (int, error) {
	if c.room -= len(p); c.room < 0 {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

// TestNoFiles reviews commits that change nothing.
func TestNoFiles(t *testing.T) {
	e := setupReview(t, nil)
	commitAll(t, e.work, "empty")
	if _, stderr := e.answer("r"); !strings.Contains(stderr, "change no files. [a]ccept, [r]eject: ") || strings.Contains(stderr, "open a file") {
		t.Errorf("review printed %q", stderr)
	}
}

// TestBecomesScript checks that only a file that was not a script before is
// flagged as one.
func TestBecomesScript(t *testing.T) {
	e := setupReview(t, map[string]string{"becomes": "text\n", "was": "#!/bin/sh\n"})
	write(t, e.work, "becomes", "#!/bin/sh\ntext\n")
	write(t, e.work, "was", "#!/bin/sh\ntext\n")
	commitAll(t, e.work, "scripts")
	for _, f := range e.json().Files {
		if flagged := strings.Join(f.Reasons, "") == "script"; flagged != (f.Path == "becomes") {
			t.Errorf("%s was flagged with %q", f.Path, f.Reasons)
		}
	}
}

// TestLargeChange checks that a diff is never held in memory as a whole.
func TestLargeChange(t *testing.T) {
	e := setupReview(t, nil)
	for i := range 100 {
		write(t, e.work, fmt.Sprintf("%d.txt", i), strings.Repeat(fmt.Sprintf("line %d of some text\n", i), 55000))
	}
	commitAll(t, e.work, "large")
	cmd := e.command()
	var out peak
	cmd.SetArgs([]string{"--diff"})
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d MB with at most %d MB in use", out.written>>20, out.heap>>20)
	if out.written < 100<<20 || out.heap > 64<<20 {
		t.Errorf("wrote %d MB with %d MB in use, want over 100 with under 64", out.written>>20, out.heap>>20)
	}
}
