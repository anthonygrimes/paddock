package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/quarantine"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

type importOptions struct {
	branch   string // the branch whose last commit to import, or "" for the files as they are
	instance string
	yes      bool
	preview  bool
	json     bool
	noInput  bool
}

type importResult struct {
	Outcome string            `json:"outcome"` // "imported"
	Preview bool              `json:"preview"` // whether nothing was changed
	Project output.Project    `json:"project"`
	Path    string            `json:"path"`  // of the new repository on the host
	Files   int               `json:"files"` // how many were imported
	Flagged []review.JSONFile `json:"flagged"`
	// Linked is whether "paddock project reset" can connect the new repository to
	// the project in the instance.
	Linked bool   `json:"linked"`
	Next   string `json:"next"` // the command to run next
}

// importer is one run of the import command.
type importer struct {
	client lima.Client
	name   string // the project
	path   string // where to import it to, as the user gave it, or ""
	canAsk bool   // whether there is someone to confirm
	opts   importOptions
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func newImportCommand(client lima.Client, isTerminal func(stream any) bool) *cobra.Command {
	var opts importOptions
	cmd := &cobra.Command{
		Use:   "import <name> [path]",
		Short: "Copy a project that was started in an instance to the host",
		Long: `Copy the files of a project that was started in an instance to a new git
repository on the host. Without a path, that is a folder with the project's name in
the current directory. The path must not exist yet, unless it is an empty folder.
The instance must be running.

What is copied are the files as they are now, committed or not, but not those that
git ignores, unless they are tracked. With --branch, it is the files in that branch's last commit. The
project need not have commits, or be a git repository. Nothing in it is changed.

The git history is not copied. import runs "git init" but commits nothing: commit
the files yourself. The contents of submodules, and of repositories inside the
project, are not copied either. Files that a git filter such as Git LFS manages may
be copied as git stores them, such as LFS pointers.

Files from the VM can run code on the host, and import does not have you review
them first. It lists them, those that could run code first, then asks you to
confirm. That list is a guide: a file that is not flagged can do harm too. --yes
skips the question. With --json or --no-input, or when stdin or stderr is not a
terminal, import does not ask: it fails unless --yes is given.

To keep working on the project in the instance, commit the files on the host and
run "paddock project reset" there. That makes the instance's copy match your
commit, after which push, review and pull work as usual.

--preview lists what would be imported, but writes nothing.

With --json, the outcome is printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # See what will be imported, then confirm to copy it to ./my-app
  paddock project import my-app

  # Only see what would be imported
  paddock project import my-app --preview

  # Import what was committed to main to another folder, without being asked
  paddock project import my-app ~/code/app --branch main --yes

  # List the files that can run by themselves
  paddock project import my-app --preview --json |
    jq -r '.flagged[] | select(.level == "by_itself") | .path'`,
		Args: func(cmd *cobra.Command, args []string) error {
			help := cmd.CommandPath() + " --help"
			switch {
			case len(args) == 0:
				return clierr.Usage(nil, suggest.Project("list", instancename.Default), "name the project to import")
			case len(args) > 2:
				return clierr.Usage(nil, help, "%s takes a project name and at most one path, got %q", cmd.Name(), strings.Join(args, " "))
			case len(args) == 2 && args[1] == "":
				// It may be an unset variable in a script.
				return clierr.Usage(nil, help, "the path is empty; leave it out to use the project's name")
			}
			return argcheck.ProjectName(cmd, args[0])
		},
		ValidArgsFunction: complete.ProjectArg(&opts.instance, cobra.ShellCompDirectiveFilterDirs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if err := argcheck.BranchFlag(cmd, "import the files as they are now"); err != nil {
				return err
			}
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			i := importer{
				client: client,
				name:   args[0],
				canAsk: !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr),
				opts:   opts,
				stdin:  stdin,
				stdout: cmd.OutOrStdout(),
				stderr: output.Progress(stderr, opts.json),
			}
			if len(args) == 2 {
				i.path = args[1]
			}
			return i.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.branch, "branch", "", "the `branch` in the instance whose last commit to import (default: the files as they are now)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVarP(&opts.yes, "yes", "y", false, "import without asking")
	f.BoolVarP(&opts.preview, "preview", "n", false, "list what would be imported, without writing it")
	f.BoolVar(&opts.json, "json", false, "print the outcome as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if confirmation is needed")
	complete.ProjectBranchFlag(cmd, &opts.instance)
	complete.InstanceFlag(cmd)
	return cmd
}

func (i importer) run(ctx context.Context) (err error) {
	// Check every precondition before asking the instance for anything.
	path := i.path
	if path == "" {
		path = i.name
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return clierr.Runtime(err, "", "could not find the current directory")
	}
	if _, err := quarantine.CheckDestination(path); err != nil {
		return err
	}
	if err := preflight.Git(ctx, git.Client{}); err != nil {
		return err
	}
	if i.opts.branch != "" {
		if err := git.CheckBranchName(ctx, i.opts.branch); errors.Is(err, git.ErrBranchName) {
			return clierr.Usage(nil, "", "%q is not a valid branch name", i.opts.branch)
		} else if err != nil {
			return clierr.Unexpected(err, "could not check the name of a branch")
		}
	}
	if _, err := preflight.RunningInstance(ctx, i.client, i.opts.instance); err != nil {
		return err
	}

	output.Action(i.stderr, "Fetching the files of project %q from instance %q...", i.name, i.opts.instance)
	work, err := quarantine.OpenImport(ctx, i.client, i.opts.instance, i.name, i.opts.branch)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := work.Close(); err == nil {
			err = closeErr
		}
	}()

	res := i.result(work, path)
	i.warn(ctx, work, path)
	if i.opts.preview {
		if i.opts.json {
			return output.WriteJSON(i.stdout, res)
		}
		return i.writeList(i.stdout, lipgloss.NewStyle(), "+ ", work, path, res.Files)
	}
	if err := i.writeList(i.stderr, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow), "This will import ", work, path, res.Files); err != nil {
		return err
	}
	if !i.opts.yes {
		if err := i.confirm(ctx); err != nil {
			return err
		}
	}
	if err := work.Write(ctx, path); err != nil {
		return err
	}

	if i.opts.json {
		return output.WriteJSON(i.stdout, res)
	}
	if _, err := fmt.Fprintf(i.stdout, "Imported project %q from instance %q to %q: %s, not committed\n", i.name, i.opts.instance, path, output.Count(res.Files, "file")); err != nil {
		return err
	}
	output.Hint(i.stderr, "the git history was not copied; commit the files with: %s", res.Next)
	if res.Linked {
		output.Hint(i.stderr, "then, to keep working on it in the instance, run in the new repository: %s", suggest.Project("reset", i.opts.instance))
	} else {
		output.Hint(i.stderr, "the project has no commits in the instance; to keep working on it there, commit the files here, then replace it with: %s && %s",
			suggest.RemoveProject(i.opts.instance, i.name), suggest.Project("add", i.opts.instance, "--name", i.name))
	}
	return nil
}

func (i importer) result(work *quarantine.Import, path string) importResult {
	res := importResult{
		Outcome: "imported",
		Preview: i.opts.preview,
		Project: output.NewProject(i.opts.instance, i.name, work.Branch, ""),
		Path:    path,
		Flagged: []review.JSONFile{},
		Linked:  work.Linked(),
		Next:    "cd " + suggest.Quote(path) + " && git add --all && git commit",
	}
	for _, f := range work.Files {
		if !f.Submodule() {
			res.Files++
		}
	}
	for _, f := range review.Flagged(work.Files) {
		res.Flagged = append(res.Flagged, review.NewJSONFile(f))
	}
	return res
}

// warn points out what may not be as the user expects.
func (i importer) warn(ctx context.Context, work *quarantine.Import, path string) {
	if n := len(work.Files) - i.result(work, path).Files; n > 0 {
		output.Warning(i.stderr, "the contents of %s inside the project are not imported; their folders will be empty", output.Count(n, "git repo"))
	}
	// This is only advice, so say nothing if it cannot be found out.
	if outer, err := (git.Client{}).Open(ctx, filepath.Dir(path)); err == nil {
		output.Warning(i.stderr, "%q is inside another git repository, %q", path, outer.Root)
	}
}

func (i importer) writeList(w io.Writer, heading lipgloss.Style, start string, work *quarantine.Import, path string, files int) error {
	from := ""
	if work.Branch != "" {
		from = " " + work.Branch
	}
	line := fmt.Sprintf("%s%s%s to %q: %s", start, i.name, from, path, output.Count(files, "file"))
	if _, err := fmt.Fprintln(w, term.Paint(w, heading, line)); err != nil {
		return err
	}
	return review.WriteList(w, work.Files, maxReviewFiles)
}

func (i importer) confirm(ctx context.Context) error {
	flags := []string{"--yes"}
	if i.opts.branch != "" {
		flags = append(flags, "--branch", i.opts.branch)
	}
	refused := clierr.Usage(nil, suggest.ImportProject(i.opts.instance, i.name, i.path, flags...),
		"refusing to import project %q without confirmation: pass --yes", i.name)
	cancelled := clierr.Conflict(nil, "", "cancelled: project %q was not imported", i.name)
	return prompt.Require(i.canAsk, refused, cancelled, func() (bool, error) {
		return prompt.Confirm(ctx, i.stdin, i.stderr, "\nThese files have not been reviewed, and may run code on this machine. Import them?")
	})
}
