package project

import (
	"context"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type listOptions struct {
	instance string
	json     bool
}

type listResult struct {
	Projects []listedProject `json:"projects"` // never null
}

type listedProject struct {
	Name     string `json:"name"`
	Instance string `json:"instance"`
	Path     string `json:"path"` // in the instance
	// Branch is the one that is checked out in the instance. It is left out if
	// there is none, or if the instance could not tell.
	Branch   string `json:"branch,omitempty"`
	Detached bool   `json:"detached"` // whether a commit is checked out instead
}

func newListCommand(client lima.Client, isTerminal func(stream any) bool) *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the projects in an instance",
		Long: `List the projects in an instance, one per line, each with the branch it is on:
the one that is checked out in the VM, which need not be one that the host sent.
The instance must be running.

On a terminal, they are shown under a header. Piped output has no header.

Instead of a branch, a project shows "(detached)" if a commit is checked out
without one, or "(unknown)" if its git repository cannot be read.

With --json, the projects are printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # List the default instance's projects
  paddock project list

  # List those of the instance named "dev"
  paddock project list --instance dev

  # Print the branch that the project named "my-app" is on
  paddock project list --json | jq -r '.projects[] | select(.name == "my-app").branch'`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			return runList(cmd.Context(), client, isTerminal, opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance whose projects to list")
	f.BoolVar(&opts.json, "json", false, "print the projects as JSON")
	complete.InstanceFlag(cmd)
	return cmd
}

func runList(ctx context.Context, client lima.Client, isTerminal func(stream any) bool, opts listOptions, stdout, stderr io.Writer) error {
	if _, err := preflight.RunningInstance(ctx, client, opts.instance); err != nil {
		return err
	}
	found, err := client.Projects(ctx, opts.instance)
	if err != nil {
		return clierr.Unexpected(err, "could not list the projects in instance %q", opts.instance)
	}

	if opts.json {
		projects := []listedProject{}
		for _, p := range found {
			projects = append(projects, listedProject{
				Name:     p.Name,
				Instance: opts.instance,
				Path:     lima.ProjectPath(p.Name),
				Branch:   p.Branch,
				Detached: p.Detached,
			})
		}
		return output.WriteJSON(stdout, listResult{Projects: projects})
	}

	if len(found) == 0 && isTerminal(stdout) {
		// Not when piped, so that there are as many lines as projects.
		_, _ = fmt.Fprintf(stderr, "No projects found in instance %q.\n", opts.instance)
		output.Hint(stderr, "run %q in a git repository to add one", suggest.Project("add", opts.instance))
	}
	if len(found) > 0 && isTerminal(stdout) {
		var rows [][]string
		for _, p := range found {
			rows = append(rows, []string{p.Name, branchText(p)})
		}
		return output.Table(stdout, []string{"NAME", "BRANCH"}, rows, func(row, col int) lipgloss.Style {
			noBranch := found[row].Detached || found[row].Branch == ""
			return lipgloss.NewStyle().Faint(col == 1 && noBranch)
		})
	}

	var width int
	for _, p := range found {
		width = max(width, len(p.Name))
	}
	for _, p := range found {
		if _, err := fmt.Fprintf(stdout, "%-*s  %s\n", width, p.Name, branchText(p)); err != nil {
			return err
		}
	}
	return nil
}

// branchText returns the branch p is on, or why there is none to show.
func branchText(p lima.Project) string {
	switch {
	case p.Detached:
		return "(detached)"
	case p.Branch == "":
		return "(unknown)"
	}
	return p.Branch
}
