package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/anthonygrimes/paddock/internal/transfer"
	"github.com/spf13/cobra"
)

type resetOptions struct {
	branch   string // the branch to reset to, or "" for the current one
	instance string
	yes      bool
	preview  bool
	json     bool
	noInput  bool
}

// The outcomes of reset.
const (
	resetDone     = "reset"
	resetUpToDate = "up_to_date"
)

type resetResult struct {
	Outcome string         `json:"outcome"` // "reset" or "up_to_date"
	Preview bool           `json:"preview"` // whether nothing was changed
	Project output.Project `json:"project"`
	Lost    resetLost      `json:"lost"`
	// Backup starts the names of the refs in the instance that keep the commits.
	// It is left out if there was no need for any.
	Backup string `json:"backup,omitempty"`
	Next   string `json:"next"` // the command to run next
}

type resetLost struct {
	Commits int `json:"commits"` // that the host did not send
	Changes int `json:"changes"` // files with uncommitted changes
}

// resetter is one run of the reset command.
type resetter struct {
	client lima.Client
	path   string // a directory in the project's repository
	canAsk bool   // whether there is someone to confirm
	opts   resetOptions
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func newResetCommand(client lima.Client, isTerminal func(stream any) bool) *cobra.Command {
	var opts resetOptions
	cmd := &cobra.Command{
		Use:   "reset [path]",
		Short: "Discard a project's work in its instance",
		Long: `Discard a project's work in its instance, and make it match a branch of the
repository on the host. The path is that of the repository; without one, that is
the repository that holds the current directory. The instance must be running.

In the VM, reset checks out the branch at the host's commit, even if the VM's
branch has commits of its own, and deletes uncommitted changes and new files. It
leaves ignored files, other branches and stashes alone. It changes no files or
branches on the host, and does not send the host's uncommitted changes.

Commits that the VM's branch loses are kept in the VM, under refs/paddock/backup/.
Uncommitted changes cannot be recovered.

Work that you accepted but have not merged into the branch counts as new again:
if it comes back, "paddock project review" shows it.

reset first prints what will be lost, then asks you to confirm. --yes skips the
question. With --json or --no-input, or when stdin or stderr is not a
terminal, reset does not ask: it fails unless --yes is given. If nothing would be
lost, it needs no confirmation.

--preview prints what would be lost, but changes nothing.

With --json, the outcome is printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # See what will be lost, then confirm to go back to the current branch
  paddock project reset

  # Only see what would be lost
  paddock project reset --preview

  # Go back to main without being asked
  paddock project reset --branch main --yes

  # Count the commits that would be lost
  paddock project reset --preview --json | jq .lost.commits`,
		Args: argcheck.Path,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if err := argcheck.BranchFlag(cmd, "use the current one"); err != nil {
				return err
			}
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			r := resetter{
				client: client,
				path:   argcheck.PathFrom(args),
				canAsk: !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr),
				opts:   opts,
				stdin:  stdin,
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(stderr, opts.json),
			}
			return r.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.branch, "branch", "", "the `branch` on the host to match (default: the current one)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVarP(&opts.yes, "yes", "y", false, "reset without asking")
	f.BoolVarP(&opts.preview, "preview", "n", false, "print what would be lost, without changing anything")
	f.BoolVar(&opts.json, "json", false, "print the outcome as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if confirmation is needed")
	complete.HostBranchFlag(cmd)
	complete.InstanceFlag(cmd)
	return cmd
}

func (r resetter) run(ctx context.Context) error {
	src, err := transfer.Open(ctx, "reset", r.opts.instance, r.path, r.opts.branch)
	if err != nil {
		return err
	}
	record, _, err := transfer.FindResettable(ctx, r.client, src.Repo, r.opts.instance, r.path, "")
	if err != nil {
		return err
	}
	loss, err := r.client.ResetLoss(ctx, r.opts.instance, record.Project, src.Branch, src.Commit)
	if errors.Is(err, lima.ErrInUse) {
		return r.inUse(src, record.Project)
	}
	if err != nil {
		return clierr.Unexpected(err, "could not read project %q in instance %q", record.Project, r.opts.instance)
	}

	res := resetResult{
		Outcome: resetDone,
		Preview: r.opts.preview,
		Project: output.NewProject(r.opts.instance, record.Project, src.Branch, src.Commit),
		Lost:    resetLost{Commits: loss.Commits, Changes: loss.Changes},
		Next:    suggest.Instance("connect", r.opts.instance),
	}
	if loss.Tip == src.Commit && loss.Current == src.Branch && loss.Changes == 0 {
		res.Outcome = resetUpToDate
	}
	if r.opts.preview {
		return r.preview(src, loss, res)
	}

	left := 0
	if res.Outcome == resetDone {
		heading := fmt.Sprintf("This will reset project %q in instance %q to %s at %s:", record.Project, r.opts.instance, src.Branch, git.Short(src.Commit))
		heading = term.Paint(r.stderr, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow), heading)
		_, _ = fmt.Fprintf(r.stderr, "%s\n%s", heading, resetItems(src, loss))
		if !r.opts.yes && (loss.Commits > 0 || loss.Changes > 0) {
			if err := r.confirm(ctx, record.Project); err != nil {
				return err
			}
		}
		id := time.Now().UTC().Format("20060102-150405.000")
		var saved bool
		if saved, left, err = r.reset(ctx, src, record.Project, id, loss.State); err != nil {
			return err
		}
		if saved {
			res.Backup = lima.ResetBackup(id)
		}
	}
	// Even if there was nothing to do: an earlier reset may have failed to do this.
	err = transfer.RecordSent(ctx, src, r.opts.instance, record.Project, nil)
	if err == nil {
		err = record.ForgetUnmerged(ctx, src.Repo, src.Commit)
	}
	if err != nil {
		return clierr.Runtime(err, r.command("reset"), "reset project %q, but could not record that in the host's repository", record.Project)
	}

	if r.opts.json {
		return output.WriteJSON(r.stdout, res)
	}
	if res.Outcome == resetUpToDate {
		return r.printUpToDate(res)
	}
	if _, err := fmt.Fprintf(r.stdout, "Reset project %q in instance %q: %s at %s\n", record.Project, r.opts.instance, src.Branch, git.Short(src.Commit)); err != nil {
		return err
	}
	if left > 0 {
		output.Warning(r.stderr, "git status still lists %s in the instance, which only the discarded work ignored; they were left alone", output.Count(left, "file"))
	}
	if res.Backup != "" {
		_, _ = fmt.Fprintf(r.stderr, "The old commits are kept in the instance. To list them, run there, in %s: git for-each-ref %s\n", res.Project.Path, res.Backup)
	}
	return nil
}

// command returns a command to suggest that acts on the same repository.
func (r resetter) command(verb string, args ...string) string {
	args = append(suggest.PathArgs(r.path), args...)
	if verb == "reset" && r.opts.branch != "" {
		args = append(args, "--branch", r.opts.branch)
	}
	return suggest.Project(verb, r.opts.instance, args...)
}

func (r resetter) inUse(src transfer.Source, project string) error {
	return clierr.Conflict(nil, suggest.Instance("connect", r.opts.instance),
		"another worktree of project %q in instance %q has branch %q checked out; nothing was reset. Remove that worktree there first, with: git worktree remove", project, r.opts.instance, src.Branch)
}

// resetItems lists what a reset does away with, one item per line.
func resetItems(src transfer.Source, loss lima.ResetLoss) string {
	var b strings.Builder
	list := func(lines []string, total int) {
		for _, line := range lines {
			fmt.Fprintf(&b, "      %s\n", line)
		}
		if more := total - len(lines); more > 0 {
			fmt.Fprintf(&b, "      ... and %d more\n", more)
		}
	}
	if loss.Commits > 0 {
		fmt.Fprintf(&b, "  - take away %s that the host did not send, keeping a backup in the instance\n", output.Count(loss.Commits, "commit"))
		list(loss.Subjects, loss.Commits)
	}
	if loss.Changes > 0 {
		fmt.Fprintf(&b, "  - permanently delete uncommitted changes to %s\n", output.Count(loss.Changes, "file"))
		list(loss.Files, loss.Changes)
	}
	if loss.Tip != src.Commit {
		from := "a new branch"
		if loss.Tip != "" {
			from = git.Short(loss.Tip)
		}
		fmt.Fprintf(&b, "  - move %s: %s -> %s\n", src.Branch, from, git.Short(src.Commit))
	}
	if loss.Current != src.Branch {
		from := "no branch"
		if loss.Current != "" {
			from = loss.Current
		}
		fmt.Fprintf(&b, "  - switch branch: %s -> %s\n", from, src.Branch)
	}
	return b.String()
}

func (r resetter) preview(src transfer.Source, loss lima.ResetLoss, res resetResult) error {
	if r.opts.json {
		return output.WriteJSON(r.stdout, res)
	}
	if res.Outcome == resetUpToDate {
		return r.printUpToDate(res)
	}
	_, err := fmt.Fprint(r.stdout, resetItems(src, loss))
	return err
}

func (r resetter) printUpToDate(res resetResult) error {
	_, err := fmt.Fprintf(r.stdout, "Project %q already matches: %s at %s, with no uncommitted changes\n", res.Project.Name, res.Project.Branch, git.Short(res.Project.Commit))
	return err
}

func (r resetter) confirm(ctx context.Context, project string) error {
	refused := clierr.Usage(nil, r.command("reset", "--yes"), "refusing to discard work in project %q without confirmation: pass --yes", project)
	cancelled := clierr.Conflict(nil, "", "cancelled: project %q was not reset", project)
	return prompt.Require(r.canAsk, refused, cancelled, func() (bool, error) {
		return prompt.Confirm(ctx, r.stdin, r.stderr, fmt.Sprintf("Reset project %q?", project))
	})
}

// reset sends src and resets the project to it. The errors are user-facing.
func (r resetter) reset(ctx context.Context, src transfer.Source, project, id, state string) (saved bool, left int, err error) {
	output.Action(r.stderr, "Resetting project %q...", project)
	err = transfer.Send(ctx, src, func(bundle io.Reader) error {
		saved, left, err = r.client.ResetProject(ctx, r.opts.instance, project, src.Branch, src.Commit, id, state, bundle)
		return err
	})
	switch {
	case errors.Is(err, lima.ErrInUse):
		return false, 0, r.inUse(src, project)
	case errors.Is(err, lima.ErrChanged):
		return false, 0, clierr.Conflict(nil, r.command("reset"), "project %q changed in instance %q in the meantime, so something may still be working on it; nothing was reset, so look again", project, r.opts.instance)
	case errors.Is(err, lima.ErrBranchMoved):
		return false, 0, clierr.Conflict(nil, r.command("reset"), "branch %q changed while it was being sent; nothing was reset, so try again", src.Branch)
	case err != nil:
		return false, 0, clierr.Unexpected(err, "could not reset project %q in instance %q", project, r.opts.instance)
	}
	return saved, left, nil
}
