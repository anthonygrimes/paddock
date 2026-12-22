package lima

import (
	"context"
	_ "embed"
	"strconv"
	"strings"

	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
)

//go:embed scripts/status.sh
var statusScript string

// ProjectStatus describes a project's branches. It is only what the VM says.
type ProjectStatus struct {
	Current  string // the branch that is checked out, or "" if none is; not escaped
	Changes  int    // files with uncommitted changes
	Branches []Branch
}

// Branch is a branch of a project in a VM.
type Branch struct {
	Name    string // not escaped
	Tip     string
	New     int         // how many commits it has that the host does not know
	Commits []NewCommit // the first of them, newest first
}

// NewCommit is a commit that the host does not know. Its subject is escaped, and
// cut off if it is very long.
type NewCommit struct{ Hash, Subject string }

// ProjectStatus describes the branches of the project called project in the
// running instance called name, or only branch unless that is "". It lists up to
// limit commits of each that are not in the history of the commits in known.
func (c Client) ProjectStatus(ctx context.Context, name, project, branch string, known []string, limit int) (ProjectStatus, error) {
	stdout, _, err := c.guest(ctx, name, nil, statusScript, append([]string{project, strconv.Itoa(limit), orNone(branch)}, known...)...)
	if err != nil {
		return ProjectStatus{}, err
	}
	return parseStatus(stdout)
}

func parseStatus(stdout string) (ProjectStatus, error) {
	// Without the last line, the answer may be cut short.
	last, err := answer(stdout)
	if err != nil {
		return ProjectStatus{}, err
	}
	if len(last) != 3 || last[0] != "end" {
		return ProjectStatus{}, errAnswer(last)
	}
	changes, err := parseCount(last[2])
	if err != nil {
		return ProjectStatus{}, errAnswer(last)
	}
	s := ProjectStatus{Changes: changes}
	if last[1] != none {
		s.Current = last[1]
	}
	for line := range strings.SplitSeq(stdout, "\n") {
		line, ok := strings.CutPrefix(line, answerPrefix)
		if !ok {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		switch kind {
		case "branch":
			f := strings.Fields(rest)
			if len(f) != 3 || !git.IsHash(f[1]) {
				return ProjectStatus{}, errAnswer(strings.Fields(line))
			}
			count, err := parseCount(f[2])
			if err != nil {
				return ProjectStatus{}, errAnswer(f)
			}
			s.Branches = append(s.Branches, Branch{Name: f[0], Tip: f[1], New: count})
		case "commit":
			hash, subject, _ := strings.Cut(rest, " ")
			if len(s.Branches) == 0 || !git.IsHash(hash) {
				return ProjectStatus{}, errAnswer(strings.Fields(line))
			}
			b := &s.Branches[len(s.Branches)-1]
			b.Commits = append(b.Commits, NewCommit{Hash: hash, Subject: escape.Line(subject)})
		}
	}
	return s, nil
}
