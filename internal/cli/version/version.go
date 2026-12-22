// Package version implements "paddock version", which prints paddock's version
// and the platform it was built for.
package version

import (
	"fmt"

	"github.com/anthonygrimes/paddock/internal/buildinfo"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/spf13/cobra"
)

type result struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
}

// Line is the human form of paddock's version, without a newline.
func Line() string {
	return fmt.Sprintf("paddock %s (%s)", buildinfo.Version(), buildinfo.Platform())
}

func New() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print paddock's version",
		Long: `Print paddock's version and the platform it was built for.

With --json, they are printed to stdout as one JSON object.`,
		Example: `  # Print paddock's version
  paddock version

  # Read it from a script
  paddock version --json | jq -r .version`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON {
				return output.WriteJSON(cmd.OutOrStdout(), result{Version: buildinfo.Version(), Platform: buildinfo.Platform()})
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), Line())
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the version as JSON")
	return cmd
}
