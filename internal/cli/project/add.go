package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/projectname"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/anthonygrimes/paddock/internal/transfer"
	"github.com/spf13/cobra"
)

// undoTimeout is how long an interrupted add may spend on cleaning up.
const undoTimeout = 10 * time.Second

type addOptions struct {
	name     string // the project's name, or "" for the folder's
	branch   string // the branch to send, or "" for the current one
	instance string
	preview  bool
	json     bool
}

type addResult struct {
	Outcome string         `json:"outcome"` // "added"
	Preview bool           `json:"preview"` // whether nothing was changed
	Project output.Project `json:"project"`
	Next    string         `json:"next"` // the command to run next
}

// adder is one run of the add command.
type adder struct {
	client lima.Client
	path   string // a directory in the repository to add
	opts   addOptions
	stdout io.Writer
	stderr io.Writer
}

func newAddCommand(client lima.Client) *cobra.Command {
	var opts addOptions
	cmd := &cobra.Command{
		Use:   "add [path]",
		Short: "Add a project to an instance",
		Long: `Add a project to an instance: copy one branch of a git repository on the host to
~/projects/<name> in the VM. Without a path, that is the repository that holds
the current directory. Only git is supported.

The project is named after the repository's folder unless --name is given. Names
follow GitHub's rules for repositories, so ".github" and "Next.js" are fine.

The instance must be running. add fails if it already has a project of that
name; to send later commits, run "paddock project push".

What is sent is the branch's commits, with all of their history, and nothing
else: not uncommitted or ignored files, other branches, tags, stashes, hooks,
the repository's configuration or remotes, or the contents of submodules. But
a secret that was ever committed to the branch is in its history, and the VM
has internet access.

In the VM, host/<branch> marks what the host sent. The VM gets no way to reach
the host's repository. In that repository add only writes refs under
refs/paddock/, to record what it sent; it adds no remote. "paddock project
remove" deletes them.

--preview makes every check and prints what would be sent, but changes nothing.

With --json, the outcome is printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # Add the current repository to the default instance
  paddock project add

  # See what would be sent, without sending it
  paddock project add --preview

  # Add another repository's "dev" branch, with a name of your own
  paddock project add ~/code/my-app --name app --branch dev

  # Add it to the instance named "dev" and read where it is as JSON
  paddock project add --instance dev --json | jq -r .project.path`,
		Args: argcheck.Path,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if cmd.Flags().Changed("name") {
				if err := argcheck.ProjectName(cmd, opts.name); err != nil {
					return err
				}
			}
			if err := argcheck.BranchFlag(cmd, "use the current one"); err != nil {
				return err
			}
			a := adder{
				client: client,
				path:   argcheck.PathFrom(args),
				opts:   opts,
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(cmd.ErrOrStderr(), opts.json),
			}
			return a.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.name, "name", "", "the project's `name` in the instance (default: the repository's folder name)")
	f.StringVar(&opts.branch, "branch", "", "the `branch` to send (default: the current one)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance to add the project to")
	f.BoolVarP(&opts.preview, "preview", "n", false, "print what would be sent, without sending it")
	f.BoolVar(&opts.json, "json", false, "print the outcome and project details as JSON")
	complete.HostBranchFlag(cmd)
	complete.InstanceFlag(cmd)
	return cmd
}

func (a adder) run(ctx context.Context) error {
	// Check every precondition before changing anything.
	src, err := transfer.Open(ctx, "add", a.opts.instance, a.path, a.opts.branch)
	if err != nil {
		return err
	}
	name, err := a.projectName(src)
	if err != nil {
		return err
	}
	if _, err := preflight.RunningInstance(ctx, a.client, a.opts.instance); err != nil {
		return err
	}
	record, recorded, err := transfer.ReadRecord(ctx, src.Repo, a.opts.instance)
	if err != nil {
		return clierr.Unexpected(err, "could not read the repository's refs")
	}
	if err := a.checkFree(ctx, name, record, recorded); err != nil {
		return err
	}

	res := addResult{
		Outcome: "added",
		Preview: a.opts.preview,
		Project: output.NewProject(a.opts.instance, name, src.Branch, src.Commit),
		Next:    suggest.Instance("connect", a.opts.instance),
	}
	if a.opts.name == "" && name != src.Folder() {
		style.Warning(a.stderr, "naming the project %q, because %q cannot be a project's name; choose another with --name", name, src.Folder())
	}
	src.Warn(ctx, a.stderr)
	if a.opts.preview {
		return a.preview(ctx, src, res)
	}

	style.Action(a.stderr, "Sending %s to instance %q...", src.Branch, a.opts.instance)
	var old *transfer.Record
	if recorded {
		old = &record // of a project that is no longer there
	}
	if err := a.add(ctx, src, name, old); err != nil {
		return err
	}

	if a.opts.json {
		return output.WriteJSON(a.stdout, res)
	}
	if _, err := fmt.Fprintf(a.stdout, "Added project %q to instance %q: %s at %s\n", name, a.opts.instance, src.Branch, git.Short(src.Commit)); err != nil {
		return err
	}
	if term.IsTerminal(a.stderr) {
		style.Hint(a.stderr, "it is in %s; run %q to open a shell", res.Project.Path, res.Next)
	}
	return nil
}

// projectName returns the name to give the project.
func (a adder) projectName(src transfer.Source) (string, error) {
	if a.opts.name != "" {
		return a.opts.name, nil
	}
	name, ok := projectname.FromFolder(src.Folder())
	if !ok {
		return "", clierr.Usage(nil, a.command("add", "--name", "<name>"), "cannot make a project name from the folder name %q; choose one with --name", src.Folder())
	}
	return name, nil
}

// command returns a command to suggest that acts on the same repository.
func (a adder) command(verb string, args ...string) string {
	return suggest.Project(verb, a.opts.instance, append(suggest.PathArgs(a.path), args...)...)
}

// checkFree returns a user-facing error unless the instance can take the
// project: it has neither this repository nor another project called name.
func (a adder) checkFree(ctx context.Context, name string, record transfer.Record, recorded bool) error {
	if recorded {
		state, err := a.state(ctx, record.Project, record.Anchor())
		if err != nil {
			return err
		}
		if state.HasCommit && record.Sent == "" {
			return clierr.Conflict(nil, a.command("reset"), "this repository was imported from project %q in instance %q; reset that project to send it your commits", record.Project, a.opts.instance)
		}
		if state.HasCommit {
			return clierr.Conflict(nil, a.command("push"), "this repository is already in instance %q, as project %q; push to it to send new commits", a.opts.instance, record.Project)
		}
	}
	state, err := a.state(ctx, name, "")
	if err != nil {
		return err
	}
	if state.Exists {
		return a.taken(name)
	}
	return nil
}

func (a adder) state(ctx context.Context, project, commit string) (lima.ProjectState, error) {
	state, err := a.client.ProjectState(ctx, a.opts.instance, project, commit, "")
	if err != nil {
		return state, clierr.Unexpected(err, "could not check instance %q for project %q", a.opts.instance, project)
	}
	if !state.Git {
		return state, transfer.NoGit(a.opts.instance)
	}
	return state, nil
}

func (a adder) taken(name string) error {
	return clierr.Conflict(nil, a.command("add", "--name", "<name>"), "instance %q already has a project named %q; choose another name with --name, or remove that project first", a.opts.instance, name)
}

// add sends the project and records that it did, or does neither.
func (a adder) add(ctx context.Context, src transfer.Source, name string, old *transfer.Record) error {
	id := lima.NewAddID()
	err := transfer.Send(ctx, src, func(bundle io.Reader) error {
		return a.client.AddProject(ctx, a.opts.instance, name, id, src.Branch, src.Commit, bundle)
	})
	if err == nil {
		if err = transfer.RecordSent(ctx, src, a.opts.instance, name, old); err == nil {
			return nil
		}
		err = fmt.Errorf("could not record it in the host's repository: %w", err)
	}

	// The VM may not have noticed that paddock gave up.
	undoCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	undoErr := a.client.UndoAddProject(undoCtx, a.opts.instance, name, id)
	if undoErr != nil {
		undoErr = fmt.Errorf("could not clean up in the instance, so check for %s there: %w", lima.ProjectPath(name), undoErr)
	}
	switch {
	case ctx.Err() != nil:
		return errors.Join(context.Cause(ctx), undoErr)
	case errors.Is(err, lima.ErrProjectExists):
		return a.taken(name)
	case errors.Is(err, lima.ErrBranchMoved):
		return clierr.Conflict(nil, a.command("add"), "branch %q changed while it was being sent; nothing was added, so try again", src.Branch)
	}
	return clierr.Unexpected(errors.Join(err, undoErr), "could not add project %q to instance %q", name, a.opts.instance)
}

func (a adder) preview(ctx context.Context, src transfer.Source, res addResult) error {
	count, err := src.Repo.Count(ctx, src.Commit, nil)
	if err != nil {
		return clierr.Unexpected(err, "could not read the history of branch %q", src.Branch)
	}
	if a.opts.json {
		return output.WriteJSON(a.stdout, res)
	}
	_, err = fmt.Fprintf(a.stdout, "+ %s %s: %s (%s)\n", res.Project.Name, src.Branch, git.Short(src.Commit), output.Count(count, "commit"))
	return err
}
