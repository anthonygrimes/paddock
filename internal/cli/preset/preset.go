// Package preset implements "paddock preset", which groups the commands that act
// on saved configurations of instances.
package preset

import (
	"errors"
	"strings"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/provision"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

// New returns the preset command and its subcommands.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "preset",
		Short: "Manage saved configurations of instances",
		Long: `Manage presets: what to install in an instance and how large to make it, saved
under a name. "paddock instance create" offers to save your answers as a preset,
and creates an instance from one with --preset, without asking anything.

Each preset is a file in paddock/presets/ in XDG_CONFIG_HOME. If that is not
set, it is in ~/Library/Application Support on macOS.`,
		Example: `  # See which presets there are
  paddock preset list

  # See what is in the one named "web"
  paddock preset show web

  # Create an instance from it
  paddock instance create --preset web

  # Delete it
  paddock preset remove web`,
		Args: argcheck.Subcommand,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		SuggestionsMinimumDistance: 2,
	}
	cmd.AddCommand(
		newListCommand(term.IsTerminal),
		newRemoveCommand(term.IsTerminal),
		newShowCommand(),
	)
	return cmd
}

// described is how --json output describes a preset.
type described struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// The configuration is left out if the preset cannot be read, and Error says
	// why.
	*provision.Config
	Error string `json:"error,omitempty"`
}

// nameArg is a cobra.PositionalArgs that accepts exactly one preset name.
func nameArg(cmd *cobra.Command, args []string) error {
	help := cmd.CommandPath() + " --help"
	if len(args) == 0 {
		return clierr.Usage(nil, "paddock preset list", "%s needs the name of a preset", cmd.Name())
	}
	if len(args) > 1 {
		return clierr.Usage(nil, help, "%s takes one preset name, got %q", cmd.Name(), strings.Join(args, " "))
	}
	return argcheck.PresetName(cmd, args[0])
}

func open() (preset.Store, error) {
	s, err := preset.Open()
	if err != nil {
		return s, clierr.Runtime(err, "", "could not find the directory for presets")
	}
	return s, nil
}

func notFound(name string) error {
	return clierr.NotFound(nil, "paddock preset list", "preset %q does not exist", name)
}

// loadError returns the error for a preset that could not be loaded.
func loadError(err error, name string) error {
	if errors.Is(err, preset.ErrNotFound) {
		return notFound(name)
	}
	return clierr.Runtime(err, suggest.Preset("remove", name), "could not read preset %q; fix its file or remove it", name)
}
