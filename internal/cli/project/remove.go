package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/transfer"
	"github.com/spf13/cobra"
)

type removeOptions struct {
	instance string
	yes      bool
	preview  bool
	json     bool
	noInput  bool
}

type removeResult struct {
	Outcome string         `json:"outcome"` // "removed"
	Preview bool           `json:"preview"` // whether nothing was changed
	Project output.Project `json:"project"`
	// Unsaved is the work that only the instance had. It is left out if the
	// instance could not tell or no longer had the project.
	Unsaved *removeUnsaved `json:"unsaved,omitempty"`
	Next    string         `json:"next"` // the command to run next
}

type removeUnsaved struct {
	Commits int `json:"commits"`
	Changes int `json:"changes"` // files with uncommitted changes
}

// remover is one run of the remove command.
type remover struct {
	client lima.Client
	name   string // the project to remove, or "" for the current repository's
	canAsk bool   // whether there is someone to confirm
	opts   removeOptions
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func newRemoveCommand(client lima.Client, isTerminal func(stream any) bool) *cobra.Command {
	var opts removeOptions
	cmd := &cobra.Command{
		Use:   "remove [name]",
		Short: "Remove a project from an instance",
		Long: `Remove a project from an instance: delete its folder in the VM, with all work in
it. This cannot be undone. Without a name, that is the project that the current
repository was added as. The instance must be running.

The repository on the host keeps all of its files, branches and commits. If you
run remove inside it, remove also deletes the refs under refs/paddock/ that
"paddock project add" made there.

remove first prints what will be deleted, including how much work exists only in
the VM, then asks you to confirm. --yes skips the question. With --json or
--no-input, in CI, or when stdin or stderr is not a terminal, remove does not
ask: it fails unless --yes is given.

--preview prints what would be deleted, but changes nothing.

With --json, the outcome is printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # See what will be deleted, then confirm to remove the current repository's project
  paddock project remove

  # Only see what would be deleted
  paddock project remove my-app --preview

  # Remove the project named "my-app" from the instance named "dev" without being asked
  paddock project remove my-app --instance dev --yes

  # Count the commits that only the instance has
  paddock project remove my-app --preview --json | jq .unsaved.commits`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return clierr.Usage(nil, cmd.CommandPath()+" --help", "%s takes at most one project name, got %q", cmd.Name(), strings.Join(args, " "))
			}
			if len(args) == 1 {
				return argcheck.ProjectName(cmd, args[0])
			}
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			// There is nowhere to show an error, so suggest nothing.
			if _, err := preflight.RunningInstance(cmd.Context(), client, opts.instance); err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			projects, _ := client.Projects(cmd.Context(), opts.instance)
			var names []cobra.Completion
			for _, p := range projects {
				names = append(names, p.Name)
			}
			return names, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			r := remover{
				client: client,
				canAsk: !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr),
				opts:   opts,
				stdin:  stdin,
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(stderr, opts.json),
			}
			if len(args) == 1 {
				r.name = args[0]
			}
			return r.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVarP(&opts.yes, "yes", "y", false, "remove without asking")
	f.BoolVarP(&opts.preview, "preview", "n", false, "print what would be deleted, without deleting it")
	f.BoolVar(&opts.json, "json", false, "print the outcome as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if confirmation is needed")
	complete.InstanceFlag(cmd)
	return cmd
}

func (r remover) run(ctx context.Context) error {
	named := r.name != ""
	repo, record, recorded, err := r.findRecord(ctx)
	if err != nil {
		return err
	}
	if !named {
		if !recorded {
			return clierr.NotFound(nil, suggest.Project("list", r.opts.instance), "the current repository has not been added to instance %q; name the project to remove", r.opts.instance)
		}
		r.name = record.Project
	}
	recorded = recorded && record.Project == r.name

	if _, err := preflight.RunningInstance(ctx, r.client, r.opts.instance); err != nil {
		return err
	}
	var sent string
	if recorded {
		sent = record.Sent
	}
	state, err := r.client.ProjectState(ctx, r.opts.instance, r.name, sent, "")
	if err != nil {
		return clierr.Unexpected(err, "could not read project %q in instance %q", r.name, r.opts.instance)
	}
	if !state.Exists && !recorded {
		return clierr.NotFound(nil, suggest.Project("list", r.opts.instance), "no project named %q in instance %q", r.name, r.opts.instance)
	}
	if !named && state.Exists && state.Git && !state.HasCommit {
		// It may have been removed and another added under its name since.
		return clierr.Conflict(nil, suggest.RemoveProject(r.opts.instance, r.name),
			"project %q in instance %q does not have the commits that were sent from this repository, so it may be another project; to remove it anyway, name it", r.name, r.opts.instance)
	}

	res := removeResult{
		Outcome: "removed",
		Preview: r.opts.preview,
		Project: output.NewProject(r.opts.instance, r.name, "", ""),
		Next:    suggest.Project("add", r.opts.instance),
	}
	if state.UnsavedKnown {
		res.Unsaved = &removeUnsaved{Commits: state.UnsavedCommits, Changes: state.UnsavedChanges}
	}
	items := r.items(state, recorded)
	if r.opts.preview {
		if r.opts.json {
			return output.WriteJSON(r.stdout, res)
		}
		_, err := fmt.Fprint(r.stdout, items)
		return err
	}

	if state.Exists {
		_, _ = fmt.Fprint(r.stderr, "This will permanently delete:\n", items)
		if !r.opts.yes {
			if err := r.confirm(ctx); err != nil {
				return err
			}
		}
		style.Action(r.stderr, "Removing project %q...", r.name)
		if err := r.client.DeleteProject(ctx, r.opts.instance, r.name); err != nil {
			return clierr.Unexpected(err, "could not delete project %q from instance %q", r.name, r.opts.instance)
		}
	}
	if recorded {
		if err := record.Forget(ctx, repo); err != nil {
			return clierr.Runtime(err, suggest.Project("remove", r.opts.instance), "deleted project %q from instance %q, but not its refs in this repository", r.name, r.opts.instance)
		}
	}

	if r.opts.json {
		return output.WriteJSON(r.stdout, res)
	}
	_, err = fmt.Fprintf(r.stdout, "Removed project %q from instance %q\n", r.name, r.opts.instance)
	return err
}

// findRecord returns the current repository and its record, if it has one. The
// repository is optional if the project was named.
func (r remover) findRecord(ctx context.Context) (repo git.Repo, record transfer.Record, ok bool, err error) {
	if err = preflight.Git(ctx, git.Client{}); err == nil {
		repo, err = git.Client{}.Open(ctx, ".")
		if errors.Is(err, git.ErrNotRepo) {
			err = clierr.Usage(nil, suggest.Project("remove", r.opts.instance, "<name>"), "the current directory is not in a git repository; name the project to remove")
		} else if err != nil {
			err = clierr.Runtime(err, "", "could not open the current directory's git repository")
		}
	}
	if err == nil {
		record, ok, err = transfer.ReadRecord(ctx, repo, r.opts.instance)
		if err != nil {
			err = clierr.Unexpected(err, "could not read the repository's refs")
		}
	}
	if err != nil && r.name != "" {
		return git.Repo{}, transfer.Record{}, false, ctx.Err()
	}
	return repo, record, ok, err
}

// items lists what will be deleted, one item per line.
func (r remover) items(state lima.ProjectState, recorded bool) string {
	var b strings.Builder
	if state.Exists {
		fmt.Fprintf(&b, "  - project %q in instance %q, with everything in %s\n", r.name, r.opts.instance, lima.ProjectPath(r.name))
		if !state.UnsavedKnown {
			b.WriteString("  - any work in it that exists only there; the instance could not tell if there is any\n")
		}
		if state.UnsavedCommits > 0 {
			fmt.Fprintf(&b, "  - %s that the host did not send\n", output.Count(state.UnsavedCommits, "commit"))
		}
		if state.UnsavedChanges > 0 {
			fmt.Fprintf(&b, "  - uncommitted changes to %s\n", output.Count(state.UnsavedChanges, "file"))
		}
	}
	if recorded {
		fmt.Fprintf(&b, "  - this repository's record of it, %s\n", transfer.RefPrefix(r.opts.instance, r.name))
	}
	return b.String()
}

func (r remover) confirm(ctx context.Context) error {
	refused := clierr.Usage(nil, suggest.RemoveProject(r.opts.instance, r.name, "--yes"),
		"refusing to remove project %q without confirmation: pass --yes", r.name)
	cancelled := clierr.Conflict(nil, "", "cancelled: project %q was not removed", r.name)
	return prompt.Require(r.canAsk, refused, cancelled, func() (bool, error) {
		return prompt.Confirm(ctx, r.stdin, r.stderr, fmt.Sprintf("Remove project %q?", r.name))
	})
}
