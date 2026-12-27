// Package preflight checks what commands need before they do anything. Its
// errors are ready to show to the user.
package preflight

import (
	"context"
	"errors"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/semver"
	"github.com/anthonygrimes/paddock/internal/suggest"
)

// LimaClient is the part of [lima.Client] that [Lima] uses.
type LimaClient interface {
	Available() error
}

// Client is the part of [lima.Client] that finds an instance.
type Client interface {
	LimaClient
	InstanceExists(ctx context.Context, name string) (bool, error)
	Instance(ctx context.Context, name string) (lima.Instance, error)
}

// Lima returns a user-facing error if Lima is not installed.
func Lima(client LimaClient) error {
	if err := client.Available(); err != nil {
		return clierr.Conflict(err, "", "Lima is not installed; install it to use paddock (see https://lima-vm.io)")
	}
	return nil
}

// VersionedClient is the part of [lima.Client] that [LimaVersion] uses.
type VersionedClient interface {
	LimaClient
	Version(ctx context.Context) (string, error)
}

// LimaVersion returns a user-facing error if Lima is not installed or is too old
// to create or boot instances. Commands that only look at instances or clean them
// up use [Lima], so that they keep working.
func LimaVersion(ctx context.Context, client VersionedClient) error {
	if err := Lima(client); err != nil {
		return err
	}
	version, err := client.Version(ctx)
	if err != nil {
		return clierr.Conflict(err, "paddock doctor", "could not run Lima")
	}
	// Give a version that cannot be understood the benefit of the doubt.
	if supported, ok := semver.AtLeast(version, lima.MinVersion); ok && !supported {
		return clierr.Conflict(nil, "", "Lima %s is too old; install Lima %s or later (see https://lima-vm.io)", version, lima.MinVersion)
	}
	return nil
}

// InstanceExists returns a user-facing error if Lima is not installed or the
// instance called name does not exist.
func InstanceExists(ctx context.Context, client Client, name string) error {
	if err := Lima(client); err != nil {
		return err
	}
	exists, err := client.InstanceExists(ctx, name)
	if err != nil {
		return clierr.Unexpected(err, "could not check for instance %q", name)
	}
	if !exists {
		return clierr.NotFound(nil, suggest.Instance("create", name), "no instance named %q exists", name)
	}
	return nil
}

// Instance returns the instance called name, or a user-facing error if Lima is not
// installed or the instance does not exist or cannot be read.
func Instance(ctx context.Context, client Client, name string) (lima.Instance, error) {
	if err := InstanceExists(ctx, client, name); err != nil {
		return lima.Instance{}, err
	}
	inst, err := client.Instance(ctx, name)
	if err != nil {
		return lima.Instance{}, clierr.Unexpected(err, "could not read the status of instance %q", name)
	}
	return inst, nil
}

// RunningInstance returns the instance called name, or a user-facing error if
// [Instance] would or if the instance is not running.
func RunningInstance(ctx context.Context, client Client, name string) (lima.Instance, error) {
	inst, err := Instance(ctx, client, name)
	if err != nil {
		return lima.Instance{}, err
	}
	if inst.Status != lima.StatusRunning {
		return lima.Instance{}, clierr.Conflict(nil, suggest.Instance("start", name), "instance %q is not running (status: %s)", name, inst.Status)
	}
	return inst, nil
}

type gitChecker interface {
	Available(ctx context.Context) error
	Version(ctx context.Context) (string, error)
}

// Git returns a user-facing error if git is not installed or is too old.
func Git(ctx context.Context, client gitChecker) error {
	err := client.Available(ctx)
	if errors.Is(err, git.ErrNoDeveloperTools) {
		return clierr.Conflict(err, "xcode-select --install", "git is not installed; install it to use projects")
	}
	if err != nil {
		return clierr.Conflict(err, "", "git is not installed; install it to use projects (see https://git-scm.com)")
	}
	version, err := client.Version(ctx)
	if err != nil {
		return clierr.Conflict(err, "paddock doctor", "could not run git")
	}
	// Give a version that cannot be understood the benefit of the doubt.
	if supported, ok := semver.AtLeast(version, git.MinVersion); ok && !supported {
		return clierr.Conflict(nil, "", "git %s is too old; install git %s or later (see https://git-scm.com)", version, git.MinVersion)
	}
	return nil
}
