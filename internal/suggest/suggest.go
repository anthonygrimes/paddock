// Package suggest builds the paddock commands that errors and hints tell the
// user to run.
package suggest

import (
	"regexp"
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

// Project returns the "paddock project" command that applies verb in an
// instance. It leaves out the default instance, and quotes args if needed.
func Project(verb, instance string, args ...string) string {
	words := []string{"paddock project", verb}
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
	if strings.HasPrefix(name, "-") {
		return Project("remove", instance, flags...) + " -- " + name
	}
	return Project("remove", instance, append([]string{name}, flags...)...)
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
