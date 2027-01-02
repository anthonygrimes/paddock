// Package complete suggests names for the arguments and flags that commands
// share. There is nowhere to show an error, so it then suggests nothing.
package complete

import (
	"context"
	"strconv"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/projectname"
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
		return projectBranches(ctx, *instance, record.Project), noFiles
	})
}

// ProjectBranchFlag completes cmd's --branch with the branches in the VM of the
// project whose name is cmd's first argument. instance is where cmd's --instance
// is kept.
func ProjectBranchFlag(cmd *cobra.Command, instance *string) {
	register(cmd, "branch", func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) == 0 || !projectname.Valid(args[0]) {
			return nil, noFiles
		}
		if _, err := preflight.RunningInstance(cmd.Context(), lima.Client{}, *instance); err != nil {
			return nil, noFiles
		}
		return projectBranches(cmd.Context(), *instance, args[0]), noFiles
	})
}

func projectBranches(ctx context.Context, instance, project string) []cobra.Completion {
	branches, _ := lima.Client{}.ProjectBranches(ctx, instance, project)
	var names []cobra.Completion
	for _, b := range branches {
		if escape.Line(b) == b {
			names = append(names, b)
		}
	}
	return names
}

// ProjectArg completes a command's first argument with the names of the projects
// in an instance. instance is where the command's --instance is kept, and others
// says how to complete the arguments after it.
func ProjectArg(instance *string, others cobra.ShellCompDirective) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, others
		}
		client := lima.Client{}
		if _, err := preflight.RunningInstance(cmd.Context(), client, *instance); err != nil {
			return nil, noFiles
		}
		projects, _ := client.Projects(cmd.Context(), *instance)
		var names []cobra.Completion
		for _, p := range projects {
			names = append(names, p.Name)
		}
		return names, noFiles
	}
}

// PortArg completes a command's only argument with the forwarded ports of an
// instance. instance is where the command's --instance is kept.
func PortArg(instance *string) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		client := lima.Client{}
		if len(args) > 0 {
			return nil, noFiles
		}
		inst, err := preflight.Instance(cmd.Context(), client, *instance)
		if err != nil {
			return nil, noFiles
		}
		ports, _ := client.Ports(cmd.Context(), inst)
		var names []cobra.Completion
		for _, p := range ports {
			names = append(names, cobra.CompletionWithDesc(strconv.Itoa(p.Guest), "from "+p.HostAddr()))
		}
		return names, noFiles
	}
}

// PresetArg completes a command's only argument with the names of the presets. It
// is a cobra.CompletionFunc.
func PresetArg(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, noFiles
	}
	return presets(), noFiles
}

// PresetFlag completes cmd's --preset with the names of the presets.
func PresetFlag(cmd *cobra.Command) {
	register(cmd, "preset", func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return presets(), noFiles
	})
}

func presets() []cobra.Completion {
	store, err := preset.Open()
	if err != nil {
		return nil
	}
	names, _ := store.Names()
	return names
}

func register(cmd *cobra.Command, flag string, f cobra.CompletionFunc) {
	if err := cmd.RegisterFlagCompletionFunc(flag, f); err != nil {
		panic(err) // cmd has no such flag, which is a mistake in its code
	}
}
