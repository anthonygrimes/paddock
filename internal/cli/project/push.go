package project

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/transfer"
	"github.com/spf13/cobra"
)

// maxPushCommits is how many commits --preview lists.
const maxPushCommits = 20

type pushOptions struct {
	branch   string // the branch to send, or "" for the current one
	instance string
	preview  bool
	json     bool
}

type pushResult struct {
	Outcome string         `json:"outcome"` // "pushed" or "up_to_date"
	Preview bool           `json:"preview"` // whether nothing was changed
	Project output.Project `json:"project"`
	// Ahead is how many commits the branch in the instance has that the host's
	// does not. It is left out if that is not known.
	Ahead *int   `json:"ahead,omitempty"`
	Next  string `json:"next"` // the command to run next
}

// pusher is one run of the push command.
type pusher struct {
	client lima.Client
	path   string // a directory in the project's repository
	opts   pushOptions
	stdout io.Writer
	stderr io.Writer
}

func newPushCommand(client lima.Client) *cobra.Command {
	var opts pushOptions
	cmd := &cobra.Command{
		Use:   "push [path]",
		Short: "Send a project's new commits to its instance",
		Long: `Send a project's new commits to the instance it was added to. The path is that
of its git repository on the host; without one, that is the repository that
holds the current directory.

push sends one branch, which the project need not have yet, with the same limits
as "paddock project add". The instance must be running.

push never discards work in the VM. It moves the VM's branch forward to the
host's, and updates the files if the branch is checked out there. If the VM's
branch has commits of its own, or uncommitted changes are in the way, push
leaves the branch and the files alone and fails with exit code 5. The new
commits are then in the VM as host/<branch>, to be merged there. To discard the
VM's work instead, run "paddock project reset".

--preview makes every check and prints the commits that would be sent, but
changes nothing. It cannot tell whether uncommitted changes in the VM would be in
the way, so it only warns about them.

With --json, the outcome is printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # Send the current branch's new commits
  paddock project push

  # List them, without sending them
  paddock project push --preview

  # Send the "dev" branch of another repository
  paddock project push ~/code/my-app --branch dev

  # Push from a script and read the outcome as JSON
  paddock project push --json | jq -r .outcome`,
		Args: argcheck.Path,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if err := argcheck.BranchFlag(cmd, "use the current one"); err != nil {
				return err
			}
			p := pusher{
				client: client,
				path:   argcheck.PathFrom(args),
				opts:   opts,
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(cmd.ErrOrStderr(), opts.json),
			}
			return p.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.branch, "branch", "", "the `branch` to send (default: the current one)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVarP(&opts.preview, "preview", "n", false, "print what would be sent, without sending it")
	f.BoolVar(&opts.json, "json", false, "print the outcome and project details as JSON")
	complete.HostBranchFlag(cmd)
	complete.InstanceFlag(cmd)
	return cmd
}

func (p pusher) run(ctx context.Context) error {
	src, err := transfer.Open(ctx, "push", p.opts.instance, p.path, p.opts.branch)
	if err != nil {
		return err
	}
	record, state, err := transfer.FindProject(ctx, p.client, src.Repo, p.opts.instance, p.path, src.Branch)
	if err != nil {
		return err
	}

	res := pushResult{
		Outcome: string(lima.PushDone),
		Preview: p.opts.preview,
		Project: output.NewProject(p.opts.instance, record.Project, src.Branch, src.Commit),
		Next:    suggest.Instance("connect", p.opts.instance),
	}
	src.Warn(ctx, p.stderr)

	if state.Host == src.Commit && state.Merged {
		res.Outcome, res.Ahead = string(lima.PushUpToDate), &state.Ahead
	} else if p.opts.preview {
		return p.preview(ctx, src, state, res)
	} else if res.Outcome, err = p.push(ctx, src, record.Project); err != nil {
		return err
	}
	if res.Outcome == string(lima.PushUpToDate) && res.Ahead == nil {
		// The host's branch went back, which the VM has only just been told.
		if state, err := p.client.ProjectState(ctx, p.opts.instance, record.Project, record.Sent, src.Branch); err == nil && state.Host == src.Commit && state.Merged {
			res.Ahead = &state.Ahead
		}
	}
	if !p.opts.preview {
		// Even if nothing was sent: an earlier push may have failed to do this.
		if err := p.record(ctx, src, record.Project); err != nil {
			return err
		}
	}

	if p.opts.json {
		return output.WriteJSON(p.stdout, res)
	}
	if res.Outcome == string(lima.PushUpToDate) {
		return p.printUpToDate(res)
	}
	_, err = fmt.Fprintf(p.stdout, "Pushed project %q to instance %q: %s at %s\n", record.Project, p.opts.instance, src.Branch, git.Short(src.Commit))
	return err
}

// printUpToDate says that there was nothing to send, and whether that is because
// the instance has more than the host does.
func (p pusher) printUpToDate(res pushResult) error {
	more := ""
	switch {
	case res.Ahead == nil:
		more = "; the instance has commits that this repository's branch does not"
	case *res.Ahead > 0:
		more = fmt.Sprintf("; the instance has %s that this repository's branch does not", output.Count(*res.Ahead, "commit"))
	}
	_, err := fmt.Fprintf(p.stdout, "Project %q is already up to date: %s at %s%s\n", res.Project.Name, res.Project.Branch, git.Short(res.Project.Commit), more)
	return err
}

// command returns a command to suggest that acts on the same repository.
func (p pusher) command(verb string, args ...string) string {
	return suggest.Project(verb, p.opts.instance, append(suggest.PathArgs(p.path), args...)...)
}

// push sends src and returns the outcome, or a user-facing error if the branch
// in the VM could not be updated.
func (p pusher) push(ctx context.Context, src transfer.Source, project string) (outcome string, err error) {
	style.Action(p.stderr, "Sending %s to instance %q...", src.Branch, p.opts.instance)
	var out lima.PushOutcome
	var detail string
	err = transfer.Send(ctx, src, func(bundle io.Reader) error {
		out, detail, err = p.client.PushProject(ctx, p.opts.instance, project, src.Branch, src.Commit, bundle)
		return err
	})
	if errors.Is(err, lima.ErrBranchMoved) {
		return "", clierr.Conflict(nil, p.command("push"), "branch %q changed while it was being sent; nothing was pushed, so try again", src.Branch)
	}
	if err != nil {
		return "", clierr.Unexpected(err, "could not push project %q to instance %q", project, p.opts.instance)
	}

	switch out {
	case lima.PushDiverged, lima.PushBlocked:
		// The commits did arrive, as host/<branch>.
		if err := p.record(ctx, src, project); err != nil {
			return "", err
		}
		if out == lima.PushDiverged {
			return "", p.diverged(src, project, "the new commits are there")
		}
		var cause error
		if detail != "" {
			cause = errors.New(detail)
		}
		return "", clierr.Conflict(cause, suggest.Instance("connect", p.opts.instance),
			"changes in instance %q are in the way of updating branch %q; it was left alone. The new commits are there as host/%s: in %s, commit the changes, then run: git merge host/%s",
			p.opts.instance, src.Branch, src.Branch, lima.ProjectPath(project), src.Branch)
	}
	return string(out), nil
}

// diverged returns the error for a branch that has commits of its own in the VM.
func (p pusher) diverged(src transfer.Source, project, commits string) error {
	return clierr.Conflict(nil, suggest.Instance("connect", p.opts.instance),
		"branch %q in instance %q has commits that the host's does not; it was left alone. In %s, %s as host/%s; merge them with: git merge host/%s\nTo discard the instance's commits instead, run on the host: %s",
		src.Branch, p.opts.instance, lima.ProjectPath(project), commits, src.Branch, src.Branch, p.command("reset", "--branch", src.Branch))
}

func (p pusher) record(ctx context.Context, src transfer.Source, project string) error {
	if err := transfer.RecordSent(ctx, src, p.opts.instance, project, nil); err != nil {
		return clierr.Runtime(err, p.command("push"), "sent branch %q, but could not record that in the host's repository", src.Branch)
	}
	return nil
}

// preview prints what push would do, or returns the error it would fail with.
func (p pusher) preview(ctx context.Context, src transfer.Source, state lima.ProjectState, res pushResult) error {
	var except []string
	if state.Tip != "" {
		forward, err := src.Repo.IsAncestor(ctx, state.Tip, src.Commit)
		if err != nil {
			return clierr.Unexpected(err, "could not compare branch %q with the instance's", src.Branch)
		}
		if !forward {
			// The VM may still have all that the host does, if the host went back.
			behind := false
			if state.Host != "" && state.Merged {
				if behind, err = src.Repo.IsAncestor(ctx, src.Commit, state.Host); err != nil {
					return clierr.Unexpected(err, "could not compare branch %q with the instance's", src.Branch)
				}
			}
			if !behind {
				return p.diverged(src, res.Project.Name, "a push would put the new commits there")
			}
			res.Outcome = string(lima.PushUpToDate)
		}
		if forward {
			except = append(except, state.Tip)
		}
	}
	if p.opts.json {
		return output.WriteJSON(p.stdout, res)
	}
	if res.Outcome == string(lima.PushUpToDate) {
		return p.printUpToDate(res)
	}

	if state.UnsavedChanges > 0 {
		style.Warning(p.stderr, "the project has uncommitted changes in the instance; push fails if they are in the way")
	}
	if state.Tip == "" {
		_, err := fmt.Fprintf(p.stdout, "+ %s %s: %s (new branch)\n", res.Project.Name, src.Branch, git.Short(src.Commit))
		return err
	}
	count, err := src.Repo.Count(ctx, src.Commit, except)
	if err != nil {
		return clierr.Unexpected(err, "could not read the history of branch %q", src.Branch)
	}
	commits, err := src.Repo.Commits(ctx, src.Commit, except, maxPushCommits)
	if err != nil {
		return clierr.Unexpected(err, "could not read the history of branch %q", src.Branch)
	}
	if _, err := fmt.Fprintf(p.stdout, "~ %s %s: %s -> %s (%s)\n", res.Project.Name, src.Branch,
		git.Short(state.Tip), git.Short(src.Commit), output.Count(count, "commit")); err != nil {
		return err
	}
	for _, c := range commits {
		if _, err := fmt.Fprintf(p.stdout, "  %s %s\n", git.Short(c.Hash), escape.Line(c.Subject)); err != nil {
			return err
		}
	}
	if more := count - len(commits); more > 0 {
		_, err = fmt.Fprintf(p.stdout, "  ... and %d more\n", more)
	}
	return err
}
