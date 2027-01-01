package lima

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/projectname"
)

// The scripts run in the VM, so nothing they print is trusted. They answer with a
// line that starts with answerPrefix, whose fields are checked one by one; other
// text is escaped before it is shown. Values reach them only as arguments.
var (
	//go:embed scripts/state.sh
	stateScript string
	//go:embed scripts/add.sh
	addScript string
	//go:embed scripts/undo.sh
	undoScript string
	//go:embed scripts/push.sh
	pushScript string
	//go:embed scripts/list.sh
	listScript string
	//go:embed scripts/delete.sh
	deleteScript string
)

const answerPrefix = "paddock: "

var errNoAnswer = errors.New("the VM did not answer")

// none stands for a missing value in the scripts' arguments and answers.
const none = "-"

var (
	// ErrProjectExists means that there already is a project of that name.
	ErrProjectExists = errors.New("the project already exists")
	// ErrBranchMoved means that the bundle held another commit than expected.
	ErrBranchMoved = errors.New("the branch changed while it was being sent")
)

// ProjectPath returns where the project called name is in a VM, for people to
// read.
func ProjectPath(name string) string { return "~/projects/" + name }

// MakeProjectsDir makes the folder that holds the projects in the running
// instance called name, unless it is there already.
func (c Client) MakeProjectsDir(ctx context.Context, name string) error {
	_, _, err := c.guest(ctx, name, nil, `mkdir -p "$HOME/projects"`)
	return err
}

// ProjectState is what a VM says about a project.
type ProjectState struct {
	Git    bool // whether the VM has git
	Exists bool // whether there is anything at the project's path

	HasCommit bool // whether the project has the commit that was asked about

	// Unsaved work is what only the VM has. Known is false if the VM could not
	// tell, for example because the project's repository is damaged.
	UnsavedKnown   bool
	UnsavedCommits int
	UnsavedChanges int // files

	Tip    string // the tip of the branch that was asked about, or ""
	Host   string // the commit that the host last sent for it, or ""
	Merged bool   // whether Tip has Host in its history
	Ahead  int    // if so, how many commits Tip has that Host does not
}

// limitedBuffer keeps the first maxGuestOutput bytes written to it, so that a VM
// cannot use up the host's memory.
type limitedBuffer struct{ bytes.Buffer }

const maxGuestOutput = 1 << 20

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxGuestOutput - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// guestArgs are limactl's arguments for running script in an instance.
func guestArgs(name, script string, args ...string) []string {
	return append([]string{"shell", "--workdir=/", vmName(name), "sh", "-c", script, "paddock"}, args...)
}

// guest runs script in the instance called name. It returns what the script
// printed to stdout as it is, and to stderr with its control characters escaped.
func (c Client) guest(ctx context.Context, name string, stdin io.Reader, script string, args ...string) (stdout, stderr string, err error) {
	var out, errOut limitedBuffer
	err = c.run(ctx, stdin, &out, &errOut, guestArgs(name, script, args...)...)
	stderr = strings.TrimSpace(escape.Text(errOut.String()))
	if err != nil {
		return "", "", &CommandError{Output: stderr, Err: err}
	}
	return out.String(), stderr, nil
}

// answer returns the fields of the last answer in stdout. A VM's shell profile
// may have printed something before it.
func answer(stdout string) ([]string, error) {
	i := strings.LastIndex("\n"+stdout, "\n"+answerPrefix)
	if i < 0 {
		return nil, errNoAnswer
	}
	line, _, _ := strings.Cut(stdout[i:], "\n")
	return strings.Fields(strings.TrimPrefix(line, answerPrefix)), nil
}

// orNone returns s as an argument for a script.
func orNone(s string) string {
	if s == "" {
		return none
	}
	return s
}

// parseCount parses a number that a script counted.
func parseCount(s string) (int, error) {
	n, err := strconv.ParseUint(s, 10, 31)
	return int(n), err
}

func errAnswer(fields []string) error {
	return fmt.Errorf("the VM gave an answer that paddock does not understand: %q", fields)
}

// ProjectState describes the project called project in the running instance
// called name. commit and branch are what to look for in it; both may be "".
func (c Client) ProjectState(ctx context.Context, name, project, commit, branch string) (ProjectState, error) {
	stdout, _, err := c.guest(ctx, name, nil, stateScript, project, orNone(commit), orNone(branch))
	if err != nil {
		return ProjectState{}, err
	}
	fields, err := answer(stdout)
	if err != nil {
		return ProjectState{}, err
	}
	return parseState(fields)
}

func parseState(fields []string) (ProjectState, error) {
	if len(fields) == 2 && fields[0] == "absent" {
		return ProjectState{Git: fields[1] == "1"}, nil
	}
	if len(fields) != 9 || fields[0] != "present" {
		return ProjectState{}, errAnswer(fields)
	}
	s := ProjectState{Exists: true, Git: fields[1] == "1", HasCommit: fields[2] == "1", Merged: fields[7] == "1"}

	var err error
	if s.Ahead, err = parseCount(fields[8]); err != nil {
		return ProjectState{}, errAnswer(fields)
	}
	if fields[3] != none && fields[4] != none {
		commits, err1 := parseCount(fields[3])
		changes, err2 := parseCount(fields[4])
		if err1 != nil || err2 != nil {
			return ProjectState{}, errAnswer(fields)
		}
		s.UnsavedKnown, s.UnsavedCommits, s.UnsavedChanges = true, commits, changes
	}
	for i, commit := range []*string{&s.Tip, &s.Host} {
		field := fields[5+i]
		if field == none {
			continue
		}
		if !git.IsHash(field) {
			return ProjectState{}, errAnswer(fields)
		}
		*commit = field
	}
	return s, nil
}

// NewAddID returns an identifier for one call of [Client.AddProject].
func NewAddID() string { return strings.ToLower(rand.Text()) }

// AddProject makes the project called project in the running instance called
// name from a bundle of branch, whose tip must be commit. The error may be
// [ErrProjectExists] or [ErrBranchMoved]. If ctx is cancelled the VM may still
// finish, so call [Client.UndoAddProject] with the same id.
func (c Client) AddProject(ctx context.Context, name, project, id, branch, commit string, bundle io.Reader) error {
	stdout, _, err := c.guest(ctx, name, bundle, addScript, project, id, branch, commit)
	if err != nil {
		return err
	}
	fields, err := answer(stdout)
	if err != nil {
		return err
	}
	switch strings.Join(fields, " ") {
	case "added":
		return nil
	case "exists":
		return ErrProjectExists
	case "moved":
		return ErrBranchMoved
	}
	return errAnswer(fields)
}

// UndoAddProject removes what the call of [Client.AddProject] with the same id
// made. It leaves any other project alone.
func (c Client) UndoAddProject(ctx context.Context, name, project, id string) error {
	_, _, err := c.guest(ctx, name, nil, undoScript, project, id)
	return err
}

// PushOutcome is what [Client.PushProject] did to the branch in the VM.
type PushOutcome string

// The outcomes of [Client.PushProject]. The commits are in the VM after all of
// them, as host/<branch>.
const (
	PushDone     PushOutcome = "pushed"     // the branch moved forward
	PushUpToDate PushOutcome = "up_to_date" // the branch already had the commits
	PushDiverged PushOutcome = "diverged"   // the branch has commits of its own, so was left alone
	PushBlocked  PushOutcome = "blocked"    // git refused, to keep uncommitted changes
)

// PushProject updates branch of the project called project in the running
// instance called name from a bundle of it, whose tip must be commit. detail is
// what git said, if it is worth showing. The error may be [ErrBranchMoved].
func (c Client) PushProject(ctx context.Context, name, project, branch, commit string, bundle io.Reader) (outcome PushOutcome, detail string, err error) {
	stdout, stderr, err := c.guest(ctx, name, bundle, pushScript, project, branch, commit)
	if err != nil {
		return "", "", err
	}
	fields, err := answer(stdout)
	if err != nil {
		return "", "", err
	}
	outcome = PushOutcome(strings.Join(fields, " "))
	switch outcome {
	case PushDone, PushUpToDate, PushDiverged:
		return outcome, "", nil
	case PushBlocked:
		return outcome, stderr, nil
	case "moved":
		return "", "", ErrBranchMoved
	}
	return "", "", errAnswer(fields)
}

// DeleteProject deletes the project called project, with everything in it, from
// the running instance called name.
func (c Client) DeleteProject(ctx context.Context, name, project string) error {
	_, _, err := c.guest(ctx, name, nil, deleteScript, project)
	return err
}

// Project is a project in an instance.
type Project struct {
	Name string
	// Branch is the branch that is checked out, with its control characters
	// escaped. It is "" if there is none or the VM could not tell.
	Branch   string
	Detached bool // whether a commit is checked out instead of a branch
}

// Projects returns the projects in the running instance called name, sorted by
// name. It leaves out folders that paddock could not have made.
func (c Client) Projects(ctx context.Context, name string) ([]Project, error) {
	stdout, _, err := c.guest(ctx, name, nil, listScript)
	if err != nil {
		return nil, err
	}
	// Without the last line, the list may be cut short.
	if last, err := answer(stdout); err != nil {
		return nil, err
	} else if !slices.Equal(last, []string{"listed"}) {
		return nil, errAnswer(last)
	}
	var projects []Project
	for line := range strings.SplitSeq(stdout, "\n") {
		line, ok := strings.CutPrefix(line, answerPrefix)
		if !ok {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		project, head, _ := strings.Cut(rest, " ")
		if !projectname.Valid(project) {
			continue
		}
		p := Project{Name: project}
		switch kind {
		case "branch":
			branch, _ := strings.CutPrefix(head, "refs/heads/")
			p.Branch = escape.Line(branch)
		case "detached":
			p.Detached = true
		}
		projects = append(projects, p)
	}
	slices.SortFunc(projects, func(a, b Project) int { return strings.Compare(a.Name, b.Name) })
	return projects, nil
}
