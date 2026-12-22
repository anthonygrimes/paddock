package instance

import (
	"context"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/spf13/cobra"
)

type statusOptions struct {
	json bool
}

type statusResult struct {
	Instance output.Instance `json:"instance"`
}

func newStatusCommand(client limaClient) *cobra.Command {
	var opts statusOptions
	cmd := &cobra.Command{
		Use:   "status [name]",
		Short: "Check the status of an instance",
		Long: `Print the status of an instance, exactly as Lima reports it: "Running",
"Stopped" or "Broken", for example. Without a name, that is the default
instance, "paddock".

status succeeds whatever the instance's status is. It fails with exit code 4
if the instance does not exist.

With --json, the instance's details are printed to stdout as one JSON object,
and errors are printed to stderr as JSON.`,
		Example: `  # Print the status of the default instance
  paddock instance status

  # Print the status of the instance named "dev"
  paddock instance status dev

  # Read it from JSON, along with the instance's other details
  paddock instance status --json | jq -r .instance.status`,
		Args:              argcheck.Instance,
		ValidArgsFunction: complete.InstanceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatus(cmd.Context(), client, argcheck.InstanceFrom(args), opts, cmd.OutOrStdout())
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the instance details as JSON")
	return cmd
}

func runStatus(ctx context.Context, client limaClient, name string, opts statusOptions, stdout io.Writer) error {
	inst, err := preflight.Instance(ctx, client, name)
	if err != nil {
		return err
	}
	if opts.json {
		return output.WriteJSON(stdout, statusResult{Instance: output.NewInstance(inst)})
	}
	_, err = fmt.Fprintln(stdout, inst.Status)
	return err
}
