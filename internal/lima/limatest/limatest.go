// Package limatest provides test doubles for Lima: [Fake] for [lima.Client], and
// [VM] for limactl itself.
package limatest

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/anthonygrimes/paddock/internal/instancename"
	"github.com/anthonygrimes/paddock/internal/lima"
)

// Fake is an in-memory [lima.Client] that acts on at most one instance. The zero value
// has Lima installed and no instance.
type Fake struct {
	// VM is the instance, or nil if there is none.
	VM *lima.Instance
	// Others are listed before VM, and are otherwise unknown.
	Others []lima.Instance
	// Errs holds the errors to return, keyed by method name.
	Errs map[string]error
	// OnCall, if set, is called at the start of every method in Calls.
	OnCall func(method string)
	// LeavesVM makes a failing Create leave an instance behind.
	LeavesVM bool

	// FailedStep is the provisioning step that FailedProvisionStep returns.
	FailedStep string

	// ProjectsDir is whether MakeProjectsDir has succeeded.
	ProjectsDir bool

	// LimaVersion is the version that Version returns; "" means lima.MinVersion.
	LimaVersion string

	// Calls are the names of the methods called that act on an instance or
	// template: all but Available, Version, InstanceExists, Instance,
	// RecordPreset, FailedProvisionStep and MakeProjectsDir.
	Calls []string
	// Template is the template last given to Create.
	Template string
}

// New returns a Fake whose instance is the default one, with the given status.
func New(status string) *Fake {
	return NewNamed(instancename.Default, status)
}

// NewNamed returns a Fake whose instance has the given name and status.
func NewNamed(name, status string) *Fake {
	return &Fake{VM: newVM(name, status)}
}

func newVM(name, status string) *lima.Instance {
	vmName := name
	if name != instancename.Default {
		vmName = instancename.Prefix + name
	}
	return &lima.Instance{
		Name:   name,
		VMName: vmName,
		Status: status,
		VMType: "vz",
		Arch:   "aarch64",
		CPUs:   4,
		Memory: 8 << 30,
		Disk:   40 << 30,
	}
}

// Called reports whether method is in Calls.
func (f *Fake) Called(method string) bool {
	return slices.Contains(f.Calls, method)
}

// has returns an error unless the instance is called name.
func (f *Fake) has(name string) error {
	if f.VM == nil || f.VM.Name != name {
		return fmt.Errorf("limatest: no instance %q", name)
	}
	return nil
}

// call records a call and returns the error to fail it with.
func (f *Fake) call(method string) error {
	f.Calls = append(f.Calls, method)
	if f.OnCall != nil {
		f.OnCall(method)
	}
	return f.Errs[method]
}

// The methods below stand in for those of [lima.Client].

func (f *Fake) Available() error { return f.Errs["Available"] }

func (f *Fake) Version(context.Context) (string, error) {
	if err := f.Errs["Version"]; err != nil {
		return "", err
	}
	if f.LimaVersion == "" {
		return lima.MinVersion, nil
	}
	return f.LimaVersion, nil
}

func (f *Fake) InstanceExists(_ context.Context, name string) (bool, error) {
	return f.has(name) == nil, f.Errs["InstanceExists"]
}

func (f *Fake) Instance(_ context.Context, name string) (lima.Instance, error) {
	if err := f.Errs["Instance"]; err != nil {
		return lima.Instance{}, err
	}
	if err := f.has(name); err != nil {
		return lima.Instance{}, err
	}
	return *f.VM, nil
}

func (f *Fake) Instances(context.Context) ([]lima.Instance, error) {
	instances := f.Others
	if f.VM != nil {
		instances = append(instances, *f.VM)
	}
	return instances, f.Errs["Instances"]
}

func (f *Fake) Validate(context.Context, io.Reader) error { return f.call("Validate") }

func (f *Fake) Create(_ context.Context, name string, template io.Reader) error {
	data, err := io.ReadAll(template)
	if err != nil {
		return err
	}
	f.Template = string(data)
	err = f.call("Create")
	if err == nil || f.LeavesVM {
		f.VM = newVM(name, lima.StatusStopped)
	}
	return err
}

func (f *Fake) RecordPreset(inst lima.Instance, preset string) error {
	if err := f.has(inst.Name); err != nil {
		return err
	}
	if err := f.Errs["RecordPreset"]; err != nil {
		return err
	}
	f.VM.Preset = preset
	return nil
}

func (f *Fake) Delete(_ context.Context, name string) error {
	if err := f.has(name); err != nil {
		return err
	}
	if err := f.call("Delete"); err != nil {
		return err
	}
	f.VM = nil
	return nil
}

func (f *Fake) Start(_ context.Context, name string) error {
	if err := f.has(name); err != nil {
		return err
	}
	if err := f.call("Start"); err != nil {
		return err
	}
	f.VM.Status = lima.StatusRunning
	return nil
}

func (f *Fake) FailedProvisionStep(_ context.Context, name string) (string, error) {
	if err := f.has(name); err != nil {
		return "", err
	}
	return f.FailedStep, f.Errs["FailedProvisionStep"]
}

func (f *Fake) MakeProjectsDir(_ context.Context, name string) error {
	if err := f.has(name); err != nil {
		return err
	}
	if err := f.Errs["MakeProjectsDir"]; err != nil {
		return err
	}
	f.ProjectsDir = true
	return nil
}

func (f *Fake) Stop(_ context.Context, name string) error {
	if err := f.has(name); err != nil {
		return err
	}
	if err := f.call("Stop"); err != nil {
		return err
	}
	f.VM.Status = lima.StatusStopped
	return nil
}

// Shell copies stdin to stdout, and writes "err" to stderr.
func (f *Fake) Shell(_ context.Context, name string, stdin io.Reader, stdout, stderr io.Writer) error {
	if err := f.has(name); err != nil {
		return err
	}
	if _, err := io.Copy(stdout, stdin); err != nil {
		return err
	}
	if _, err := io.WriteString(stderr, "err"); err != nil {
		return err
	}
	return f.call("Shell")
}
