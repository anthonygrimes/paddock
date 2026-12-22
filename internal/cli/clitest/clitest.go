// Package clitest helps test paddock's commands.
package clitest

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
)

// Run runs cmd with stdin and args, and returns what it printed.
func Run(ctx context.Context, cmd *cobra.Command, stdin string, args ...string) (stdout, stderr string, err error) {
	var out, errOut strings.Builder
	// Cobra reads os.Args if it is given nil.
	cmd.SetArgs(append([]string{}, args...))
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	err = cmd.ExecuteContext(ctx)
	return out.String(), errOut.String(), err
}
