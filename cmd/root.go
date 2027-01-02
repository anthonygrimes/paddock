// Package cmd builds and runs paddock's command line.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"

	"github.com/anthonygrimes/paddock/internal/buildinfo"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/doctor"
	"github.com/anthonygrimes/paddock/internal/cli/instance"
	"github.com/anthonygrimes/paddock/internal/cli/port"
	"github.com/anthonygrimes/paddock/internal/cli/preset"
	"github.com/anthonygrimes/paddock/internal/cli/project"
	"github.com/anthonygrimes/paddock/internal/cli/version"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

// docsURL is where help points for more.
const docsURL = "https://anthonygrimes.github.io/paddock/"

// interrupted is the cancellation cause when paddock receives a signal.
type interrupted struct{ sig os.Signal }

func (i interrupted) Error() string {
	if i.sig == syscall.SIGTERM {
		return "terminated"
	}
	return "interrupted"
}

func (i interrupted) exitCode() int {
	if i.sig == syscall.SIGTERM {
		return clierr.ExitTerminated
	}
	return clierr.ExitInterrupted
}

// Execute runs paddock with the process's arguments and returns its exit code.
func Execute() int {
	return execute(newRootCommand(), os.Args[1:], os.Stderr)
}

// execute runs root with args, prints any error to stderr and returns the exit
// code.
func execute(root *cobra.Command, args []string, stderr io.Writer) (code int) {
	term.SetNoColor(wantsFlag(args, "--no-color"))
	printError := clierr.Print
	if wantsFlag(args, "--json") {
		printError = clierr.PrintJSON
	}

	// Ask for a crash to be reported, then exit: never carry on after a panic.
	defer func() {
		if r := recover(); r != nil {
			err := clierr.Unexpected(fmt.Errorf("panic: %v\n\n%s", r, debug.Stack()), "paddock crashed")
			printError(stderr, err)
			code = clierr.ExitCode(err)
		}
	}()

	ctx, stop := withSignals(context.Background())
	defer stop()

	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return clierr.ExitOK
	}
	if cause, ok := context.Cause(ctx).(interrupted); ok {
		err = interruptedError(cause, err)
	}
	printError(stderr, err)
	return clierr.ExitCode(err)
}

// withSignals returns a context that the first SIGINT or SIGTERM cancels, with
// an interrupted as the cause, so that commands can clean up. A second signal
// kills paddock. The caller must call stop.
func withSignals(parent context.Context) (ctx context.Context, stop func()) {
	ctx, cancel := context.WithCancelCause(parent)
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case sig := <-sigs:
			signal.Stop(sigs)
			cancel(interrupted{sig})
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		signal.Stop(sigs)
		cancel(nil)
	}
}

// interruptedError returns the error to print when cause stopped a command that
// then returned err. Commands may join the cause with what went wrong while
// cleaning up; any other error is only a side effect of the interruption.
func interruptedError(cause interrupted, err error) error {
	e := &clierr.Error{Code: cause.exitCode(), Msg: cause.Error()}
	if errors.Is(err, cause) && err.Error() != cause.Error() {
		e.Err = err
	}
	return e
}

// wantsFlag reports whether args set the boolean flag name, such as "--json", so
// that errors are printed as it asks too. It reads them itself because cobra
// stops parsing at the first mistake, which may come before the flag.
func wantsFlag(args []string, name string) bool {
	var want bool
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == name {
			want = true
		} else if value, ok := strings.CutPrefix(arg, name+"="); ok {
			// An invalid value is a usage error from someone who wants the flag.
			on, err := strconv.ParseBool(value)
			want = on || err != nil
		}
	}
	return want
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "paddock",
		Short: "Run projects in Lima VMs, away from the host",
		Long: `Paddock runs projects in Lima VMs, away from the host. Each VM is an instance.
Commands use the one named "paddock" unless you name another.`,
		Example: `  # Check that this machine can run paddock
  paddock doctor

  # Choose what to install in the default instance, boot it and open a shell in it
  paddock instance create
  paddock instance start
  paddock instance connect

  # Add the current git repository to it
  paddock project add

  # Create another instance, named "dev"
  paddock instance create dev

  # Read the default instance's status from a script
  paddock instance status --json | jq -r .instance.status`,
		Args: argcheck.Subcommand,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		Version:                    buildinfo.Version(),
		SilenceErrors:              true,
		SilenceUsage:               true,
		SuggestionsMinimumDistance: 2,
	}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		// In "paddock statsu --json" the mistake is the command, not the flag.
		if cmd.HasSubCommands() {
			if err := argcheck.Subcommand(cmd, cmd.Flags().Args()); err != nil {
				return err
			}
		}
		return clierr.Usage(nil, cmd.CommandPath()+" --help", "%s", err)
	})
	// Declared here because cobra would give it the shorthand -v, which users
	// expect to mean --verbose.
	root.Flags().Bool("version", false, "print paddock's version")
	// Every command inherits this. execute reads it from the arguments itself.
	root.PersistentFlags().Bool("no-color", false, "do not use color")
	root.SetVersionTemplate(version.Line() + "\n")

	// Every command inherits this.
	root.SetUsageTemplate(root.UsageTemplate() + "\nDocumentation: " + docsURL + "\n")

	root.SetHelpCommand(newHelpCommand())
	root.AddCommand(doctor.New(), instance.New(), port.New(), preset.New(), project.New(), version.New())
	configureCompletion(root)
	return root
}

// configureCompletion adds cobra's completion command, and makes mistakes in its
// arguments usage errors: cobra ignores or misreports them.
func configureCompletion(root *cobra.Command) {
	root.InitDefaultCompletionCmd()
	cmd, _, err := root.Find([]string{"completion"})
	if err != nil {
		panic(err) // cobra did not add it
	}
	cmd.Args = argcheck.Subcommand
	cmd.RunE = func(cmd *cobra.Command, args []string) error { return cmd.Help() }
	cmd.SuggestionsMinimumDistance = 2
	for _, shell := range cmd.Commands() {
		shell.Args = argcheck.None
	}
}

// newHelpCommand replaces cobra's help command, which exits 0 when asked about
// an unknown command.
func newHelpCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Example: `  # Show help for a command
  paddock help instance create`,
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
			target, rest, err := cmd.Root().Find(args)
			if err != nil || len(rest) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			var names []cobra.Completion
			for _, sub := range target.Commands() {
				if sub.IsAvailableCommand() && strings.HasPrefix(sub.Name(), toComplete) {
					names = append(names, cobra.CompletionWithDesc(sub.Name(), sub.Short))
				}
			}
			return names, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			target, rest, err := cmd.Root().Find(args)
			if err != nil {
				return clierr.Usage(nil, "paddock --help", "%s", err)
			}
			if err := argcheck.Subcommand(target, rest); err != nil {
				return err
			}
			target.InitDefaultHelpFlag() // so that help lists --help
			return target.Help()
		},
	}
}
