package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/provision"
	"github.com/anthonygrimes/paddock/internal/semver"
)

// What "paddock instance create" suggests for an instance.
var (
	defaultMemoryGiB = uint64(provision.Default().MemoryGiB)
	defaultDiskGiB   = uint64(provision.Default().DiskGiB)
)

// minMacOS is the first version of macOS that Lima's vz driver supports.
const minMacOS = "13.0"

const gib = 1 << 30

const sizeHint = "this is based on what paddock suggests for an instance; to use fewer resources, choose less when paddock instance create asks"

// Check statuses. They are part of paddock's API.
const (
	statusOK   = "ok"
	statusWarn = "warn"
	statusFail = "fail"
)

// check is the outcome of one check.
type check struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Required bool   `json:"required"`          // whether paddock cannot work without it
	Message  string `json:"message,omitempty"` // what is wrong, unless the status is ok
	Hint     string `json:"hint,omitempty"`
}

// limaClient is the part of [lima.Client] that the checks use.
type limaClient interface {
	Available() error
	Version(ctx context.Context) (string, error)
}

type gitClient interface {
	Available(ctx context.Context) error
	Version(ctx context.Context) (string, error)
}

type hostInfo interface {
	OS() string
	MacOSVersion() (string, error)
	AppleSilicon() (bool, error)
	Virtualization() (bool, error)
	Memory() (uint64, error)
	FreeDisk(path string) (uint64, error)
}

// checker runs the checks.
type checker struct {
	client   limaClient
	git      gitClient
	host     hostInfo
	lookPath func(string) (string, error)
}

// run makes every check, in the order they are printed.
func (c checker) run(ctx context.Context) []check {
	required := func(name string, f func() (status, message string)) check {
		status, message := f()
		return check{Name: name, Status: status, Required: true, Message: message}
	}
	return []check{
		required("platform", c.platform),
		required("virtualization", c.virtualization),
		required("lima", func() (string, string) { return c.lima(ctx) }),
		required("ssh", func() (string, string) { return c.program("ssh") }),
		required("ssh-keygen", func() (string, string) { return c.program("ssh-keygen") }),
		required("git", func() (string, string) { return c.checkGit(ctx) }),
		c.less(),
		c.disk(),
		c.memory(),
	}
}

func (c checker) platform() (status, message string) {
	if os := c.host.OS(); os != "darwin" {
		return statusFail, fmt.Sprintf("paddock needs a Mac with Apple Silicon; this host runs %s", os)
	}
	silicon, err := c.host.AppleSilicon()
	if err != nil {
		return statusWarn, fmt.Sprintf("could not read the processor type: %v", err)
	}
	if !silicon {
		return statusFail, "paddock needs a Mac with Apple Silicon; this one has an Intel processor"
	}
	version, err := c.host.MacOSVersion()
	if err != nil {
		return statusWarn, fmt.Sprintf("could not read the macOS version: %v", err)
	}
	supported, ok := semver.AtLeast(version, minMacOS)
	if !ok {
		return statusWarn, fmt.Sprintf("could not understand the macOS version %q; paddock needs %s or later", version, minMacOS)
	}
	if !supported {
		return statusFail, fmt.Sprintf("macOS %s is too old; paddock needs %s or later", version, minMacOS)
	}
	return statusOK, ""
}

func (c checker) virtualization() (status, message string) {
	if c.host.OS() != "darwin" {
		return statusFail, "paddock needs Apple's Virtualization framework, which only macOS has"
	}
	supported, err := c.host.Virtualization()
	if err != nil {
		return statusWarn, fmt.Sprintf("could not tell whether virtualization is available: %v", err)
	}
	if !supported {
		return statusFail, "not available; if macOS is itself running in a VM, turn on nested virtualization or use the physical machine"
	}
	return statusOK, ""
}

func (c checker) lima(ctx context.Context) (status, message string) {
	const site = "(see https://lima-vm.io)"
	if err := c.client.Available(); err != nil {
		message := fmt.Sprintf("not installed; install Lima %s or later %s", lima.MinVersion, site)
		// Not errors.Is: a program that is not usable wraps that error too.
		if err != lima.ErrNotInstalled {
			message += ": " + err.Error() // found, but not usable
		}
		return statusFail, message
	}
	version, err := c.client.Version(ctx)
	if err != nil {
		var cmdErr *lima.CommandError
		if errors.As(err, &cmdErr) {
			err = cmdErr.Err // keep to one line
		}
		return statusFail, fmt.Sprintf("%s --version failed: %v; reinstall Lima %s", lima.Binary, err, site)
	}
	return checkVersion("Lima", version, lima.MinVersion, site)
}

// program checks for an OpenSSH program, which Lima runs.
func (c checker) program(name string) (status, message string) {
	if _, err := c.lookPath(name); err != nil {
		return statusFail, fmt.Sprintf("%s not found on PATH; macOS comes with it in /usr/bin, so check your PATH", name)
	}
	return statusOK, ""
}

func (c checker) checkGit(ctx context.Context) (status, message string) {
	const site = "(see https://git-scm.com)"
	if err := c.git.Available(ctx); err != nil {
		if errors.Is(err, git.ErrNoDeveloperTools) {
			return statusFail, fmt.Sprintf("not installed; install git %s or later, or Apple's with: xcode-select --install", git.MinVersion)
		}
		message := fmt.Sprintf("not installed; install git %s or later %s", git.MinVersion, site)
		// Not errors.Is: a program that is not usable wraps that error too.
		if err != git.ErrNotInstalled {
			message += ": " + err.Error() // found, but not usable
		}
		return statusFail, message
	}
	version, err := c.git.Version(ctx)
	if err != nil {
		var cmdErr *git.CommandError
		if errors.As(err, &cmdErr) {
			err = cmdErr.Err // keep to one line
		}
		return statusFail, fmt.Sprintf("git --version failed: %v; reinstall git %s", err, site)
	}
	return checkVersion("git", version, git.MinVersion, site)
}

// checkVersion checks that a program is new enough. site says where to get it.
func checkVersion(program, version, minimum, site string) (status, message string) {
	supported, ok := semver.AtLeast(version, minimum)
	if !ok {
		return statusWarn, fmt.Sprintf("could not understand %s's version %q; paddock needs %s or later", program, version, minimum)
	}
	if !supported {
		return statusFail, fmt.Sprintf("%s is too old; install %s %s or later %s", version, program, minimum, site)
	}
	return statusOK, ""
}

// less checks for the pager that "paddock project review" shows changes in, which
// prints them all at once without it.
func (c checker) less() check {
	if _, err := c.lookPath("less"); err != nil {
		return check{Name: "less", Status: statusWarn, Message: "not found on PATH, so project review cannot show changes a page at a time; macOS comes with it in /usr/bin, so check your PATH"}
	}
	return check{Name: "less", Status: statusOK}
}

func (c checker) disk() check {
	ck := check{Name: "disk", Status: statusWarn}
	dir, err := limaHome()
	if err != nil {
		ck.Message = fmt.Sprintf("could not find Lima's directory: %v", err)
		return ck
	}
	free, err := c.host.FreeDisk(nearestExisting(dir))
	if err != nil {
		ck.Message = fmt.Sprintf("could not read the free disk space: %v", err)
		return ck
	}
	if free >= defaultDiskGiB*gib {
		ck.Status = statusOK
		return ck
	}
	ck.Message = fmt.Sprintf("%d GiB free; an instance's disk can grow to %d GiB by default", free/gib, defaultDiskGiB)
	ck.Hint = sizeHint
	return ck
}

func (c checker) memory() check {
	ck := check{Name: "memory", Status: statusWarn}
	total, err := c.host.Memory()
	if err != nil {
		ck.Message = fmt.Sprintf("could not read the size of the memory: %v", err)
		return ck
	}
	// The VM must leave something for macOS.
	if total > defaultMemoryGiB*gib {
		ck.Status = statusOK
		return ck
	}
	ck.Message = fmt.Sprintf("%d GiB in total; an instance gets %d GiB by default", total/gib, defaultMemoryGiB)
	ck.Hint = sizeHint
	return ck
}

// limaHome returns the directory where Lima keeps its VMs. It may not exist.
func limaHome() (string, error) {
	if dir := os.Getenv("LIMA_HOME"); dir != "" {
		return filepath.Abs(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".lima"), nil
}

// nearestExisting returns path, or its closest parent that exists.
func nearestExisting(path string) string {
	for {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return path
		}
		path = parent
	}
}
