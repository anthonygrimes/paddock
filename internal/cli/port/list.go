package port

import (
	"context"
	"fmt"
	"io"
	"strconv"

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
	Ports []output.Port `json:"ports"` // never null
}

func newListCommand(client lima.Client, isTerminal func(stream any) bool) *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the forwarded ports of an instance",
		Long: `List the ports of an instance that "paddock port add" forwarded, one per line,
each with the address on the host that leads to it. An instance that is not
running has none.

On a terminal, they are shown under a header. Piped output has no header.

Ports that Lima forwards itself, because your own template says so, are left
out.

With --json, the ports are printed to stdout as one JSON object, and errors are
printed to stderr as JSON.`,
		Example: `  # List the default instance's forwarded ports
  paddock port list

  # List those of the instance named "dev"
  paddock port list --instance dev

  # Print the port on the host that leads to port 3000
  paddock port list --json | jq '.ports[] | select(.port == 3000).host_port'`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			return runList(cmd.Context(), client, isTerminal, opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance whose ports to list")
	f.BoolVar(&opts.json, "json", false, "print the ports as JSON")
	complete.InstanceFlag(cmd)
	return cmd
}

func runList(ctx context.Context, client lima.Client, isTerminal func(stream any) bool, opts listOptions, stdout, stderr io.Writer) error {
	inst, err := preflight.Instance(ctx, client, opts.instance)
	if err != nil {
		return err
	}
	found, err := client.Ports(ctx, inst)
	if err != nil {
		return clierr.Unexpected(err, "could not list the forwarded ports of instance %q", opts.instance)
	}

	if opts.json {
		ports := []output.Port{}
		for _, p := range found {
			ports = append(ports, output.NewPort(opts.instance, p))
		}
		return output.WriteJSON(stdout, listResult{Ports: ports})
	}

	if len(found) == 0 && isTerminal(stdout) {
		// Not when piped, so that there are as many lines as ports.
		_, _ = fmt.Fprintf(stderr, "No forwarded ports found in instance %q.\n", opts.instance)
		output.Hint(stderr, "run %q to forward one", suggest.Port("add", opts.instance, "<port>"))
	}
	if len(found) > 0 && isTerminal(stdout) {
		var rows [][]string
		for _, p := range found {
			rows = append(rows, []string{strconv.Itoa(p.Guest), p.HostAddr()})
		}
		return output.Table(stdout, []string{"PORT", "HOST ADDRESS"}, rows, nil)
	}

	for _, p := range found {
		if _, err := fmt.Fprintf(stdout, "%-5d  %s\n", p.Guest, p.HostAddr()); err != nil {
			return err
		}
	}
	return nil
}
