package instance

import (
	"context"
	"errors"
	"io"
	"os/exec"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/spf13/cobra"
)

func newConnectCommand(client limaClient) *cobra.Command {
	return &cobra.Command{
		Use:   "connect [name]",
		Short: "Connect to an instance",
		Long: `Connect to an instance: open a shell in its Lima VM. Without a name, that is the
default instance, "paddock".

The instance must be running; run "paddock instance start" to boot it. Leave
the shell with "exit" or Ctrl-D: the instance keeps running.

connect exits with the shell's own exit code. If that is 255, the connection
itself most likely failed.`,
		Example: `  # Open a shell in the default instance
  paddock instance connect

  # Open a shell in the instance named "dev"
  paddock instance connect dev

  # Run commands from stdin
  echo 'uname -a' | paddock instance connect`,
		Args:              argcheck.Instance,
		ValidArgsFunction: complete.InstanceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConnect(cmd.Context(), client, argcheck.InstanceFrom(args), cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
}

func runConnect(ctx context.Context, client limaClient, name string, stdin io.Reader, stdout, stderr io.Writer) error {
	if _, err := preflight.RunningInstance(ctx, client, name); err != nil {
		return err
	}

	err := client.Shell(ctx, name, stdin, stdout, stderr)
	if err == nil {
		return nil
	}
	// A shell exits with its last command's code, so a non-zero one is not a
	// failure of connect. Anything worth saying is already on stderr.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return clierr.Exit(exit.ExitCode())
	}
	return clierr.Unexpected(err, "could not open a shell in instance %q", name)
}
