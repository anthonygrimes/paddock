// Package port implements "paddock port", which groups the commands that forward
// ports of paddock's instances.
package port

import (
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

// New returns the port command and its subcommands.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "port",
		Short: "Forward ports of paddock's instances",
		Long: `Forward ports of paddock's instances, to reach a server in a VM from the host.

A forwarded port is open on the host at 127.0.0.1 only, so other machines cannot
reach it. It stays open in the background until you remove it or the instance
stops. Instances forward no ports by themselves, unless your own
Lima template says so.

Commands act on the default instance, "paddock", unless --instance names
another.`,
		Example: `  # Reach port 3000 of the default instance at 127.0.0.1:3000
  paddock port add 3000

  # Reach it at 127.0.0.1:8080 instead
  paddock port add 3000 --host-port 8080

  # See which ports are forwarded
  paddock port list

  # Stop forwarding it
  paddock port remove 3000

  # Print the forwarded ports from a script
  paddock port list --json | jq '.ports[].port'`,
		Args: argcheck.Subcommand,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		SuggestionsMinimumDistance: 2,
		// The verbs are left to instance and project, which have them too.
		SuggestFor: []string{"forward", "unforward", "bind", "unbind"},
	}
	client := lima.Client{}
	cmd.AddCommand(
		newAddCommand(client),
		newListCommand(client, term.IsTerminal),
		newRemoveCommand(client),
	)
	return cmd
}
