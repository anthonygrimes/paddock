package preset

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type removeOptions struct {
	yes     bool
	json    bool
	noInput bool
}

type removeResult struct {
	Outcome string `json:"outcome"` // "removed"
	Preset  struct {
		Name string `json:"name"`
		Path string `json:"path"` // where it was
	} `json:"preset"`
}

func newRemoveCommand(isTerminal func(stream any) bool) *cobra.Command {
	var opts removeOptions
	cmd := &cobra.Command{
		Use:   "remove <name>",
		Short: "Delete a preset",
		Long: `Delete a preset. This cannot be undone. Instances that were created from it are
not affected.

remove asks you to confirm. --yes skips the question. With --json or --no-input,
or when stdin or stderr is not a terminal, remove does not ask: it fails unless
--yes is given.

With --json, the outcome is printed to stdout as one JSON object, and errors are
printed to stderr as JSON.`,
		Example: `  # Delete the preset named "web"
  paddock preset remove web

  # Delete it without being asked
  paddock preset remove web --yes`,
		Args:              nameArg,
		ValidArgsFunction: complete.PresetArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			canAsk := !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr)
			return runRemove(cmd.Context(), args[0], canAsk, opts, stdin, cmd.OutOrStdout(), stderr)
		},
	}

	f := cmd.Flags()
	f.BoolVarP(&opts.yes, "yes", "y", false, "delete without asking")
	f.BoolVar(&opts.json, "json", false, "print the outcome as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if confirmation is needed")
	return cmd
}

func runRemove(ctx context.Context, name string, canAsk bool, opts removeOptions, stdin io.Reader, stdout, stderr io.Writer) error {
	store, err := open()
	if err != nil {
		return err
	}
	// Do not ask about a preset that is not there. A damaged one can be removed.
	exists, err := store.Exists(name)
	if err != nil {
		return clierr.Runtime(err, "", "could not look for preset %q", name)
	}
	if !exists {
		return notFound(name)
	}
	if !opts.yes {
		refused := clierr.Usage(nil, suggest.Preset("remove", name, "--yes"), "refusing to delete preset %q without confirmation: pass --yes", name)
		cancelled := clierr.Conflict(nil, "", "cancelled: preset %q was kept", name)
		if err := prompt.Require(canAsk, refused, cancelled, func() (bool, error) {
			return prompt.Confirm(ctx, stdin, stderr, fmt.Sprintf("Delete preset %q?", name))
		}); err != nil {
			return err
		}
	}
	if err := store.Remove(name); errors.Is(err, preset.ErrNotFound) {
		return notFound(name)
	} else if err != nil {
		return clierr.Runtime(err, "", "could not delete preset %q", name)
	}

	if opts.json {
		res := removeResult{Outcome: "removed"}
		res.Preset.Name, res.Preset.Path = name, store.Path(name)
		return output.WriteJSON(stdout, res)
	}
	_, err = fmt.Fprintf(stdout, "Deleted preset %q\n", name)
	return err
}
