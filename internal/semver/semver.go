// Package semver compares the versions of the programs that paddock runs.
package semver

import (
	"regexp"
	"slices"
	"strconv"
)

var pattern = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.(\d+))?`)

// AtLeast reports whether version is minimum or later. Anything after the
// numbers, such as "-rc.1", is ignored. ok is false if either is not a version.
func AtLeast(version, minimum string) (result, ok bool) {
	v, m := parse(version), parse(minimum)
	if v == nil || m == nil {
		return false, false
	}
	return slices.Compare(v, m) >= 0, true
}

// parse returns the major, minor and patch numbers, or nil.
func parse(s string) []int {
	match := pattern.FindStringSubmatch(s)
	if match == nil {
		return nil
	}
	numbers := make([]int, 3)
	for i, digits := range match[1:] {
		if digits == "" {
			continue // no patch number
		}
		n, err := strconv.Atoi(digits)
		if err != nil {
			return nil
		}
		numbers[i] = n
	}
	return numbers
}
