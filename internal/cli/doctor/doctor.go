// Package doctor implements "paddock doctor", which checks that the host has
// what paddock needs. It changes nothing and makes no network requests.
package doctor

import (
	"context"
	"fmt"
	"io"
	"os/exec"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/host"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

type options struct {
	json bool
}

type result struct {
	OK     bool    `json:"ok"` // whether every required check passed
	Checks []check `json:"checks"`
}

// sizeNote explains warnings about the host's resources. It follows "Note:".
const sizeNote = `disk and memory warnings are based on what paddock suggests for an instance. To
use fewer resources, choose less when this asks:
  paddock instance create
`

func New() *cobra.Command {
	return newCommand(checker{client: lima.Client{}, git: git.Client{}, host: host.Host{}, lookPath: exec.LookPath})
}

func newCommand(c checker) *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check that the host has what paddock needs",
		Long: fmt.Sprintf(`Check that the host has what paddock needs. doctor changes nothing and makes no
network requests. It gives details only of the checks that do not pass.

Required, or doctor fails with exit code 5:
  platform        a Mac with Apple Silicon, running macOS %s or later
  virtualization  support for running VMs
  lima            Lima %s or later
  ssh             the ssh program, which Lima uses to reach the VM
  ssh-keygen      the ssh-keygen program, which Lima uses to make its key
  git             git %s or later, which paddock uses to copy projects

Only warned about:
  less            the less program, which shows changes in project reviews
  disk            %d GiB of free space
  memory          more than %d GiB of memory

The disk and memory figures are what "paddock instance create" suggests for an
instance. You can choose less when it asks.

With --json, the checks are printed to stdout as one JSON object, even if some
fail, and errors are printed to stderr as JSON.`, minMacOS, lima.MinVersion, git.MinVersion, defaultDiskGiB, defaultMemoryGiB),
		Example: `  # Check the host
  paddock doctor

  # List the checks that did not pass
  paddock doctor --json | jq '.checks[] | select(.status != "ok")'`,
		Args: argcheck.None,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), c, opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}

	cmd.Flags().BoolVar(&opts.json, "json", false, "print the checks as JSON")
	return cmd
}

func run(ctx context.Context, c checker, opts options, stdout, stderr io.Writer) error {
	checks := c.run(ctx)
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}

	var required, failed int
	var hinted bool
	for _, ck := range checks {
		if ck.Required {
			required++
		}
		if ck.Status == statusFail {
			failed++
		}
		hinted = hinted || ck.Hint != ""
	}

	if opts.json {
		if err := output.WriteJSON(stdout, result{OK: failed == 0, Checks: checks}); err != nil {
			return err
		}
	} else {
		for _, ck := range checks {
			status := term.Paint(stdout, statusStyle(ck.Status), fmt.Sprintf("%-4s", ck.Status))
			line := fmt.Sprintf("%s  %s", status, ck.Name)
			if ck.Message != "" {
				line = fmt.Sprintf("%s  %-14s  %s", status, ck.Name, term.Paint(stdout, lipgloss.NewStyle().Faint(true), ck.Message))
			}
			if _, err := fmt.Fprintln(stdout, line); err != nil {
				return err
			}
		}
		if hinted {
			_, _ = fmt.Fprintf(stderr, "%s %s", term.Paint(stderr, lipgloss.NewStyle().Foreground(lipgloss.Magenta), "Note:"), sizeNote)
		}
	}

	if failed > 0 {
		return clierr.Conflict(nil, "", "%d of %d required checks failed", failed, required)
	}
	return nil
}

func statusStyle(status string) lipgloss.Style {
	color := lipgloss.Green
	switch status {
	case statusWarn:
		color = lipgloss.Yellow
	case statusFail:
		color = lipgloss.Red
	}
	return lipgloss.NewStyle().Foreground(color)
}
