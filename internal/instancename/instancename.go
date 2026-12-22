// Package instancename holds the rules for naming paddock's instances.
package instancename

import (
	"regexp"
	"strings"
)

// Default is the instance that commands act on when none is named.
const Default = "paddock"

// Prefix starts the name of the Lima VM behind every instance but the default
// one. Users never type it.
const Prefix = Default + "-"

// MaxLen is short because Lima uses names in host names and socket paths, which
// have low limits.
const MaxLen = 30

// Capitals are not allowed because most Macs' file systems ignore case, so two
// names that differ only in case would share a directory.
var pattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Valid reports whether name can be an instance's name, as users type it.
func Valid(name string) bool {
	if len(name) > MaxLen || !pattern.MatchString(name) {
		return false
	}
	return !strings.HasPrefix(name, Prefix)
}
