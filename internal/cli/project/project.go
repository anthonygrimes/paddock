// Package project implements "paddock project", which groups the commands that
// act on projects in paddock's instances.
package project

import (
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/pager"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

// New returns the project command and its subcommands.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage projects in paddock's instances",
		Long: `Manage projects in paddock's instances. A project is a copy of a git repository
on the host, in ~/projects/<name> in the VM.

Code only moves when you run one of these commands on the host. The VM cannot
reach the host's repository, and no git remote is set up between them. Work comes
back as commits that you review, and becomes a branch once you accept it.

A project that was started in the VM has no repository on the host yet: "paddock
project import" copies its files to a new one.

Commands act on the default instance, "paddock", unless --instance names
another.`,
		Example: `  # Add the current repository to the default instance
  paddock project add

  # Send it the commits you have made since
  paddock project push

  # See which commits there are to review or push
  paddock project status

  # Review the commits made in the instance, then accept or reject them
  paddock project review

  # Discard the work in the instance and start again from the current branch
  paddock project reset

  # Copy a project that was started in the instance to the host
  paddock project import my-app

  # See which projects there are, and the branch each is on
  paddock project list

  # Remove it from the instance
  paddock project remove`,
		Args: argcheck.Subcommand,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		SuggestionsMinimumDistance: 2,
	}
	client := lima.Client{}
	cmd.AddCommand(
		newAddCommand(client),
		newImportCommand(client, term.IsTerminal),
		newListCommand(client, term.IsTerminal),
		newPullCommand(client),
		newPushCommand(client),
		newRemoveCommand(client, term.IsTerminal),
		newResetCommand(client, term.IsTerminal),
		newReviewCommand(client, term.IsTerminal, pager.Show, showReviewScreen),
		newStatusCommand(client),
	)
	// Point "paddock add" and the like to "paddock project".
	for _, sub := range cmd.Commands() {
		if !sub.Hidden {
			cmd.SuggestFor = append(cmd.SuggestFor, sub.Name())
		}
	}
	return cmd
}
