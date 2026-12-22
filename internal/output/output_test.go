package output

import (
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/lima"
)

func TestWriteJSON(t *testing.T) {
	inst := lima.Instance{
		Name:          "paddock",
		VMName:        "paddock",
		Status:        "Stopped",
		Dir:           "/h/.lima/paddock",
		VMType:        "vz",
		Arch:          "aarch64",
		CPUs:          4,
		Memory:        8 << 30,
		Disk:          40 << 30,
		SSHConfigFile: "/h/.lima/paddock/ssh.config",
	}
	var got strings.Builder
	if err := WriteJSON(&got, NewInstance(inst)); err != nil {
		t.Fatalf("WriteJSON(%+v) = %v, want nil", inst, err)
	}
	want := `{"name":"paddock","vm_name":"paddock","status":"Stopped","vm_type":"vz","arch":"aarch64","cpus":4,"memory_bytes":8589934592,"disk_bytes":42949672960,"dir":"/h/.lima/paddock","ssh_config_file":"/h/.lima/paddock/ssh.config"}` + "\n"
	if got.String() != want {
		t.Errorf("WriteJSON(%+v) wrote %s, want %s", inst, got.String(), want)
	}
}
