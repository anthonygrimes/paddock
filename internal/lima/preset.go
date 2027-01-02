package lima

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/anthonygrimes/paddock/internal/escape"
)

// presetFile is where paddock notes the preset that an instance was made from. It
// is in the VM's directory, so that it goes when the VM does.
const presetFile = "paddock-preset"

// RecordPreset notes that inst was made from preset, which [Client.Instance] and
// [Client.Instances] report from then on.
func (c Client) RecordPreset(inst Instance, preset string) error {
	if inst.Dir == "" {
		return errors.New("limactl did not say where the instance is kept")
	}
	return os.WriteFile(filepath.Join(inst.Dir, presetFile), []byte(preset+"\n"), 0o600)
}

// readPreset returns the preset that the VM in dir was made from, or "" if that is
// not known. It is only informative, so failing to read it is not an error.
func readPreset(dir string) string {
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, presetFile))
	if err != nil {
		return ""
	}
	return escape.Line(strings.TrimSpace(string(data)))
}
