package preset

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/provision"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type listResult struct {
	Presets []described `json:"presets"` // never null
}

func newListCommand(isTerminal func(stream any) bool) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the presets",
		Long: `List the presets, one per line, each with the size of its instances and the tools
it installs. One that cannot be read shows "(unreadable)"; "paddock preset show"
says why.

On a terminal, they are shown under a header, and tools that do not fit continue
on the next line. Piped output has no header, and one line per preset.

With --json, the presets are printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # List the presets
  paddock preset list

  # Print the names of those that install Docker
  paddock preset list --json | jq -r '.presets[] | select(.tools | index("docker")).name'`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runList(isTerminal, asJSON, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the presets as JSON")
	return cmd
}

func runList(isTerminal func(stream any) bool, asJSON bool, stdout, stderr io.Writer) error {
	store, err := open()
	if err != nil {
		return err
	}
	names, err := store.Names()
	if err != nil {
		return clierr.Runtime(err, "", "could not list the presets")
	}

	presets := []described{}
	var width int
	for _, name := range names {
		d := described{Name: name, Path: store.Path(name)}
		if c, err := store.Load(name); err != nil {
			d.Error = err.Error()
		} else {
			d.Config = &c
		}
		presets = append(presets, d)
		width = max(width, len(name))
	}
	if asJSON {
		return output.WriteJSON(stdout, listResult{Presets: presets})
	}

	if len(presets) == 0 && isTerminal(stdout) {
		// Not when piped, so that there are as many lines as presets.
		_, _ = fmt.Fprintln(stderr, "No presets found.")
		output.Hint(stderr, "run %q first; it offers to save your answers as a preset", suggest.Instance("create", instancename.Default))
	}
	if len(presets) > 0 && isTerminal(stdout) {
		var rows [][]string
		for _, d := range presets {
			if d.Config == nil {
				rows = append(rows, []string{d.Name, "(unreadable)", ""})
			} else {
				rows = append(rows, []string{d.Name, d.Sizes(), toolNames(*d.Config)})
			}
		}
		return output.Table(stdout, []string{"NAME", "SIZE", "TOOLS"}, rows, func(row, col int) lipgloss.Style {
			if col == 1 && presets[row].Config == nil {
				return lipgloss.NewStyle().Foreground(lipgloss.Red)
			}
			return lipgloss.NewStyle()
		})
	}

	for _, d := range presets {
		details := "(unreadable)"
		if d.Config != nil {
			details = d.Sizes() + "  " + toolNames(*d.Config)
		}
		if _, err := fmt.Fprintf(stdout, "%-*s  %s\n", width, d.Name, details); err != nil {
			return err
		}
	}
	return nil
}

// toolNames returns the names of the tools that c installs, or "none".
func toolNames(c provision.Config) string {
	var names []string
	for _, t := range c.Selected() {
		names = append(names, t.Label)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
