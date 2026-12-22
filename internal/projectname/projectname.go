// Package projectname holds the rules for naming projects.
package projectname

import (
	"regexp"
	"strings"
)

// Names follow GitHub's rules for repositories, so that a project can have the
// name of its repository. They need not be valid in git refs: package transfer
// encodes them there.
const maxLen = 100

// Rule tells the user what [Valid] accepts.
const Rule = `use up to 100 letters, digits, ".", "-" and "_", not ending in ".git"`

// repoSuffix cannot end a name. "~/projects/.git" would even make all projects
// part of one repository.
const repoSuffix = ".git"

var pattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

var notAllowed = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func hasRepoSuffix(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), repoSuffix)
}

// Valid reports whether name can be a project's name.
func Valid(name string) bool {
	return len(name) <= maxLen && pattern.MatchString(name) &&
		name != "." && name != ".." && !hasRepoSuffix(name)
}

// FromFolder returns the name for a project in a folder called folder: the same
// one if it is valid, or else what GitHub would make of it. ok is false if
// nothing in it can be used.
func FromFolder(folder string) (name string, ok bool) {
	name = notAllowed.ReplaceAllString(folder, "-")
	name = name[:min(maxLen, len(name))]
	for hasRepoSuffix(name) {
		name = name[:len(name)-len(repoSuffix)]
	}
	return name, Valid(name) && strings.Trim(name, "-") != ""
}
