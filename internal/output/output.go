// Package output holds the forms in which commands print what they share.
//
// The keys of everything that --json prints, here and in other packages, are part
// of paddock's API: add to them, but never rename or remove them.
package output

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/anthonygrimes/paddock/internal/lima"
)

// Instance is how --json output describes an instance.
type Instance struct {
	Name          string `json:"name"`
	VMName        string `json:"vm_name,omitempty"` // for use with limactl
	Status        string `json:"status,omitempty"`
	VMType        string `json:"vm_type,omitempty"`
	Arch          string `json:"arch,omitempty"`
	CPUs          int    `json:"cpus,omitempty"`
	MemoryBytes   int64  `json:"memory_bytes,omitempty"`
	DiskBytes     int64  `json:"disk_bytes,omitempty"`
	Dir           string `json:"dir,omitempty"`
	SSHConfigFile string `json:"ssh_config_file,omitempty"`
	Preset        string `json:"preset,omitempty"` // what it was made from, if known
}

// NewInstance returns inst in the form paddock prints.
func NewInstance(inst lima.Instance) Instance {
	return Instance{
		Name:          inst.Name,
		VMName:        inst.VMName,
		Status:        inst.Status,
		VMType:        inst.VMType,
		Arch:          inst.Arch,
		CPUs:          inst.CPUs,
		MemoryBytes:   inst.Memory,
		DiskBytes:     inst.Disk,
		Dir:           inst.Dir,
		SSHConfigFile: inst.SSHConfigFile,
		Preset:        inst.Preset,
	}
}

// Project is how --json output describes a project.
type Project struct {
	Name     string `json:"name"`
	Instance string `json:"instance"`
	Path     string `json:"path"`             // in the instance
	Branch   string `json:"branch,omitempty"` // the branch that was sent
	Commit   string `json:"commit,omitempty"` // its tip
}

// NewProject returns a project in the form paddock prints. branch and commit may
// be "".
func NewProject(instance, name, branch, commit string) Project {
	return Project{Name: name, Instance: instance, Path: lima.ProjectPath(name), Branch: branch, Commit: commit}
}

// Port is how --json output describes a port of an instance.
type Port struct {
	Instance string `json:"instance"`
	Port     int    `json:"port"` // in the instance
	// The host's address and port are left out if the port is not forwarded.
	HostIP   string `json:"host_ip,omitempty"`
	HostPort int    `json:"host_port,omitempty"`
}

// NewPort returns a forwarded port in the form paddock prints.
func NewPort(instance string, p lima.Port) Port {
	return Port{Instance: instance, Port: p.Guest, HostIP: lima.HostIP, HostPort: p.Host}
}

// WriteJSON writes v to w as JSON on one line.
func WriteJSON(w io.Writer, v any) error {
	return json.NewEncoder(w).Encode(v)
}

// Progress returns where to print progress, hints and warnings: stderr, or
// nowhere under --json, which reserves stderr for errors.
func Progress(stderr io.Writer, asJSON bool) io.Writer {
	if asJSON {
		return io.Discard
	}
	return stderr
}

// Count returns n and noun, which it makes plural if needed.
func Count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
