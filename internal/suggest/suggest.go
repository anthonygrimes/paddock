// Package suggest builds the paddock commands that errors and hints tell the
// user to run.
package suggest

import (
	"regexp"
	"slices"
	"strings"

	"github.com/anthonygrimes/paddock/internal/instancename"
)

// Instance returns the "paddock instance" command that applies verb to the
// instance called name. It leaves out the default name.
func Instance(verb, name string, flags ...string) string {
	words := []string{"paddock instance", verb}
	if name != instancename.Default {
		words = append(words, name)
	}
	return strings.Join(append(words, flags...), " ")
}

// Preset returns the "paddock preset" command that applies verb to the preset
// called name.
func Preset(verb, name string, flags ...string) string {
	return strings.Join(append([]string{"paddock preset", verb, name}, flags...), " ")
}

// Project returns the "paddock project" command that applies verb in an
// instance. It leaves out the default instance, and quotes args if needed.
func Project(verb, instance string, args ...string) string {
	return inInstance("project", verb, instance, args)
}

// Port returns the "paddock port" command that applies verb in an instance. It
// leaves out the default instance, and quotes args if needed.
func Port(verb, instance string, args ...string) string {
	return inInstance("port", verb, instance, args)
}

func inInstance(noun, verb, instance string, args []string) string {
	words := []string{"paddock " + noun, verb}
	for _, arg := range args {
		words = append(words, Quote(arg))
	}
	if instance != instancename.Default {
		words = append(words, "--instance", instance)
	}
	return strings.Join(words, " ")
}

// RemoveProject returns the command that removes the project called name.
func RemoveProject(instance, name string, flags ...string) string {
	return named("remove", instance, []string{name}, flags)
}

// ImportProject returns the command that imports the project called name to path,
// or to the default place if that is "".
func ImportProject(instance, name, path string, flags ...string) string {
	args := []string{name}
	if path != "" {
		args = append(args, path)
	}
	return named("import", instance, args, flags)
}

// named returns a command whose arguments, of which the first is a project's
// name, may look like flags.
func named(verb, instance string, args, flags []string) string {
	if !slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "-") }) {
		return Project(verb, instance, append(args, flags...)...)
	}
	s := Project(verb, instance, flags...) + " --"
	for _, arg := range args {
		s += " " + Quote(arg)
	}
	return s
}

// PathArgs returns path as arguments for [Project]: none if it is the current
// directory.
func PathArgs(path string) []string {
	if path == "." {
		return nil
	}
	if strings.HasPrefix(path, "-") {
		path = "./" + path // or it would look like a flag
	}
	return []string{path}
}

// plain matches words that a shell takes as they are, and placeholders such as
// <name>, which are for the user to replace.
var plain = regexp.MustCompile(`^([A-Za-z0-9_./:@%+=,-]+|<[a-z]+>)$`)

// Quote returns s as one word of a shell command.
func Quote(s string) string {
	if plain.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
