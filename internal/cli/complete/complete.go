// Package complete suggests names for the arguments and flags that commands
// share. There is nowhere to show an error, so it then suggests nothing.
package complete

import (
	"context"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/transfer"
	"github.com/spf13/cobra"
)

const noFiles = cobra.ShellCompDirectiveNoFileComp

// InstanceArg completes a command's only argument with the names of paddock's
// instances. It is a cobra.CompletionFunc.
func InstanceArg(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, noFiles
	}
	return instances(cmd.Context()), noFiles
}

// InstanceFlag completes cmd's --instance with the names of paddock's instances.
func InstanceFlag(cmd *cobra.Command) {
	register(cmd, "instance", func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return instances(cmd.Context()), noFiles
	})
}

func instances(ctx context.Context) []cobra.Completion {
	found, _ := lima.Client{}.Instances(ctx)
	var names []cobra.Completion
	for _, inst := range found {
		names = append(names, cobra.CompletionWithDesc(inst.Name, inst.Status))
	}
	return names
}

// HostBranchFlag completes cmd's --branch with the local branches of the
// repository that cmd's arguments name.
func HostBranchFlag(cmd *cobra.Command) {
	register(cmd, "branch", func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		ctx := cmd.Context()
		client := git.Client{}
		if len(args) > 1 || client.Available(ctx) != nil {
			return nil, noFiles
		}
		repo, err := client.Open(ctx, argcheck.PathFrom(args))
		if err != nil {
			return nil, noFiles
		}
		branches, _ := repo.Branches(ctx)
		return branches, noFiles
	})
}

// InstanceBranchFlag completes cmd's --branch with the branches in the VM of the
// project that cmd's arguments name. instance is where cmd's --instance is kept.
func InstanceBranchFlag(cmd *cobra.Command, instance *string) {
	register(cmd, "branch", func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		ctx, client := cmd.Context(), lima.Client{}
		if len(args) > 1 {
			return nil, noFiles
		}
		repo, err := transfer.OpenRepo(ctx, cmd.Name(), argcheck.PathFrom(args))
		if err != nil {
			return nil, noFiles
		}
		record, ok, err := transfer.ReadRecord(ctx, repo, *instance)
		if err != nil || !ok {
			return nil, noFiles
		}
		if _, err := preflight.RunningInstance(ctx, client, *instance); err != nil {
			return nil, noFiles
		}
		branches, _ := client.ProjectBranches(ctx, *instance, record.Project)
		var names []cobra.Completion
		for _, b := range branches {
			if escape.Line(b) == b {
				names = append(names, b)
			}
		}
		return names, noFiles
	})
}

func register(cmd *cobra.Command, flag string, f cobra.CompletionFunc) {
	if err := cmd.RegisterFlagCompletionFunc(flag, f); err != nil {
		panic(err) // cmd has no such flag, which is a mistake in its code
	}
}
