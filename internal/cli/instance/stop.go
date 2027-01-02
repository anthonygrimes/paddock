package instance

import (
	"context"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/spf13/cobra"
)

type stopOptions struct {
	json bool
}

type stopResult struct {
	Outcome  string          `json:"outcome"` // "stopped" or "already_stopped"
	Instance output.Instance `json:"instance"`
}

func newStopCommand(client limaClient) *cobra.Command {
	var opts stopOptions
	cmd := &cobra.Command{
		Use:   "stop [name]",
		Short: "Stop an instance",
		Long: `Stop an instance: shut down its Lima VM. Without a name, that is the default
instance, "paddock".

The VM is shut down gracefully and its disk is kept; run "paddock instance
start" to boot it again. If the instance is already stopped, stop does nothing
and succeeds.

limactl's own output is hidden; if stop fails, it is shown under the error.

With --json, the outcome and the instance's details are printed to stdout as
one JSON object, and errors are printed to stderr as JSON.`,
		Example: `  # Stop the default instance
  paddock instance stop

  # Stop the instance named "dev"
  paddock instance stop dev

  # Stop it from a script and read the outcome as JSON
  paddock instance stop --json | jq .outcome`,
		Args:              argcheck.Instance,
		ValidArgsFunction: complete.InstanceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStop(cmd.Context(), client, argcheck.InstanceFrom(args), opts, cmd.InOrStdin(), cmd.OutOrStdout(), output.Progress(cmd.ErrOrStderr(), opts.json))
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the outcome and instance details as JSON")
	return cmd
}

func runStop(ctx context.Context, client limaClient, name string, opts stopOptions, stdin io.Reader, stdout, stderr io.Writer) error {
	inst, err := preflight.Instance(ctx, client, name)
	if err != nil {
		return err
	}
	if inst.Status == lima.StatusStopped {
		if opts.json {
			return output.WriteJSON(stdout, stopResult{Outcome: "already_stopped", Instance: output.NewInstance(inst)})
		}
		_, err = fmt.Fprintf(stdout, "Instance %q is already stopped\n", name)
		return err
	}

	if err := shutDown(ctx, client, name, stdin, stderr); err != nil {
		return err
	}

	if opts.json {
		// The instance has stopped: failing to describe it must not fail stop.
		inst, err := client.Instance(ctx, name)
		if err != nil {
			inst = lima.Instance{Name: name}
		}
		return output.WriteJSON(stdout, stopResult{Outcome: "stopped", Instance: output.NewInstance(inst)})
	}
	_, err = fmt.Fprintf(stdout, "Stopped instance %q\n", name)
	return err
}

// shutDown stops the instance called name. On a terminal, it shows a spinner while
// it waits.
func shutDown(ctx context.Context, client limaClient, name string, stdin io.Reader, stderr io.Writer) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	err := wait(cancel, stdin, stderr, fmt.Sprintf("Stopping instance %q...", name), func() error {
		return client.Stop(ctx, name)
	})
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if err != nil {
		return clierr.Unexpected(err, "could not stop instance %q", name)
	}
	return nil
}
