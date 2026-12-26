package port

import (
	"context"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/spf13/cobra"
)

type removeOptions struct {
	instance string
	json     bool
}

type removeResult struct {
	Outcome string      `json:"outcome"` // "removed" or "not_forwarded"
	Port    output.Port `json:"port"`
}

func newRemoveCommand(client lima.Client) *cobra.Command {
	var opts removeOptions
	cmd := &cobra.Command{
		Use:   "remove <port>",
		Short: "Stop forwarding a port of an instance",
		Long: `Stop forwarding a port of an instance: close the port on the host that leads to
it, along with any open connections. What listens in the VM is left alone.

Give the port in the VM, as for "paddock port add", even if the one on the host
is different. If it is not forwarded, remove does nothing and succeeds.

With --json, the outcome and the port are printed to stdout as one JSON object,
and errors are printed to stderr as JSON.`,
		Example: `  # Stop forwarding port 3000 of the default instance
  paddock port remove 3000

  # Stop forwarding port 3000 of the instance named "dev"
  paddock port remove 3000 --instance dev

  # Remove it from a script and read the outcome as JSON
  paddock port remove 3000 --json | jq -r .outcome`,
		Args:              argcheck.Port,
		ValidArgsFunction: complete.PortArg(&opts.instance),
		SuggestFor:        []string{"unforward", "unbind"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			guest, err := argcheck.ParsePort(cmd, args[0])
			if err != nil {
				return err
			}
			return runRemove(cmd.Context(), client, guest, opts, cmd.OutOrStdout())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the port")
	f.BoolVar(&opts.json, "json", false, "print the outcome and the port as JSON")
	complete.InstanceFlag(cmd)
	return cmd
}

func runRemove(ctx context.Context, client lima.Client, guest int, opts removeOptions, stdout io.Writer) error {
	inst, err := preflight.Instance(ctx, client, opts.instance)
	if err != nil {
		return err
	}
	ports, err := client.Ports(ctx, inst)
	if err != nil {
		return clierr.Unexpected(err, "could not check which ports of instance %q are forwarded", opts.instance)
	}

	res := removeResult{Outcome: "not_forwarded", Port: output.Port{Instance: opts.instance, Port: guest}}
	message := fmt.Sprintf("Port %d in instance %q is not forwarded", guest, opts.instance)
	// There is more than one only if two adds ran at the same time.
	for _, p := range ports {
		if p.Guest != guest {
			continue
		}
		if err := client.RemovePort(ctx, inst, p); err != nil {
			return clierr.Unexpected(err, "could not stop forwarding port %d of instance %q", guest, opts.instance)
		}
		res = removeResult{Outcome: "removed", Port: output.NewPort(opts.instance, p)}
		message = fmt.Sprintf("Stopped forwarding %s to port %d in instance %q", p.HostAddr(), guest, opts.instance)
	}

	if opts.json {
		return output.WriteJSON(stdout, res)
	}
	_, err = fmt.Fprintln(stdout, message)
	return err
}
