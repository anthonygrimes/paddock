package project

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/quarantine"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/spf13/cobra"
)

const (
	maxReviewCommits = 20 // how many commits the summary lists
	maxReviewFiles   = 50 // how many files it lists that are not flagged
	// maxFlagged is how many flagged files it lists before it is shown in the
	// pager, if there is someone to use that. It never leaves any out.
	maxFlagged = 50
)

type reviewOptions struct {
	branch   string // the branch in the VM, or "" for the one checked out there
	instance string
	diff     bool
	json     bool
	noInput  bool
}

// reviewResult is what --json prints, followed by "files": a list of
// review.JSONFile.
type reviewResult struct {
	Outcome string         `json:"outcome"` // "changes" or "empty"
	Project output.Project `json:"project"`
	Base    string         `json:"base,omitempty"` // the commit that the files are compared with
	Commits []reviewCommit `json:"commits"`        // newest first
	// Uncommitted is the number of files with uncommitted changes, which are not
	// reviewed. It is left out if the instance could not tell.
	Uncommitted *int   `json:"uncommitted_files,omitempty"`
	Next        string `json:"next,omitempty"` // the command that pulls the commits
}

type reviewCommit struct {
	Commit  string `json:"commit"`
	Author  string `json:"author"`
	Subject string `json:"subject"`
}

// reviewer is one run of the review command.
type reviewer struct {
	opts   reviewOptions
	color  bool
	ask    bool // whether there is someone to ask
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	show   func(ctx context.Context, stdout, stderr io.Writer, write func(io.Writer) error) error

	work   *quarantine.Work
	files  []review.File
	opened []bool // whether the user has seen the changes to each of files
}

func newReviewCommand(client lima.Client, isTerminal func(stream any) bool, show func(context.Context, io.Writer, io.Writer, func(io.Writer) error) error) *cobra.Command {
	var opts reviewOptions
	cmd := &cobra.Command{
		Use:   "review [path]",
		Short: "Review a project's new commits in its instance",
		Long: `Review the commits that a project's branch in an instance has and the host does
not, before any of it reaches your repository. The path is that of the project's
git repository on the host; without one, that is the repository that holds the
current directory. The instance must be running.

review copies the commits to a temporary repository, which it deletes when it is
done. It never writes the VM's files to disk as files, so that no editor, hook or
other tool can run them, and shows control characters as escapes.

It lists the new commits and the files they change. Files that could run code on
the host come first, with the reason. That list is a guide: a file that is not
flagged can do harm too. The changes shown are those between the last commit that
the host has and the branch's tip, not those of each commit.

In a terminal you can then read the changes to each file, and accept or reject
them. Accepting is what "paddock project pull" does: it creates the branch
paddock/<branch> and changes no files. Rejecting changes nothing, in the VM
either. With --diff, --json or --no-input, in CI, or when a standard stream is
not a terminal, review does not ask, and changes nothing.

Only commits are reviewed. review warns about uncommitted changes in the VM.

With --json, the result is printed to stdout as one JSON object, and errors are
printed to stderr as JSON. If review fails, that object may be cut short.`,
		Example: `  # Review the branch that is checked out in the instance
  paddock project review

  # Print all changes on another branch
  paddock project review --branch ai/login --diff

  # List the files that can run by themselves
  paddock project review --json | jq -r '.files[] | select(.level == "by_itself") | .path'`,
		Args: argcheck.Path,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if err := argcheck.BranchFlag(cmd, "use the one checked out in the instance"); err != nil {
				return err
			}
			r := reviewer{
				opts:   opts,
				stdin:  cmd.InOrStdin(),
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(cmd.ErrOrStderr(), opts.json),
				show:   show,
			}
			terminal := isTerminal(r.stdout)
			r.color = terminal && !opts.json && style.Allowed()
			r.ask = terminal && !opts.diff && !opts.json && !opts.noInput && prompt.Interactive(isTerminal, cmd.InOrStdin(), cmd.ErrOrStderr())
			return r.run(cmd.Context(), client, argcheck.PathFrom(args))
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.branch, "branch", "", "the `branch` in the instance (default: the one checked out there)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVar(&opts.diff, "diff", false, "print the changes to every file too")
	f.BoolVar(&opts.json, "json", false, "print the result as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything")
	complete.InstanceBranchFlag(cmd, &opts.instance)
	complete.InstanceFlag(cmd)
	return cmd
}

func (r *reviewer) run(ctx context.Context, client lima.Client, path string) (err error) {
	r.work, err = quarantine.Open(ctx, client, quarantine.Options{
		Verb: "review", Instance: r.opts.instance, Path: path, Branch: r.opts.branch, Progress: r.stderr,
	})
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := r.work.Close(); err == nil {
			err = closeErr
		}
	}()
	if r.files, err = r.work.Files(ctx); err != nil {
		return err
	}
	r.opened = make([]bool, len(r.files))
	if r.opts.json {
		return r.writeJSON(ctx)
	}

	if r.work.Uncommitted > 0 {
		style.Warning(r.stderr, "uncommitted changes to %s in the instance are not reviewed; commit them there first if you want them", output.Count(r.work.Uncommitted, "file"))
	}
	if r.work.Empty {
		_, err := fmt.Fprintf(r.stdout, "No new commits in project %q on %s\n", r.work.Project, r.work.Branch)
		return err
	}
	summary := func(w io.Writer) error { return r.writeSummary(ctx, w) }
	if r.ask && len(review.Flagged(r.files)) > maxFlagged {
		err = r.show(ctx, r.stdout, r.stderr, summary)
	} else {
		err = summary(r.stdout)
	}
	if err != nil {
		return err
	}
	if r.ask {
		return r.converse(ctx)
	}
	if r.opts.diff {
		if _, err := fmt.Fprintln(r.stdout); err != nil {
			return err
		}
		invisible, err := r.writePatch(ctx, nil, r.stdout)
		if err != nil {
			return err
		}
		r.warnInvisible(invisible)
	}
	style.Hint(r.stderr, "pull these commits with: %s", r.work.PullCommand())
	return nil
}

func (r *reviewer) writeSummary(ctx context.Context, w io.Writer) error {
	commits, err := r.work.Log(ctx, maxReviewCommits)
	if err != nil {
		return err
	}
	added, deleted := 0, 0
	for _, f := range r.files {
		added += f.Added
		deleted += f.Deleted
	}
	base := "nothing, as they share no history"
	if r.work.Base != "" {
		base = git.Short(r.work.Base)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s: %s, %s changed, +%d -%d\n", r.work.Project, r.work.Branch,
		output.Count(r.work.Commits, "commit"), output.Count(len(r.files), "file"), added, deleted)
	fmt.Fprintf(&b, "%s compared with %s\n\nCommits:\n", r.work.Tip, base)
	for _, c := range commits {
		fmt.Fprintf(&b, "  %s %s (%s)\n", git.Short(c.Hash), escape.Line(c.Subject), escape.Line(c.Author))
	}
	if more := r.work.Commits - len(commits); more > 0 {
		fmt.Fprintf(&b, "  ... and %d more\n", more)
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	return review.WriteList(w, r.files, maxReviewFiles)
}

// writePatch writes the changes to file, or to all files if it is nil. It reports
// whether they have invisible characters, which it writes as escapes.
func (r *reviewer) writePatch(ctx context.Context, file *review.File, w io.Writer) (invisible bool, err error) {
	var color io.WriteCloser
	if r.color {
		color = review.NewColorWriter(w)
		w = color
	}
	// Escape first, so that the only escape sequences are the colors.
	esc := escape.NewWriter(w)
	if err := r.work.Patch(ctx, file, esc); err != nil {
		return false, err
	}
	if err := esc.Close(); err != nil {
		return false, err
	}
	if color != nil {
		err = color.Close()
	}
	return esc.Invisible(), err
}

func (r *reviewer) warnInvisible(found bool) {
	if found {
		style.Warning(r.stderr, `there are invisible characters in these changes, shown as escapes such as \u202e; they can make code look different from what it does`)
	}
}

// converse asks what to look at until the user accepts or rejects.
func (r *reviewer) converse(ctx context.Context) error {
	in := prompt.NewReader(r.stdin)
	at := -1 // the file that was opened last
	question := fmt.Sprintf("\n[1-%d] open a file, [n]ext, [p]revious, [l]ist, whole [d]iff, [a]ccept, [r]eject: ", len(r.files))
	if len(r.files) == 0 {
		question = "\nThese commits change no files. [a]ccept, [r]eject: "
	}
	for {
		answer, ok, err := in.Ask(ctx, r.stderr, question)
		if err != nil {
			return err
		}
		if !ok && answer == "" {
			return r.reject()
		}
		switch answer = strings.ToLower(answer); answer {
		case "", "n", "next":
			if at+1 >= len(r.files) {
				_, _ = fmt.Fprintln(r.stderr, "That was the last file.")
				continue
			}
			at++
			err = r.open(ctx, at)
		case "p", "prev", "previous":
			if at <= 0 {
				_, _ = fmt.Fprintln(r.stderr, "There is no file before this one.")
				continue
			}
			at--
			err = r.open(ctx, at)
		case "l", "list":
			err = r.show(ctx, r.stdout, r.stderr, func(w io.Writer) error { return review.WriteList(w, r.files, -1) })
		case "d", "diff":
			err = r.openAll(ctx)
		case "a", "accept":
			sure, err := r.confirm(ctx, in)
			if err != nil {
				return err
			}
			if sure {
				return r.accept(ctx)
			}
		case "r", "reject", "q", "quit":
			return r.reject()
		default:
			var n int
			if _, scanErr := fmt.Sscanf(answer, "%d", &n); scanErr != nil || fmt.Sprint(n) != answer || n < 1 || n > len(r.files) {
				_, _ = fmt.Fprintf(r.stderr, "%q is not one of the choices.\n", answer)
				continue
			}
			at = n - 1
			err = r.open(ctx, at)
		}
		if err != nil {
			return err
		}
	}
}

// open shows the changes to a file.
func (r *reviewer) open(ctx context.Context, i int) error {
	f := &r.files[i]
	var invisible bool
	err := r.show(ctx, r.stdout, r.stderr, func(w io.Writer) error {
		if _, err := fmt.Fprintf(w, "[%d/%d] %s\n\n", i+1, len(r.files), f); err != nil {
			return err
		}
		var err error
		invisible, err = r.writePatch(ctx, f, w)
		return err
	})
	if err != nil {
		return err
	}
	r.opened[i] = true
	_, _ = fmt.Fprintf(r.stderr, "[%d/%d] %s\n", i+1, len(r.files), f)
	r.warnInvisible(invisible)
	return nil
}

func (r *reviewer) openAll(ctx context.Context) error {
	var invisible bool
	err := r.show(ctx, r.stdout, r.stderr, func(w io.Writer) error {
		var err error
		invisible, err = r.writePatch(ctx, nil, w)
		return err
	})
	if err != nil {
		return err
	}
	for i := range r.opened {
		r.opened[i] = true
	}
	r.warnInvisible(invisible)
	return nil
}

// confirm asks whether to accept flagged files that were not opened, if there are
// any.
func (r *reviewer) confirm(ctx context.Context, in *prompt.Reader) (bool, error) {
	var unopened []string
	for i, f := range review.Flagged(r.files) {
		if !r.opened[i] {
			unopened = append(unopened, "  "+f.String())
		}
	}
	if len(unopened) == 0 {
		return true, nil
	}
	_, _ = fmt.Fprintf(r.stderr, "You have not opened %s that can run code or cannot be shown:\n%s\n", output.Count(len(unopened), "file"), strings.Join(unopened, "\n"))
	return in.Confirm(ctx, r.stderr, "Accept anyway?")
}

func (r *reviewer) accept(ctx context.Context) error {
	acceptance, err := r.work.Accept(ctx, false)
	if err != nil {
		return err
	}
	return printAcceptance(r.stdout, r.stderr, r.work, acceptance, r.files, false, true)
}

func (r *reviewer) reject() error {
	_, err := fmt.Fprintf(r.stdout, "Rejected %s at %s: nothing was changed here or in the instance\n", r.work.Branch, git.Short(r.work.Tip))
	return err
}

// writeJSON writes the result as it reads the files, as their diffs may be too
// much to keep. If it fails, what it wrote is cut short.
func (r *reviewer) writeJSON(ctx context.Context) error {
	commits, err := r.work.Log(ctx, -1)
	if err != nil {
		return err
	}
	res := reviewResult{Outcome: "empty", Project: r.work.Output(), Base: r.work.Base, Commits: []reviewCommit{}}
	if !r.work.Empty {
		res.Outcome, res.Next = "changes", r.work.PullCommand()
	}
	for _, c := range commits {
		res.Commits = append(res.Commits, reviewCommit{Commit: c.Hash, Author: escape.Line(c.Author), Subject: escape.Line(c.Subject)})
	}
	if r.work.Uncommitted >= 0 {
		res.Uncommitted = &r.work.Uncommitted
	}
	head, err := json.Marshal(res)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(r.stdout, `%s,"files":[`, strings.TrimSuffix(string(head), "}")); err != nil {
		return err
	}
	separator := ""
	for batch := range slices.Chunk(r.files, runtime.NumCPU()) {
		if err := r.writeFiles(ctx, batch, separator); err != nil {
			return err
		}
		separator = ","
	}
	_, err = fmt.Fprintln(r.stdout, "]}")
	return err
}

// writeFiles writes files as JSON, each after a separator: the given one for the
// first. It reads their diffs at the same time, but only a little ahead of what
// it has written.
func (r *reviewer) writeFiles(ctx context.Context, files []review.File, separator string) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()

	pipes := make([]*io.PipeReader, len(files))
	for i := range files {
		pr, pw := io.Pipe()
		defer func() { _ = pr.Close() }() // so that no write to it waits forever
		pipes[i] = pr
		wg.Go(func() {
			w := bufio.NewWriterSize(pw, 64<<10)
			err := r.writeFile(ctx, &files[i], w)
			if err == nil {
				err = w.Flush()
			}
			if err != nil {
				err = clierr.Unexpected(err, "could not read the changes to a file")
			}
			pw.CloseWithError(err) // io.EOF if nil
		})
	}
	for _, pr := range pipes {
		if _, err := io.WriteString(r.stdout, separator); err != nil {
			return err
		}
		separator = ","
		if _, err := io.Copy(r.stdout, pr); err != nil {
			return err
		}
	}
	return nil
}

// writeFile writes a file as JSON, with its diff if that was asked for. The result
// is that of encoding a [review.JSONFile], whose last keys are about the diff.
func (r *reviewer) writeFile(ctx context.Context, file *review.File, w io.Writer) error {
	data, err := json.Marshal(review.NewJSONFile(*file))
	if err != nil {
		return err
	}
	if !r.opts.diff {
		_, err := w.Write(data)
		return err
	}
	if _, err := fmt.Fprintf(w, `%s,"diff":"`, strings.TrimSuffix(string(data), "}")); err != nil {
		return err
	}
	invisible, err := r.writePatch(ctx, file, output.JSONText{W: w})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, `","invisible_characters":%t}`, invisible)
	return err
}
