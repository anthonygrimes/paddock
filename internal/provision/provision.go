// Package provision turns what a user wants in an instance into the Lima template
// that creates it.
package provision

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/anthonygrimes/paddock/internal/lima"
)

// MinDiskGiB is the smallest disk that holds the system and a few tools.
const MinDiskGiB = 10

// Config is what a user can choose about an instance. Its JSON form is kept in
// presets.
type Config struct {
	CPUs      int      `json:"cpus"`
	MemoryGiB int      `json:"memory_gib"`
	DiskGiB   int      `json:"disk_gib"`
	Tools     []string `json:"tools"` // IDs, never null
}

// Default returns the configuration to start from.
func Default() Config {
	c := Config{CPUs: 4, MemoryGiB: 8, DiskGiB: 40, Tools: []string{}}
	for _, t := range catalog {
		if t.Default {
			c.Tools = append(c.Tools, t.ID)
		}
	}
	return c
}

// Has reports whether the tool with the given ID is selected.
func (c Config) Has(id string) bool { return slices.Contains(c.Tools, id) }

// Selected returns the selected tools, in the order they are installed.
func (c Config) Selected() []Tool {
	var tools []Tool
	for _, t := range catalog {
		if c.Has(t.ID) {
			tools = append(tools, t)
		}
	}
	return tools
}

// Validate returns an error that says what is wrong with c, or nil.
func (c Config) Validate() error {
	if c.CPUs < 1 {
		return errors.New("an instance needs at least 1 CPU")
	}
	if c.MemoryGiB < 1 {
		return errors.New("an instance needs at least 1 GiB of memory")
	}
	if c.DiskGiB < MinDiskGiB {
		return fmt.Errorf("an instance needs a disk of at least %d GiB", MinDiskGiB)
	}
	for i, id := range c.Tools {
		t, ok := find(id)
		if !ok {
			return fmt.Errorf("unknown tool %q", id)
		}
		if slices.Contains(c.Tools[:i], id) {
			return fmt.Errorf("the tool %q is listed twice", id)
		}
		if t.Requires != "" && !c.Has(t.Requires) {
			return fmt.Errorf("the tool %q needs %q", id, t.Requires)
		}
	}
	return nil
}

//go:embed paddock.yaml.tmpl
var templateText string

// Lima has its own use for {{ }}, and bash for [[ ]].
var limaTemplate = template.Must(template.New("paddock.yaml").Delims("<%", "%>").Option("missingkey=error").Parse(templateText))

// Render returns the Lima template for c. Only numbers and values from the catalog
// end up in it, so nothing needs quoting.
func Render(c Config) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	data := struct {
		Config
		MinLimaVersion string
		Mise           []Tool   // the tools that mise installs
		Apt            []string // the packages that those need
	}{Config: c, MinLimaVersion: lima.MinVersion}
	for _, t := range c.Selected() {
		if t.Mise != "" {
			data.Mise = append(data.Mise, t)
			data.Apt = append(data.Apt, t.Apt...)
		}
	}
	var b bytes.Buffer
	if err := limaTemplate.Execute(&b, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Describe returns c for people to read: its sizes on the first line, and then
// its tools, a line for each category that has any.
func (c Config) Describe() string {
	var b strings.Builder
	b.WriteString(c.Sizes())
	for _, category := range Categories {
		var labels []string
		for _, t := range Tools(category) {
			if c.Has(t.ID) {
				labels = append(labels, t.Label)
			}
		}
		if len(labels) > 0 {
			fmt.Fprintf(&b, "\n%s: %s", category, strings.Join(labels, ", "))
		}
	}
	return b.String()
}

// Sizes returns c's sizes, e.g. "4 CPUs, 8 GiB memory, 40 GiB disk".
func (c Config) Sizes() string {
	cpus := "CPUs"
	if c.CPUs == 1 {
		cpus = "CPU"
	}
	return fmt.Sprintf("%d %s, %d GiB memory, %d GiB disk", c.CPUs, cpus, c.MemoryGiB, c.DiskGiB)
}
