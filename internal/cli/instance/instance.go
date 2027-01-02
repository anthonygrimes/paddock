// Package instance implements "paddock instance", which groups the commands
// that act on paddock's instances.
package instance

import (
	"context"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

// limaClient is the part of [lima.Client] that the commands use.
type limaClient interface {
	preflight.Client
	Version(ctx context.Context) (string, error)
	Instances(ctx context.Context) ([]lima.Instance, error)
	Validate(ctx context.Context, template io.Reader) error
	Create(ctx context.Context, name string, template io.Reader) error
	RecordPreset(inst lima.Instance, preset string) error
	Start(ctx context.Context, name string) error
	FailedProvisionStep(ctx context.Context, name string) (string, error)
	MakeProjectsDir(ctx context.Context, name string) error
	Shell(ctx context.Context, name string, stdin io.Reader, stdout, stderr io.Writer) error
	Stop(ctx context.Context, name string) error
	Delete(ctx context.Context, name string) error
}

// New returns the instance command and its subcommands.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "instance",
		Short: "Manage paddock's instances",
		Long: `Manage paddock's instances: the Lima VMs that paddock runs projects in.

Every command but list takes the name of the instance to act on. Without one, it
acts on the default instance, "paddock".`,
		Example: `  # Choose what to install in the default instance, boot it and open a shell in it
  paddock instance create
  paddock instance start
  paddock instance connect

  # Do the same with another instance, named "dev"
  paddock instance create dev
  paddock instance start dev
  paddock instance connect dev

  # See which instances there are
  paddock instance list

  # Check on the default instance from a script
  paddock instance status --json | jq -r .instance.status`,
		Args: argcheck.Subcommand,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		SuggestionsMinimumDistance: 2,
	}
	client := lima.Client{}
	cmd.AddCommand(
		newConnectCommand(client),
		newCreateCommand(client, term.IsTerminal, askForm),
		newDestroyCommand(client, term.IsTerminal),
		newListCommand(client, term.IsTerminal),
		newRestartCommand(client),
		newStartCommand(client),
		newStatusCommand(client),
		newStopCommand(client),
	)
	// Point "paddock start" and the like to "paddock instance".
	for _, sub := range cmd.Commands() {
		cmd.SuggestFor = append(cmd.SuggestFor, sub.Name())
	}
	return cmd
}
