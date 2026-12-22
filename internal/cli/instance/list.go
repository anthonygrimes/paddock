package instance

import (
	"context"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/spf13/cobra"
)

type listOptions struct {
	json bool
}

type listResult struct {
	Instances []output.Instance `json:"instances"` // never null
}

func newListCommand(client limaClient, isTerminal func(stream any) bool) *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List paddock's instances",
		Long: `List paddock's instances, one per line, each with its status exactly as Lima
reports it: "Running", "Stopped" or "Broken", for example. Lima VMs that are not
paddock's are left out.

With --json, the instances and their details are printed to stdout as one JSON
object, and errors are printed to stderr as JSON.`,
		Example: `  # List the instances
  paddock instance list

  # Print the names of those that are running
  paddock instance list --json | jq -r '.instances[] | select(.status == "Running").name'`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Context(), client, isTerminal, opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the instances as JSON")
	return cmd
}

func runList(ctx context.Context, client limaClient, isTerminal func(stream any) bool, opts listOptions, stdout, stderr io.Writer) error {
	if err := preflight.Lima(client); err != nil {
		return err
	}
	found, err := client.Instances(ctx)
	if err != nil {
		return clierr.Unexpected(err, "could not list the instances")
	}

	if opts.json {
		instances := []output.Instance{}
		for _, inst := range found {
			instances = append(instances, output.NewInstance(inst))
		}
		return output.WriteJSON(stdout, listResult{Instances: instances})
	}

	if len(found) == 0 && isTerminal(stdout) {
		// Not when piped, so that there are as many lines as instances.
		_, _ = fmt.Fprintln(stderr, "No instances. Create one with: paddock instance create")
	}
	var width int
	for _, inst := range found {
		width = max(width, len(inst.Name))
	}
	for _, inst := range found {
		if _, err := fmt.Fprintf(stdout, "%-*s  %s\n", width, inst.Name, inst.Status); err != nil {
			return err
		}
	}
	return nil
}
