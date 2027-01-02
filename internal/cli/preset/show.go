package preset

import (
	"fmt"

	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/spf13/cobra"
)

type showResult struct {
	Preset described `json:"preset"`
}

func newShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Print what is in a preset",
		Long: `Print what is in a preset: the size of its instances and the tools it installs.

With --json, the preset is printed to stdout as one JSON object, along with the
path of its file, and errors are printed to stderr as JSON.`,
		Example: `  # Print what is in the preset named "web"
  paddock preset show web

  # Print where it is kept
  paddock preset show web --json | jq -r .preset.path`,
		Args:              nameArg,
		ValidArgsFunction: complete.PresetArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := open()
			if err != nil {
				return err
			}
			name := args[0]
			c, err := store.Load(name)
			if err != nil {
				return loadError(err, name)
			}
			if asJSON {
				return output.WriteJSON(cmd.OutOrStdout(), showResult{Preset: described{Name: name, Path: store.Path(name), Config: &c}})
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), c.Describe())
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the preset as JSON")
	return cmd
}
