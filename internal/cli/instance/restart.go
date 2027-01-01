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
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/spf13/cobra"
)

type restartOptions struct {
	json bool
}

type restartResult struct {
	Outcome  string          `json:"outcome"` // "restarted", or "started" if it was stopped
	Instance output.Instance `json:"instance"`
}

func newRestartCommand(client limaClient) *cobra.Command {
	var opts restartOptions
	cmd := &cobra.Command{
		Use:   "restart [name]",
		Short: "Restart an instance",
		Long: `Restart an instance: shut down its Lima VM and boot it again. Without a name,
that is the default instance, "paddock".

The VM is shut down gracefully and its disk is kept. Shells that are open in it
end, and its forwarded ports close. If the instance is already stopped, restart
starts it.

restart returns once the VM is ready to use. If installing the development tools
failed when the instance booted, restart tries again. If restart is interrupted,
the instance may be left stopped or may carry on booting.

limactl's own output is hidden; if restart fails, it is shown under the error.

With --json, the outcome and the instance's details are printed to stdout as
one JSON object, and errors are printed to stderr as JSON.`,
		Example: `  # Restart the default instance
  paddock instance restart

  # Restart the instance named "dev"
  paddock instance restart dev

  # Restart it from a script and read the outcome as JSON
  paddock instance restart --json | jq .outcome`,
		Args:              argcheck.Instance,
		ValidArgsFunction: complete.InstanceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRestart(cmd.Context(), client, argcheck.InstanceFrom(args), opts, cmd.OutOrStdout(), output.Progress(cmd.ErrOrStderr(), opts.json))
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the outcome and instance details as JSON")
	return cmd
}

func runRestart(ctx context.Context, client limaClient, name string, opts restartOptions, stdout, stderr io.Writer) error {
	inst, err := preflight.Instance(ctx, client, name)
	if err != nil {
		return err
	}
	// Check this before stopping the instance, which could not be booted again.
	if err := preflight.LimaVersion(ctx, client); err != nil {
		return err
	}

	outcome, message := "started", "Started instance %q\n"
	if inst.Status != lima.StatusStopped {
		outcome, message = "restarted", "Restarted instance %q\n"
		style.Action(stderr, "Stopping instance %q...", name)
		err := client.Stop(ctx, name)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err != nil {
			return clierr.Unexpected(err, "could not stop instance %q", name)
		}
	}
	if err := boot(ctx, client, name, stderr); err != nil {
		return err
	}

	if opts.json {
		// The instance has started: failing to describe it must not fail restart.
		inst, err := client.Instance(ctx, name)
		if err != nil {
			inst = lima.Instance{Name: name}
		}
		return output.WriteJSON(stdout, restartResult{Outcome: outcome, Instance: output.NewInstance(inst)})
	}
	_, err = fmt.Fprintf(stdout, message, name)
	return err
}
