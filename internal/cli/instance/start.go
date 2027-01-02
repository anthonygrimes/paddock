package instance

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type startOptions struct {
	json bool
}

type startResult struct {
	Outcome  string          `json:"outcome"` // "started" or "already_running"
	Instance output.Instance `json:"instance"`
}

func newStartCommand(client limaClient) *cobra.Command {
	var opts startOptions
	cmd := &cobra.Command{
		Use:   "start [name]",
		Short: "Start an instance",
		Long: `Start an instance: boot its Lima VM. Without a name, that is the default
instance, "paddock".

start returns once the VM is ready to use. The first start can take several
minutes and needs network access, because it installs the tools that you chose
when you created the instance. If that fails, start fails but leaves the VM
running; restart it to try again.

Booting also creates ~/projects in the VM, if it is not there. That is where
"paddock project import" looks for projects that were started in the instance.

If the instance is already running, start does nothing and succeeds, unless
installing the tools failed when it booted. If start is interrupted, the VM may
carry on booting.

limactl's own output is hidden; if start fails, it is shown under the error.

With --json, the outcome and the instance's details are printed to stdout as
one JSON object, and errors are printed to stderr as JSON.`,
		Example: `  # Start the default instance
  paddock instance start

  # Start the instance named "dev"
  paddock instance start dev

  # Start it from a script and read the outcome as JSON
  paddock instance start --json | jq .outcome`,
		Args:              argcheck.Instance,
		ValidArgsFunction: complete.InstanceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStart(cmd.Context(), client, argcheck.InstanceFrom(args), opts, cmd.InOrStdin(), cmd.OutOrStdout(), output.Progress(cmd.ErrOrStderr(), opts.json))
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the outcome and instance details as JSON")
	return cmd
}

func runStart(ctx context.Context, client limaClient, name string, opts startOptions, stdin io.Reader, stdout, stderr io.Writer) error {
	inst, err := preflight.Instance(ctx, client, name)
	if err != nil {
		return err
	}
	if inst.Status == lima.StatusRunning {
		step, err := client.FailedProvisionStep(ctx, name)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err != nil {
			// It may still be booting, which is no reason to fail.
			output.Warning(stderr, "could not check that its tools were installed: %v", err)
		}
		if step != "" {
			return failedSetup(name, "is running", step)
		}
		if opts.json {
			return output.WriteJSON(stdout, startResult{Outcome: "already_running", Instance: output.NewInstance(inst)})
		}
		_, err = fmt.Fprintf(stdout, "Instance %q is already running\n", name)
		return err
	}

	if err := preflight.LimaVersion(ctx, client); err != nil {
		return err
	}
	if err := boot(ctx, client, name, stdin, stderr); err != nil {
		return err
	}

	if opts.json {
		// The instance has started: failing to describe it must not fail start.
		inst, err := client.Instance(ctx, name)
		if err != nil {
			inst = lima.Instance{Name: name}
		}
		return output.WriteJSON(stdout, startResult{Outcome: "started", Instance: output.NewInstance(inst)})
	}
	_, err = fmt.Fprintf(stdout, "Started instance %q\n", name)
	return err
}

// boot starts the instance called name, waits until it is ready, makes its folder
// for projects and checks that it was set up. On a terminal, it shows a spinner
// while it waits.
func boot(ctx context.Context, client limaClient, name string, stdin io.Reader, stderr io.Writer) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	err := wait(cancel, stdin, stderr, fmt.Sprintf("Starting instance %q...", name), func() error {
		return client.Start(ctx, name)
	})
	if err != nil {
		if ctx.Err() != nil {
			// Lima boots the VM in the background, so it can outlive limactl.
			// Leave it be: killing a first boot could leave it half set up.
			output.Warning(stderr, "the instance may still be booting; check with %q, or stop it with %q",
				suggest.Instance("status", name), suggest.Instance("stop", name))
			return context.Cause(ctx)
		}
		return clierr.Unexpected(err, "could not start instance %q", name)
	}

	step, err := client.FailedProvisionStep(ctx, name)
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if err != nil {
		return clierr.Unexpected(err, "instance %q started, but could not check that its tools were installed", name)
	}
	// Do this even if a step failed, as the instance can be used regardless.
	if err := client.MakeProjectsDir(ctx, name); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		output.Warning(stderr, "could not create ~/projects in the instance: %v", err)
	}
	if step != "" {
		return failedSetup(name, "started", step)
	}
	return nil
}

// failedSetup returns the error for an instance that is up, but whose provisioning
// failed at step. state is how it came to be up, such as "started".
func failedSetup(name, state, step string) error {
	// Most likely a failed download. Provisioning runs again on every boot.
	return clierr.Runtime(errors.New("for details, see /var/log/cloud-init-output.log in the instance"),
		suggest.Instance("restart", name),
		"instance %q %s, but setting it up failed while %s; restart it to try again", name, state, step)
}
