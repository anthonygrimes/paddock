// Package review works out what a change from a VM touches, which of its files
// deserve a closer look, and how to show it.
package review

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// File modes, as git writes them.
const (
	modeNone       = "000000"
	modeExecutable = "100755"
	modeSymlink    = "120000"
	modeSubmodule  = "160000"
)

// Change is a file that differs between two trees. Its paths are not escaped.
type Change struct {
	Status           string // git's letter for it, such as "M"
	Path             string
	OldPath          string // what it was called, if it was renamed
	OldMode, NewMode string
	OldHash, NewHash string
	Added, Deleted   int  // lines
	Binary           bool // whether git shows no lines, as it is binary or too large
}

// Paths returns the paths to give git to see the change.
func (c Change) Paths() []string {
	if c.OldPath != "" {
		return []string{c.OldPath, c.Path}
	}
	return []string{c.Path}
}

// deleted reports whether the file is gone.
func (c Change) deleted() bool { return c.NewMode == modeNone }

var errDiff = errors.New("could not understand git's list of changed files")

// parse reads what git.Repo.DiffFiles writes. It fails on anything it does not
// understand, as a file that it left out would not be reviewed.
func parse(r io.Reader) ([]Change, error) {
	br := bufio.NewReader(r)
	next := func() (string, error) {
		s, err := br.ReadString(0)
		if err == io.EOF && s != "" {
			return "", fmt.Errorf("%w: it ends in %q", errDiff, s)
		}
		return strings.TrimSuffix(s, "\x00"), err
	}
	// must is next where there has to be a field.
	must := func() (string, error) {
		s, err := next()
		if err == io.EOF {
			err = fmt.Errorf("%w: it ends too soon", errDiff)
		}
		return s, err
	}

	var changes []Change
	counted := 0 // the changes that --numstat has described
	for {
		field, err := next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if raw, ok := strings.CutPrefix(field, ":"); ok && counted == 0 {
			f := strings.Fields(raw)
			if len(f) != 5 || f[4] == "" {
				return nil, fmt.Errorf("%w: %q", errDiff, field)
			}
			c := Change{OldMode: f[0], NewMode: f[1], OldHash: f[2], NewHash: f[3], Status: f[4][:1]}
			if c.Status == "R" || c.Status == "C" {
				if c.OldPath, err = must(); err != nil {
					return nil, err
				}
			}
			if c.Path, err = must(); err != nil {
				return nil, err
			}
			changes = append(changes, c)
			continue
		}

		f := strings.SplitN(field, "\t", 3)
		if len(f) != 3 || counted == len(changes) {
			return nil, fmt.Errorf("%w: %q", errDiff, field)
		}
		c := &changes[counted]
		counted++
		old, path := "", f[2]
		if path == "" { // a rename
			if old, err = must(); err != nil {
				return nil, err
			}
			if path, err = must(); err != nil {
				return nil, err
			}
		}
		if path != c.Path || old != c.OldPath {
			return nil, fmt.Errorf("%w: %q is out of place", errDiff, path)
		}
		if f[0] == "-" && f[1] == "-" {
			c.Binary = true
			continue
		}
		var err1, err2 error
		c.Added, err1 = strconv.Atoi(f[0])
		c.Deleted, err2 = strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%w: %q", errDiff, field)
		}
	}
	if counted != len(changes) {
		return nil, fmt.Errorf("%w: it counts lines in %d files of %d", errDiff, counted, len(changes))
	}
	return changes, nil
}
