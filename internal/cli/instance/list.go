package instance

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type listOptions struct {
	json bool
}

// noPreset stands in for the preset of an instance that has none, or whose preset
// is not known.
const noPreset = "-"

type listResult struct {
	Instances []output.Instance `json:"instances"` // never null
}

func newListCommand(client limaClient, isTerminal func(stream any) bool) *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List paddock's instances",
		Long: `List paddock's instances, one per line, each with its status exactly as Lima
reports it: "Running", "Stopped" or "Broken", for example. Lima VMs that are not
paddock's are left out.

On a terminal, they are shown under a header, along with the preset that each was
created from or saved as. That is "-" if there is none, or if an older paddock
created the instance. Piped output has no header and no presets; use --json.

With --json, the instances and their details are printed to stdout as one JSON
object, and errors are printed to stderr as JSON.`,
		Example: `  # List the instances
  paddock instance list

  # Print the names of those that are running
  paddock instance list --json | jq -r '.instances[] | select(.status == "Running").name'`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(cmd.Context(), client, isTerminal, opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the instances as JSON")
	return cmd
}

func runList(ctx context.Context, client limaClient, isTerminal func(stream any) bool, opts listOptions, stdout, stderr io.Writer) error {
	if err := preflight.Lima(client); err != nil {
		return err
	}
	found, err := client.Instances(ctx)
	if err != nil {
		return clierr.Unexpected(err, "could not list the instances")
	}

	if opts.json {
		instances := []output.Instance{}
		for _, inst := range found {
			instances = append(instances, output.NewInstance(inst))
		}
		return output.WriteJSON(stdout, listResult{Instances: instances})
	}

	if len(found) == 0 && isTerminal(stdout) {
		// Not when piped, so that there are as many lines as instances.
		_, _ = fmt.Fprintln(stderr, "No instances found.")
		output.Hint(stderr, "run %q to create one", suggest.Instance("create", instancename.Default))
	}
	if len(found) > 0 && isTerminal(stdout) {
		var rows [][]string
		for _, inst := range found {
			rows = append(rows, []string{inst.Name, inst.Status, cmp.Or(inst.Preset, noPreset)})
		}
		return output.Table(stdout, []string{"NAME", "STATUS", "PRESET"}, rows, func(row, col int) lipgloss.Style {
			if col == 1 {
				return statusStyle(found[row].Status)
			}
			return lipgloss.NewStyle().Faint(col == 2 && found[row].Preset == "")
		})
	}

	var width int
	for _, inst := range found {
		width = max(width, len(inst.Name))
	}
	for _, inst := range found {
		if _, err := fmt.Fprintf(stdout, "%-*s  %s\n", width, inst.Name, inst.Status); err != nil {
			return err
		}
	}
	return nil
}

// statusStyle returns the style of a status that Lima reports.
func statusStyle(status string) lipgloss.Style {
	s := lipgloss.NewStyle()
	switch status {
	case "Running":
		return s.Foreground(lipgloss.Green)
	case "Stopped":
		return s.Faint(true)
	case "Broken":
		return s.Foreground(lipgloss.Red)
	}
	return s.Foreground(lipgloss.Yellow)
}
