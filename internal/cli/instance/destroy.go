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
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type destroyOptions struct {
	confirm string // the name of the instance to destroy, or "" to ask
	json    bool
	preview bool
	noInput bool
}

type destroyResult struct {
	Outcome string `json:"outcome"` // "destroyed"
	Preview bool   `json:"preview"` // whether nothing was changed
	// Instance has only the names, and the status before it was destroyed.
	Instance output.Instance `json:"instance"`
	Next     string          `json:"next"` // the command to run next
}

// destroyer is one run of the destroy command.
type destroyer struct {
	client limaClient
	name   string // the instance to destroy
	opts   destroyOptions
	canAsk bool // whether there is someone to confirm
	hint   bool // whether there is someone to suggest the next command to
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func newDestroyCommand(client limaClient, isTerminal func(stream any) bool) *cobra.Command {
	var opts destroyOptions
	cmd := &cobra.Command{
		Use:   "destroy [name]",
		Short: "Destroy an instance",
		Long: `Destroy an instance: delete its Lima VM. Without a name, that is the default
instance, "paddock".

The VM is stopped if it is running, then deleted along with its disk and
all data in it. This cannot be undone.

destroy first prints what will be deleted, then asks you to type the
instance's name. --confirm <name> gives it up front and skips the question; it
must match the instance being destroyed. With --json or --no-input, or when
stdin or stderr is not a terminal, destroy does not ask: it fails unless
--confirm is given.

--preview prints what will be deleted, but changes nothing.

With --json, the outcome is printed to stdout as one JSON object, and
errors are printed to stderr as JSON.`,
		Example: `  # See what will be deleted, then type the instance's name to destroy it
  paddock instance destroy

  # Only see what would be deleted
  paddock instance destroy --preview

  # Destroy the default instance without being asked
  paddock instance destroy --confirm paddock

  # Destroy the instance named "dev" without being asked
  paddock instance destroy dev --confirm dev

  # Destroy it from a script and read the outcome as JSON
  paddock instance destroy --confirm paddock --json | jq .outcome`,
		Args:              argcheck.Instance,
		ValidArgsFunction: complete.InstanceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			name := argcheck.InstanceFrom(args)
			if err := checkConfirmFlag(cmd, name); err != nil {
				return err
			}
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			d := destroyer{
				client: client,
				name:   name,
				opts:   opts,
				canAsk: !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr),
				hint:   isTerminal(stderr),
				stdin:  stdin,
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(stderr, opts.json),
			}
			return d.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.confirm, "confirm", "", "destroy without asking; `name` must be the instance's name")
	f.BoolVarP(&opts.preview, "preview", "n", false, "print what would be deleted, without deleting it")
	f.BoolVar(&opts.json, "json", false, "print the outcome as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if confirmation is needed")
	return cmd
}

func (d destroyer) run(ctx context.Context) error {
	if err := preflight.InstanceExists(ctx, d.client, d.name); err != nil {
		return err
	}

	// The details are only for the warning and the result: carry on without it.
	inst, err := d.client.Instance(ctx, d.name)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		inst = lima.Instance{Name: d.name}
	}

	res := destroyResult{
		Outcome:  "destroyed",
		Preview:  d.opts.preview,
		Instance: output.Instance{Name: d.name, VMName: inst.VMName, Status: inst.Status},
		Next:     suggest.Instance("create", d.name),
	}
	if d.opts.preview {
		if d.opts.json {
			return output.WriteJSON(d.stdout, res)
		}
		_, err := fmt.Fprint(d.stdout, deletionItems(inst))
		return err
	}

	_, _ = fmt.Fprint(d.stderr, deletionWarning(d.stderr, inst))
	if d.opts.confirm == "" {
		if err := d.confirm(ctx); err != nil {
			return err
		}
	}

	if err := d.destroy(ctx); err != nil {
		return err
	}

	if d.opts.json {
		return output.WriteJSON(d.stdout, res)
	}
	if _, err := fmt.Fprintf(d.stdout, "Destroyed instance %q\n", d.name); err != nil {
		return err
	}
	if d.hint {
		output.Hint(d.stderr, "run %q to make a new one", suggest.Instance("create", d.name))
	}
	return nil
}

// destroy deletes the instance. On a terminal, it shows a spinner while it waits.
func (d destroyer) destroy(ctx context.Context) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	err := wait(cancel, d.stdin, d.stderr, fmt.Sprintf("Destroying instance %q...", d.name), func() error {
		return d.client.Delete(ctx, d.name)
	})
	if err == nil {
		return nil // even if interrupted, as the instance is gone
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return clierr.Unexpected(err, "could not destroy instance %q", d.name)
}

// confirm returns nil only if the user types the instance's name.
func (d destroyer) confirm(ctx context.Context) error {
	refused := clierr.Usage(nil, suggest.Instance("destroy", d.name, "--confirm", d.name),
		"refusing to destroy instance %q without confirmation: pass --confirm %s", d.name, d.name)
	cancelled := clierr.Conflict(nil, "", "cancelled: instance %q was not destroyed", d.name)
	return prompt.Require(d.canAsk, refused, cancelled, func() (bool, error) {
		return prompt.ConfirmName(ctx, d.stdin, d.stderr, d.name)
	})
}
