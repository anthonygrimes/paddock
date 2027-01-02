package instance

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

// deletionWarning returns what to print on w before deleting inst.
func deletionWarning(w io.Writer, inst lima.Instance) string {
	heading := term.Paint(w, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red), "This will permanently delete:")
	return heading + "\n" + deletionItems(inst)
}

// deletionItems lists what deleting inst deletes, one item per line. It leaves out
// details that are not known.
func deletionItems(inst lima.Instance) string {
	var b strings.Builder
	if inst.VMName != "" {
		fmt.Fprintf(&b, "  - the Lima VM %q", inst.VMName)
	} else {
		fmt.Fprintf(&b, "  - the instance %q", inst.Name)
	}
	if inst.Status != "" {
		fmt.Fprintf(&b, " (%s)", inst.Status)
	}
	b.WriteString("\n  - its disk and all data in it, including any projects\n")
	if inst.Dir != "" {
		fmt.Fprintf(&b, "  - its directory, %s\n", inst.Dir)
	}
	return b.String()
}

// checkConfirmFlag returns a usage error if cmd was given a --confirm that does
// not name the instance that cmd acts on, which is called name.
func checkConfirmFlag(cmd *cobra.Command, name string) error {
	// An empty name is wrong too: it may be an unset variable in a script.
	f := cmd.Flags().Lookup("confirm")
	if !f.Changed || f.Value.String() == name {
		return nil
	}
	// Do not suggest confirming name: "destroy --confirm dev" was more likely
	// meant for dev than for the default instance.
	return clierr.Usage(nil, cmd.CommandPath()+" --help", "--confirm %q does not match the instance to delete, %q; nothing was deleted", f.Value, name)
}
