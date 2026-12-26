package port

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"strconv"
	"time"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type addOptions struct {
	instance string
	hostPort string
	json     bool
}

type addResult struct {
	Outcome string      `json:"outcome"` // "added" or "already_added"
	Port    output.Port `json:"port"`
}

func newAddCommand(client lima.Client) *cobra.Command {
	var opts addOptions
	cmd := &cobra.Command{
		Use:   "add <port>",
		Short: "Forward a port of an instance",
		Long: `Forward a TCP port of an instance: open a port on the host that leads to it. The
instance must be running.

The port on the host has the same number, unless --host-port gives another. It is
open at 127.0.0.1 only, so other machines cannot reach it. Whatever listens on
the port in the VM then answers there, so only add ports that you want to use.

add returns at once and the port stays open in the background, until you run
"paddock port remove" or the instance stops. Nothing needs to listen in the VM
yet, but connections fail until something does.

If the port is already forwarded from the same port on the host, add does
nothing and succeeds.

With --json, the outcome and the port are printed to stdout as one JSON object,
and errors are printed to stderr as JSON.`,
		Example: `  # Reach port 3000 of the default instance at 127.0.0.1:3000
  paddock port add 3000

  # Reach port 3000 of the instance named "dev" at 127.0.0.1:8080
  paddock port add 3000 --host-port 8080 --instance dev

  # Add it from a script and read the outcome as JSON
  paddock port add 3000 --json | jq -r .outcome`,
		Args:              argcheck.Port,
		ValidArgsFunction: cobra.NoFileCompletions,
		SuggestFor:        []string{"forward", "bind"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			guest, err := argcheck.ParsePort(cmd, args[0])
			if err != nil {
				return err
			}
			p := lima.Port{Guest: guest, Host: guest}
			if cmd.Flags().Changed("host-port") {
				if p.Host, err = argcheck.ParsePort(cmd, opts.hostPort); err != nil {
					return err
				}
			}
			return runAdd(cmd.Context(), client, p, opts, cmd.OutOrStdout(), output.Progress(cmd.ErrOrStderr(), opts.json))
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.hostPort, "host-port", "", "the `port` to open on the host (default the same port)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance whose port to forward")
	f.BoolVar(&opts.json, "json", false, "print the outcome and the port as JSON")
	complete.InstanceFlag(cmd)
	if err := cmd.RegisterFlagCompletionFunc("host-port", cobra.NoFileCompletions); err != nil {
		panic(err) // there is no such flag
	}
	return cmd
}

func runAdd(ctx context.Context, client lima.Client, p lima.Port, opts addOptions, stdout, stderr io.Writer) error {
	inst, err := preflight.RunningInstance(ctx, client, opts.instance)
	if err != nil {
		return err
	}
	ports, err := client.Ports(ctx, inst)
	if err != nil {
		return clierr.Unexpected(err, "could not check which ports of instance %q are forwarded", opts.instance)
	}
	for _, old := range ports {
		if old == p {
			if opts.json {
				return output.WriteJSON(stdout, addResult{Outcome: "already_added", Port: output.NewPort(opts.instance, p)})
			}
			_, err := fmt.Fprintf(stdout, "%s is already forwarded to port %d in instance %q\n", p.HostAddr(), p.Guest, opts.instance)
			return err
		}
		if old.Guest == p.Guest {
			return clierr.Conflict(nil, suggest.Port("remove", opts.instance, strconv.Itoa(p.Guest)),
				"port %d in instance %q is already forwarded from %s; remove that first", p.Guest, opts.instance, old.HostAddr())
		}
	}
	if err := checkHostPort(ctx, p, opts.instance); err != nil {
		return err
	}

	style.Action(stderr, "Forwarding port %d of instance %q...", p.Guest, opts.instance)
	if err := client.AddPort(ctx, inst, p); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		// Another program may have taken the port since.
		if err := checkHostPort(ctx, p, opts.instance); err != nil {
			return err
		}
		return clierr.Unexpected(err, "could not forward port %d of instance %q", p.Guest, opts.instance)
	}

	if opts.json {
		return output.WriteJSON(stdout, addResult{Outcome: "added", Port: output.NewPort(opts.instance, p)})
	}
	_, err = fmt.Fprintf(stdout, "Forwarded %s to port %d in instance %q\n", p.HostAddr(), p.Guest, opts.instance)
	return err
}

// checkHostPort returns a user-facing error unless p's port on the host can be
// opened.
func checkHostPort(ctx context.Context, p lima.Port, instance string) error {
	another := suggest.Port("add", instance, strconv.Itoa(p.Guest), "--host-port", "<port>")
	inUse := func(cause error) error {
		return clierr.Conflict(cause, another, "port %d on the host is already in use; choose another", p.Host)
	}

	// macOS lets a program open a port at 127.0.0.1 that another has open at every
	// address, which would then be cut off. Only connecting to it finds that.
	dialer := net.Dialer{Timeout: time.Second}
	if conn, err := dialer.DialContext(ctx, "tcp", p.HostAddr()); err == nil {
		_ = conn.Close()
		return inUse(nil)
	}
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", p.HostAddr())
	switch {
	case err == nil:
		return listener.Close()
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case errors.Is(err, fs.ErrPermission):
		return clierr.Permission(err, another, "no permission to open port %d on the host; choose one from 1024 up", p.Host)
	}
	return inUse(err)
}
