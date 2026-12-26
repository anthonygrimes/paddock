package transfer

import (
	"context"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/suggest"
)

// FindProject returns repo's record for an instance and the state of the project
// it is about, which it checks is the one that was sent from repo. branch is the
// branch that the state describes, or "" for none. path is how the user named the
// repository. The errors are user-facing. It is an error if the project was
// imported and not reset since: the VM then has none of the host's commits.
func FindProject(ctx context.Context, client lima.Client, repo git.Repo, instance, path, branch string) (Record, lima.ProjectState, error) {
	record, state, err := FindResettable(ctx, client, repo, instance, path, branch)
	if err == nil && record.Sent == "" {
		return Record{}, lima.ProjectState{}, clierr.Conflict(nil, suggest.Project("reset", instance, suggest.PathArgs(path)...),
			"this repository was imported from project %q in instance %q, which does not have its commits yet; commit the files here, then reset the project to them", record.Project, instance)
	}
	return record, state, err
}

// FindResettable is [FindProject], but also accepts a project that was imported.
func FindResettable(ctx context.Context, client lima.Client, repo git.Repo, instance, path, branch string) (Record, lima.ProjectState, error) {
	fail := func(err error) (Record, lima.ProjectState, error) { return Record{}, lima.ProjectState{}, err }
	if _, err := preflight.RunningInstance(ctx, client, instance); err != nil {
		return fail(err)
	}
	add := suggest.Project("add", instance, suggest.PathArgs(path)...)
	record, ok, err := ReadRecord(ctx, repo, instance)
	if err != nil {
		return fail(clierr.Unexpected(err, "could not read the repository's refs"))
	}
	if !ok {
		return fail(clierr.NotFound(nil, add, "this repository has not been added to instance %q", instance))
	}
	state, err := client.ProjectState(ctx, instance, record.Project, record.Anchor(), branch)
	switch {
	case err != nil:
		return fail(clierr.Unexpected(err, "could not read project %q in instance %q", record.Project, instance))
	case !state.Git:
		return fail(NoGit(instance))
	case !state.Exists:
		return fail(clierr.NotFound(nil, add, "project %q is no longer in instance %q; add it again", record.Project, instance))
	case !state.HasCommit && record.Sent == "":
		return fail(clierr.Conflict(nil, "", "project %q in instance %q does not have the commits it had when this repository was imported, so it may be another project; nothing was changed", record.Project, instance))
	case !state.HasCommit:
		return fail(clierr.Conflict(nil, "", "project %q in instance %q does not have the commits that were sent from this repository, so it may be another project; nothing was changed", record.Project, instance))
	}
	return record, state, nil
}

// NoGit returns the error for an instance that does not have git.
func NoGit(instance string) error {
	return clierr.Conflict(nil, "", "instance %q does not have git, which projects need; install it there, or add it to your Lima template and create the instance again", instance)
}
