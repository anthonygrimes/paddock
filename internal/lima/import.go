package lima

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/git"
)

//go:embed scripts/import.sh
var importScript string

// ImportRef is the ref in the bundle that [Client.ImportProject] writes.
const ImportRef = "refs/heads/import"

var (
	// ErrNoGit means that the VM does not have git.
	ErrNoGit = errors.New("the VM does not have git")
	// ErrNoProject means that there is no project of that name.
	ErrNoProject = errors.New("no such project")
	// ErrNoFiles means that a project has no files, or only ignored ones.
	ErrNoFiles = errors.New("no files")
	// ErrUnreadable means that git in the VM could not read a project's files.
	ErrUnreadable = errors.New("git could not read the files")
)

// Imported is a VM's answer to [Client.ImportProject]. All of it is only what the
// VM says.
type Imported struct {
	Branch string // the branch that the files are from, or ""; not escaped
	Head   string // the last commit there, which is not in the bundle, or ""
	Format string // the bundle's object format: "sha1" or "sha256"
}

// ImportProject writes a bundle to w of the files of a project in the running
// instance called name, as one commit without history called [ImportRef]. They are
// those in the last commit of branch, or if that is "" the files as they are now,
// apart from ignored ones. It changes nothing in the project. The error may be
// [ErrNoGit], [ErrNoProject], [ErrNoBranch], [ErrNoFiles], [ErrTooLarge] or wrap
// [ErrUnreadable].
func (c Client) ImportProject(ctx context.Context, name, project, branch string, w io.Writer) (Imported, error) {
	f, stderr, err := c.guestBundle(ctx, name, w, importScript, project, orNone(branch))
	if err != nil {
		return Imported{}, err
	}
	if len(f) == 4 && f[0] == "bundle" && (f[2] == none || git.IsHash(f[2])) && (f[3] == "sha1" || f[3] == "sha256") {
		answer := Imported{Branch: f[1], Head: f[2], Format: f[3]}
		if answer.Branch == none {
			answer.Branch = ""
		}
		if answer.Head == none {
			answer.Head = ""
		}
		return answer, nil
	}
	if len(f) == 1 {
		switch f[0] {
		case "no_git":
			return Imported{}, ErrNoGit
		case "absent":
			return Imported{}, ErrNoProject
		case "missing":
			return Imported{}, ErrNoBranch
		case "empty":
			return Imported{}, ErrNoFiles
		case "unreadable":
			return Imported{}, fmt.Errorf("%w\n%s", ErrUnreadable, stderr)
		}
	}
	return Imported{}, errAnswer(f)
}
