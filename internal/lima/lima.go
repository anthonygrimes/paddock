// Package lima drives the limactl binary that manages paddock's VMs.
//
// Its callers use the names of paddock's instances. Only this package knows the
// names of the VMs behind them, so that no command can touch a VM that is not
// paddock's.
package lima

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/instancename"
)

// vmName returns the name of the Lima VM behind the instance called name.
func vmName(name string) string {
	if name == instancename.Default {
		return name
	}
	return instancename.Prefix + name
}

// Instance statuses, as limactl reports them. There are others, such as Broken.
const (
	StatusRunning = "Running"
	StatusStopped = "Stopped"
)

// Binary is the Lima command-line tool.
const Binary = "limactl"

// MinVersion is the oldest version of Lima that paddock works with.
const MinVersion = "2.3.0"

// ErrNotInstalled means limactl is not on PATH.
var ErrNotInstalled = errors.New(Binary + " not found on PATH")

// CommandError is a failed run of limactl, or of ssh.
type CommandError struct {
	Output string // what it printed, trimmed and escaped
	Err    error
}

// Error returns the cause, followed by the program's output on its own lines.
func (e *CommandError) Error() string {
	if e.Output == "" {
		return e.Err.Error()
	}
	return e.Err.Error() + "\n" + e.Output
}

func (e *CommandError) Unwrap() error { return e.Err }

// Client runs limactl commands.
type Client struct{}

func lookPath() (string, error) {
	path, err := exec.LookPath(Binary)
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrNotInstalled
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotInstalled, err)
	}
	return path, nil
}

func (c Client) run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	path, err := lookPath()
	if err != nil {
		return err
	}
	return runProgram(ctx, path, killDelay(args), stdin, stdout, stderr, args...)
}

// runProgram runs the program at path. On cancellation it interrupts it, and kills
// it if it has not ended after delay.
func runProgram(ctx context.Context, path string, delay time.Duration, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = delay
	return cmd.Run()
}

// killDelay returns how long limactl gets to end by itself on cancellation, before
// it is killed. Commands that change VMs clean up after themselves. "shell" has
// nothing to clean up, but ignores the interrupt while the VM does not answer.
func killDelay(args []string) time.Duration {
	if len(args) > 0 && args[0] == "shell" {
		return time.Second
	}
	return 10 * time.Second
}

// Available reports whether limactl can be found, returning [ErrNotInstalled]
// if not.
func (c Client) Available() error {
	_, err := lookPath()
	return err
}

// Version returns Lima's version, such as "2.3.0".
func (c Client) Version(ctx context.Context) (string, error) {
	var stdout, stderr bytes.Buffer
	if err := c.run(ctx, nil, &stdout, &stderr, "--version"); err != nil {
		return "", newCommandError(err, &stderr)
	}
	return strings.TrimPrefix(strings.TrimSpace(stdout.String()), Binary+" version "), nil
}

// InstanceExists reports whether the instance called name exists.
func (c Client) InstanceExists(ctx context.Context, name string) (bool, error) {
	var stdout, stderr bytes.Buffer
	if err := c.run(ctx, nil, &stdout, &stderr, "list", "--quiet"); err != nil {
		return false, newCommandError(err, &stderr)
	}
	sc := bufio.NewScanner(&stdout)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == vmName(name) {
			return true, nil
		}
	}
	return false, sc.Err()
}

// Validate checks the Lima template read from template without using it. If
// limactl rejects the template, the error is a [*CommandError].
func (c Client) Validate(ctx context.Context, template io.Reader) error {
	// Unlike create, validate cannot read the template from stdin.
	f, err := os.CreateTemp("", "paddock-*.yaml")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = io.Copy(f, template)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return c.runCaptured(ctx, nil, "template", "validate", f.Name())
}

// Create creates (but does not start) an instance called name from the Lima
// template read from template.
func (c Client) Create(ctx context.Context, name string, template io.Reader) error {
	return c.runCaptured(ctx, template, "create", "--name="+vmName(name), "--tty=false", "-")
}

// Instance describes an instance, as limactl list --json reports it.
type Instance struct {
	Name          string `json:"-"`    // paddock's name for it
	VMName        string `json:"name"` // Lima's name for it
	Status        string `json:"status"`
	Dir           string `json:"dir"`
	VMType        string `json:"vmType"`
	Arch          string `json:"arch"`
	CPUs          int    `json:"cpus"`
	Memory        int64  `json:"memory"` // bytes
	Disk          int64  `json:"disk"`   // bytes
	SSHConfigFile string `json:"sshConfigFile"`
	Preset        string `json:"-"` // what it was made from, or "" if not known
}

// Instance returns the details of the instance called name.
func (c Client) Instance(ctx context.Context, name string) (Instance, error) {
	var stdout, stderr bytes.Buffer
	if err := c.run(ctx, nil, &stdout, &stderr, "list", "--json", vmName(name)); err != nil {
		return Instance{}, newCommandError(err, &stderr)
	}
	// limactl prints one JSON object per line; naming the instance gives one.
	var inst Instance
	if err := json.NewDecoder(&stdout).Decode(&inst); err != nil {
		return Instance{}, fmt.Errorf("could not parse limactl list output: %w", err)
	}
	if inst.VMName != vmName(name) {
		return Instance{}, fmt.Errorf("limactl list returned instance %q, want %q", inst.VMName, vmName(name))
	}
	inst.Name = name
	inst.Preset = readPreset(inst.Dir)
	return inst, nil
}

// Instances returns paddock's instances, sorted by name. It leaves out VMs that
// are not paddock's.
func (c Client) Instances(ctx context.Context) ([]Instance, error) {
	var stdout, stderr bytes.Buffer
	if err := c.run(ctx, nil, &stdout, &stderr, "list", "--json"); err != nil {
		return nil, newCommandError(err, &stderr)
	}
	var instances []Instance
	for dec := json.NewDecoder(&stdout); ; {
		var inst Instance
		err := dec.Decode(&inst)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("could not parse limactl list output: %w", err)
		}
		inst.Name = strings.TrimPrefix(inst.VMName, instancename.Prefix)
		// The second check is for VMs without the prefix, and for "paddock-paddock".
		if instancename.Valid(inst.Name) && vmName(inst.Name) == inst.VMName {
			inst.Preset = readPreset(inst.Dir)
			instances = append(instances, inst)
		}
	}
	slices.SortFunc(instances, func(a, b Instance) int { return strings.Compare(a.Name, b.Name) })
	return instances, nil
}

// startTimeout is how long limactl waits for an instance to be ready. Its
// default of 10 minutes is short for a first boot, which installs tools.
const startTimeout = "20m"

// Start boots the instance called name and waits until Lima reports it ready.
func (c Client) Start(ctx context.Context, name string) error {
	return c.runCaptured(ctx, nil, "start", "--tty=false", "--timeout="+startTimeout, vmName(name))
}

// provisionStepFile is where the templates that paddock makes keep the provisioning
// step they are on. They remove the file once every step has succeeded.
const provisionStepFile = "/run/paddock/provision-step"

// provisionedFile is there once provisioning has ended, even if it failed.
const provisionedFile = "/run/paddock/finished"

// FailedProvisionStep returns the provisioning step that failed when the running
// instance called name booted, such as "installing Go", or "". That includes
// when provisioning has not ended yet. Only the templates that paddock makes record
// their steps; Lima does not report them.
func (c Client) FailedProvisionStep(ctx context.Context, name string) (string, error) {
	script := "if [ -e " + provisionedFile + " ] && [ -e " + provisionStepFile + " ]; then cat " + provisionStepFile + "; fi"
	stdout, _, err := c.guest(ctx, name, nil, script)
	return escape.Line(strings.TrimSpace(stdout)), err
}

// Stop shuts the instance called name down gracefully.
func (c Client) Stop(ctx context.Context, name string) error {
	return c.runCaptured(ctx, nil, "stop", vmName(name))
}

// Shell opens a shell in the instance called name, attached to the given
// streams. If the shell exits non-zero, the error is an [*exec.ExitError].
func (c Client) Shell(ctx context.Context, name string, stdin io.Reader, stdout, stderr io.Writer) error {
	return c.run(ctx, stdin, stdout, stderr, "shell", vmName(name))
}

// Delete force-deletes the instance called name.
func (c Client) Delete(ctx context.Context, name string) error {
	return c.runCaptured(ctx, nil, "delete", "--force", vmName(name))
}

// runCaptured runs limactl, returning its output only as part of the error.
func (c Client) runCaptured(ctx context.Context, stdin io.Reader, args ...string) error {
	var buf bytes.Buffer
	if err := c.run(ctx, stdin, &buf, &buf, args...); err != nil {
		return newCommandError(err, &buf)
	}
	return nil
}

// newCommandError escapes output, which may quote what the VM printed as it booted.
func newCommandError(err error, output *bytes.Buffer) error {
	return &CommandError{Output: strings.TrimSpace(escape.Text(output.String())), Err: err}
}
