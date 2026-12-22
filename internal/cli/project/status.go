package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/transfer"
	"github.com/spf13/cobra"
)

// How many commits are listed of each branch: more if there is only one.
const (
	maxStatusCommits    = 5
	maxStatusCommitsOne = 20
)

type statusOptions struct {
	branch   string // the only branch to describe, or "" for all
	instance string
	json     bool
}

type statusResult struct {
	Project     output.Project `json:"project"`
	Uncommitted int            `json:"uncommitted_files"`
	Branches    []statusBranch `json:"branches"` // never null
}

type statusBranch struct {
	Name       string `json:"name"`
	Commit     string `json:"commit"`
	CheckedOut bool   `json:"checked_out"`
	// Accepted is whether the host accepted the branch as it is now.
	Accepted bool `json:"accepted"`
	// ToReview counts the commits that the host did not send or accept, and
	// Commits are the first of them.
	ToReview int            `json:"to_review"`
	Commits  []statusCommit `json:"commits"` // never null
	// ToPush counts the commits of the host's branch of that name that were not
	// sent.
	ToPush int `json:"to_push"`
}

type statusCommit struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
}

func newStatusCommand(client lima.Client) *cobra.Command {
	var opts statusOptions
	cmd := &cobra.Command{
		Use:   "status [path]",
		Short: "Summarize a project's commits in its instance",
		Long: `Summarize the commits on a project's branches in its instance, without copying
any of them to the host. The path is that of the project's git repository on the
host; without one, that is the repository that holds the current directory. The
instance must be running.

For every branch in the VM, status prints how many commits there are to review,
which the host neither sent nor accepted, and to push, which the host's branch of
the same name has and did not send. It lists the newest commits to review. With
--branch it describes only that branch, and lists more of them.

The commits are listed as the VM describes them. To see what they change, run
"paddock project review".

With --json, the summary is printed to stdout as one JSON object, and errors are
printed to stderr as JSON.`,
		Example: `  # Summarize all of the project's branches
  paddock project status

  # Summarize one branch
  paddock project status --branch ai/login

  # Print the names of the branches with commits to review
  paddock project status --json | jq -r '.branches[] | select(.to_review > 0).name'`,
		Args: argcheck.Path,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := argcheck.InstanceFlag(cmd, opts.instance); err != nil {
				return err
			}
			if err := argcheck.BranchFlag(cmd, "see all branches"); err != nil {
				return err
			}
			return runStatus(cmd.Context(), client, argcheck.PathFrom(args), opts, cmd.OutOrStdout())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.branch, "branch", "", "the only `branch` in the instance to describe (default: all)")
	f.StringVar(&opts.instance, "instance", instancename.Default, "the `name` of the instance that has the project")
	f.BoolVar(&opts.json, "json", false, "print the summary as JSON")
	complete.InstanceBranchFlag(cmd, &opts.instance)
	complete.InstanceFlag(cmd)
	return cmd
}

func runStatus(ctx context.Context, client lima.Client, path string, opts statusOptions, stdout io.Writer) error {
	repo, err := transfer.OpenRepo(ctx, "status", path)
	if err != nil {
		return err
	}
	limit := maxStatusCommits
	if opts.branch != "" {
		limit = maxStatusCommitsOne
		if _, _, err := repo.BranchCommit(ctx, opts.branch); errors.Is(err, git.ErrBranchName) {
			return clierr.Usage(nil, "", "%q is not a valid branch name", opts.branch)
		} else if err != nil {
			return clierr.Unexpected(err, "could not read the repository's branches")
		}
	}
	record, _, err := transfer.FindProject(ctx, client, repo, opts.instance, path, "")
	if err != nil {
		return err
	}
	status, err := client.ProjectStatus(ctx, opts.instance, record.Project, opts.branch, record.Known, limit)
	if err != nil {
		return clierr.Unexpected(err, "could not read the commits of project %q in instance %q", record.Project, opts.instance)
	}
	if opts.branch != "" && len(status.Branches) == 0 {
		return clierr.NotFound(nil, "", "project %q in instance %q has no commits on a branch named %q", record.Project, opts.instance, opts.branch)
	}

	res := statusResult{
		Project: output.Project{
			Name:     record.Project,
			Instance: opts.instance,
			Path:     lima.ProjectPath(record.Project),
			Branch:   escape.Line(status.Current),
		},
		Uncommitted: status.Changes,
		Branches:    []statusBranch{},
	}
	for _, b := range status.Branches {
		toPush, err := countToPush(ctx, repo, record, b)
		if err != nil {
			return clierr.Unexpected(err, "could not read the history of branch %q", b.Name)
		}
		out := statusBranch{
			Name:       escape.Line(b.Name),
			Commit:     b.Tip,
			CheckedOut: b.Name == status.Current,
			Accepted:   record.AcceptedAt(b.Name) == b.Tip,
			ToReview:   b.New,
			Commits:    []statusCommit{},
			ToPush:     toPush,
		}
		for _, c := range b.Commits {
			out.Commits = append(out.Commits, statusCommit{Commit: c.Hash, Subject: c.Subject})
		}
		res.Branches = append(res.Branches, out)
	}
	// The one that is checked out comes first.
	slices.SortStableFunc(res.Branches, func(a, b statusBranch) int {
		switch {
		case a.CheckedOut == b.CheckedOut:
			return 0
		case a.CheckedOut:
			return -1
		}
		return 1
	})
	if opts.json {
		return output.WriteJSON(stdout, res)
	}
	_, err = io.WriteString(stdout, statusText(res))
	return err
}

// countToPush counts the commits of the host's branch called as b that b lacks and
// that were not sent for it.
func countToPush(ctx context.Context, repo git.Repo, record transfer.Record, b lima.Branch) (int, error) {
	tip, ok, err := repo.BranchCommit(ctx, b.Name)
	if errors.Is(err, git.ErrBranchName) || err == nil && !ok {
		return 0, nil // the host has no such branch
	}
	if err != nil {
		return 0, err
	}
	var except []string
	if sent := record.SentAt(b.Name); sent != "" {
		except = append(except, sent)
	}
	if _, ok, err := repo.Commit(ctx, b.Tip); err != nil {
		return 0, err
	} else if ok {
		except = append(except, b.Tip)
	}
	if len(except) == 0 {
		except = record.Known
	}
	return repo.Count(ctx, tip, except)
}

func statusText(res statusResult) string {
	var b strings.Builder
	on := "no branch checked out"
	if res.Project.Branch != "" {
		on = "on " + res.Project.Branch
	}
	changes := "no uncommitted changes"
	if res.Uncommitted > 0 {
		changes = "uncommitted changes to " + output.Count(res.Uncommitted, "file")
	}
	fmt.Fprintf(&b, "%s in %s: %s, %s\n", res.Project.Name, res.Project.Instance, on, changes)

	for _, br := range res.Branches {
		var parts []string
		if br.ToReview > 0 {
			parts = append(parts, output.Count(br.ToReview, "commit")+" to review")
		}
		if br.ToPush > 0 {
			parts = append(parts, output.Count(br.ToPush, "commit")+" to push")
		}
		if br.Accepted {
			parts = append(parts, "accepted")
		}
		if len(parts) == 0 {
			parts = append(parts, "nothing new")
		}
		fmt.Fprintf(&b, "\n%s at %s: %s\n", br.Name, git.Short(br.Commit), strings.Join(parts, ", "))
		for _, c := range br.Commits {
			fmt.Fprintf(&b, "  %s %s\n", git.Short(c.Commit), c.Subject)
		}
		if more := br.ToReview - len(br.Commits); more > 0 {
			fmt.Fprintf(&b, "  ... and %d more\n", more)
		}
	}
	return b.String()
}
