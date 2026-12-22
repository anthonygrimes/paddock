package project

import (
	"context"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/quarantine"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/spf13/cobra"
)

type pullOptions struct {
	branch   string // the branch in the VM, or "" for the one checked out there
	commit   string
	instance string
	preview  bool
	json     bool
}

type pullResult struct {
	Outcome string            `json:"outcome"` // "accepted" or "up_to_date"
	Preview bool              `json:"preview"` // whether nothing was changed
	Project output.Project    `json:"project"`
	Branch  string            `json:"branch"` // the branch in the host's repository
	Before  string            `json:"before,omitempty"`
	Commits int               `json:"commits"`
	Flagged []review.JSONFile `json:"flagged"`
	Next    string            `json:"next"` // the command to run next
}

func newPullCommand(client lima.Client) *cobra.Command {
	var opts pullOptions
	cmd := &cobra.Command{
		Use:   "pull [path]",
		Short: "Pull a project's accepted changes down to your local machine",
		Long: `Pull the changes that you accept on a project's branch in an instance down to
your local machine, after reviewing them with "paddock project review". They
become the branch paddock/<branch> in the git repository on the host, unchanged,
for you to merge. The path is that of the repository; without one, that is the
repository that holds the current directory.

Naming the commit that you reviewed with --commit is what accepts the changes;
there is no separate step. Unlike "git pull", pull does not merge them into your
current branch.

pull changes no files and runs no hooks. If paddock/<branch> exists it is moved
forward, unless that would lose commits or it is checked out.

--commit is the full hash that review printed. If the branch in the VM has moved
since, pull changes nothing and fails with exit code 5: review it again.

pull warns about files that can run code on the host, but pulls them.

--preview makes every check and prints what would change, but changes nothing.

With --json, the outcome is printed to stdout as one JSON object, and errors
are printed to stderr as JSON.`,
		Example: `  # Pull what you reviewed; review prints this command with the hash filled in
  paddock project pull --branch ai/login --commit <hash>

  # See what would change, without changing it
  paddock project pull --commit <hash> --preview

  # Review and pull from a script, unless a file can run by itself
  paddock project review --json >review.json
  jq -e 'all(.files[]; .level != "by_itself")' review.json &&
    paddock project pull --commit "$(jq -r .project.commit review.json)"`,
		Args: argcheck.Path,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if err := argcheck.BranchFlag(cmd, "use the one checked out in the instance"); err != nil {
				return err
			}
			path := argcheck.PathFrom(args)
			if err := checkCommit(opts, path); err != nil {
				return err
			}
			return runPull(cmd.Context(), client, path, opts, cmd.OutOrStdout(), output.Progress(cmd.ErrOrStderr(), opts.json))
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.commit, "commit", "", "the full `hash` of the commit that you reviewed (required)")
	f.StringVar(&opts.branch, "branch", "", "the `branch` in the instance (default: the one checked out there)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVarP(&opts.preview, "preview", "n", false, "print what would change, without changing it")
	f.BoolVar(&opts.json, "json", false, "print the outcome as JSON")
	complete.InstanceBranchFlag(cmd, &opts.instance)
	complete.InstanceFlag(cmd)
	return cmd
}

func checkCommit(opts pullOptions, path string) error {
	if git.IsHash(opts.commit) {
		return nil
	}
	args := suggest.PathArgs(path)
	if opts.branch != "" {
		args = append(args, "--branch", opts.branch)
	}
	run := suggest.Project("review", opts.instance, args...)
	if opts.commit == "" {
		return clierr.Usage(nil, run, "name the commit that you reviewed with --commit; review prints it")
	}
	return clierr.Usage(nil, run, "%q is not the full hash of a commit; review prints it", opts.commit)
}

func runPull(ctx context.Context, client lima.Client, path string, opts pullOptions, stdout, stderr io.Writer) (err error) {
	work, err := quarantine.Open(ctx, client, quarantine.Options{
		Verb: "pull", Instance: opts.instance, Path: path, Branch: opts.branch, Progress: stderr,
	})
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := work.Close(); err == nil {
			err = closeErr
		}
	}()
	if work.Tip != opts.commit {
		return clierr.Conflict(nil, work.ReviewCommand(), "branch %q in instance %q is at %s, not at the commit you reviewed, %s; nothing was accepted, so review it again",
			work.Branch, opts.instance, git.Short(work.Tip), git.Short(opts.commit))
	}
	files, err := work.Files(ctx)
	if err != nil {
		return err
	}
	acceptance, err := work.Accept(ctx, opts.preview)
	if err != nil {
		return err
	}
	if opts.json {
		res := pullResult{
			Outcome: acceptance.Outcome,
			Preview: opts.preview,
			Project: work.Output(),
			Branch:  work.Target(),
			Before:  acceptance.Before,
			Commits: work.Commits,
			Flagged: []review.JSONFile{},
			Next:    work.MergeCommand(files),
		}
		for _, f := range review.Flagged(files) {
			res.Flagged = append(res.Flagged, review.NewJSONFile(f))
		}
		return output.WriteJSON(stdout, res)
	}
	if flagged := review.Flagged(files); len(flagged) > 0 {
		style.Warning(stderr, "look closely at %s before you merge:", output.Count(len(flagged), "file"))
		if err := review.WriteList(stderr, flagged, -1); err != nil {
			return err
		}
	}
	return printAcceptance(stdout, stderr, work, acceptance, files, opts.preview, term.IsTerminal(stderr))
}

// printAcceptance says what accepting work did, or would do if preview is set. If
// hint is set, it also suggests the command that merges the work.
func printAcceptance(stdout, stderr io.Writer, work *quarantine.Work, a quarantine.Acceptance, files []review.File, preview, hint bool) error {
	target, tip := work.Target(), git.Short(work.Tip)
	commits := ""
	if work.Commits > 0 {
		commits = fmt.Sprintf(" (%s)", output.Count(work.Commits, "commit"))
	}
	var err error
	switch {
	case a.Outcome == quarantine.UpToDate:
		_, err = fmt.Fprintf(stdout, "Project %q is already up to date: this repository has %s at %s\n", work.Project, work.Branch, tip)
		return err
	case preview && a.Before == "":
		_, err = fmt.Fprintf(stdout, "+ %s: %s%s\n", target, tip, commits)
		return err
	case preview:
		_, err = fmt.Fprintf(stdout, "~ %s: %s -> %s%s\n", target, git.Short(a.Before), tip, commits)
		return err
	}
	if _, err = fmt.Fprintf(stdout, "Accepted %s as %s at %s%s\n", work.Branch, target, tip, commits); err != nil {
		return err
	}
	if review.HasHook(files) {
		style.Warning(stderr, "the work changes git hooks; once it is merged, later git commands may run them")
	}
	if hint {
		style.Hint(stderr, "merge it with: %s", work.MergeCommand(files))
	}
	return nil
}
