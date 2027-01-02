// Package argcheck validates the arguments and flags that commands share.
package argcheck

import (
	"strconv"
	"strings"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/projectname"
	"github.com/spf13/cobra"
)

// None is a cobra.PositionalArgs that rejects any argument as a usage error.
func None(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return clierr.Usage(nil, cmd.CommandPath()+" --help", "%s takes no arguments, got %q", cmd.Name(), strings.Join(args, " "))
}

// Subcommand is a cobra.PositionalArgs for commands that only group others.
// Cobra passes them arguments only when no subcommand matches, so it rejects
// any argument as an unknown command and suggests the closest ones.
func Subcommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	var hint string
	if names := cmd.SuggestionsFor(args[0]); len(names) > 0 {
		hint = `; did you mean "` + strings.Join(names, `" or "`) + `"?`
	}
	return clierr.Usage(nil, cmd.CommandPath()+" --help", "unknown command %q for %q%s", args[0], cmd.CommandPath(), hint)
}

// Path is a cobra.PositionalArgs that accepts the path of a repository or
// nothing.
func Path(cmd *cobra.Command, args []string) error {
	help := cmd.CommandPath() + " --help"
	if len(args) > 1 {
		return clierr.Usage(nil, help, "%s takes at most one path, got %q", cmd.Name(), strings.Join(args, " "))
	}
	if len(args) == 1 && args[0] == "" {
		// Not the current directory: it may be an unset variable in a script.
		return clierr.Usage(nil, help, "the path is empty; leave it out to use the current directory")
	}
	return nil
}

// PathFrom returns the path given by args, which Path has accepted.
func PathFrom(args []string) string {
	if len(args) == 0 {
		return "."
	}
	return args[0]
}

// BranchFlag returns a usage error if cmd was given an empty --branch. otherwise
// says what leaving the flag out does, such as "use the current one".
func BranchFlag(cmd *cobra.Command, otherwise string) error {
	// It may be an unset variable in a script.
	if f := cmd.Flags().Lookup("branch"); f.Changed && f.Value.String() == "" {
		return clierr.Usage(nil, cmd.CommandPath()+" --help", "the branch name is empty; leave out --branch to %s", otherwise)
	}
	return nil
}

// Instance is a cobra.PositionalArgs that accepts one instance name or nothing.
func Instance(cmd *cobra.Command, args []string) error {
	switch len(args) {
	case 0:
		return nil
	case 1:
		return checkInstance(cmd, args[0], cmd.CommandPath()+" ")
	}
	return clierr.Usage(nil, cmd.CommandPath()+" --help", "%s takes at most one instance name, got %q", cmd.Name(), strings.Join(args, " "))
}

// InstanceFrom returns the instance named by args, which Instance has accepted.
func InstanceFrom(args []string) string {
	if len(args) == 0 {
		return instancename.Default
	}
	return args[0]
}

// InstanceFlag returns a usage error unless name, given to cmd as --instance, is
// a valid instance name.
func InstanceFlag(cmd *cobra.Command, name string) error {
	return checkInstance(cmd, name, cmd.CommandPath()+" --instance ")
}

// checkInstance returns a usage error unless name is valid. use is the command
// up to the name, to suggest with the right one.
func checkInstance(cmd *cobra.Command, name, use string) error {
	help := cmd.CommandPath() + " --help"
	if name == "" {
		// Not the default: it may be an unset variable in a script.
		return clierr.Usage(nil, help, "the instance name is empty; leave it out to use %q", instancename.Default)
	}
	if instancename.Valid(name) {
		return nil
	}
	if short, ok := strings.CutPrefix(name, instancename.Prefix); ok && instancename.Valid(short) {
		return clierr.Usage(nil, use+short, "instance names cannot start with %q, which paddock adds to the Lima VM's name itself; use %q", instancename.Prefix, short)
	}
	return clierr.Usage(nil, help, "invalid instance name %q: use up to %d lowercase letters and digits, with single hyphens between them", name, instancename.MaxLen)
}

// Port is a cobra.PositionalArgs that accepts exactly one port.
func Port(cmd *cobra.Command, args []string) error {
	help := cmd.CommandPath() + " --help"
	if len(args) == 0 {
		return clierr.Usage(nil, help, "%s needs a port of the instance, such as 3000", cmd.Name())
	}
	if len(args) > 1 {
		return clierr.Usage(nil, help, "%s takes one port, got %q", cmd.Name(), strings.Join(args, " "))
	}
	_, err := ParsePort(cmd, args[0])
	return err
}

// ParsePort returns the port that s, given to cmd, stands for, or a usage error.
func ParsePort(cmd *cobra.Command, s string) (int, error) {
	port, err := strconv.Atoi(s)
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != s {
		return 0, clierr.Usage(nil, cmd.CommandPath()+" --help", "invalid port %q: use a number from 1 to 65535", s)
	}
	return port, nil
}

// PresetName returns a usage error for cmd unless name can be a preset's name.
func PresetName(cmd *cobra.Command, name string) error {
	if preset.Valid(name) {
		return nil
	}
	return clierr.Usage(nil, cmd.CommandPath()+" --help", "invalid preset name %q: %s", name, preset.Rule)
}

// ProjectName returns a usage error for cmd unless name can be a project's name.
func ProjectName(cmd *cobra.Command, name string) error {
	if projectname.Valid(name) {
		return nil
	}
	return clierr.Usage(nil, cmd.CommandPath()+" --help", "invalid project name %q: %s", name, projectname.Rule)
}
