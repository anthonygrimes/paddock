// Package preset keeps the configurations of instances that users save by name.
//
// It keeps what the user chose, not the Lima template made from it, so that
// presets benefit from later fixes to the template.
package preset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/anthonygrimes/paddock/internal/provision"
)

// formatVersion is that of the files. Raise it if older versions of paddock would
// misread a new one.
const formatVersion = 1

const extension = ".json"

var (
	// ErrExists means that there already is a preset of that name.
	ErrExists = errors.New("the preset already exists")
	// ErrNotFound means that there is no preset of that name.
	ErrNotFound = errors.New("the preset does not exist")
)

// Rule tells the user what [Valid] accepts.
const Rule = "use up to 30 lowercase letters and digits, with single hyphens between them"

const maxLen = 30

// Capitals are not allowed because some file systems ignore case.
var pattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Valid reports whether name can be a preset's name.
func Valid(name string) bool { return len(name) <= maxLen && pattern.MatchString(name) }

// Store is a directory of presets. It may not exist.
type Store struct{ Dir string }

// Open returns the user's presets, which are where the operating system keeps
// configuration, or in XDG_CONFIG_HOME if that is set.
func Open() (Store, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		// This reads the variable too, but only on some systems.
		var err error
		if dir, err = os.UserConfigDir(); err != nil {
			return Store{}, err
		}
	} else if !filepath.IsAbs(dir) {
		return Store{}, fmt.Errorf("XDG_CONFIG_HOME must be an absolute path, not %q", dir)
	}
	return Store{Dir: filepath.Join(dir, "paddock", "presets")}, nil
}

// Path returns the file of the preset called name, which must be valid.
func (s Store) Path(name string) string { return filepath.Join(s.Dir, name+extension) }

// file is the content of a preset's file.
type file struct {
	Version int `json:"version"`
	provision.Config
}

// Names returns the names of the presets, sorted.
func (s Store) Names() ([]string, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), extension); ok && Valid(name) && !e.IsDir() {
			names = append(names, name)
		}
	}
	return names, nil
}

// Exists reports whether there is a preset called name, even if it is damaged.
func (s Store) Exists(name string) (bool, error) {
	_, err := os.Lstat(s.Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Load returns the preset called name. The error is [ErrNotFound] if there is none.
func (s Store) Load(name string) (provision.Config, error) {
	data, err := os.ReadFile(s.Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return provision.Config{}, ErrNotFound
	}
	if err != nil {
		return provision.Config{}, err
	}
	return decode(data)
}

func decode(data []byte) (provision.Config, error) {
	// Read the version first: a newer file may have fields that are not known.
	var v struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return provision.Config{}, fmt.Errorf("it is not valid JSON: %w", err)
	}
	if v.Version != formatVersion {
		return provision.Config{}, fmt.Errorf("it has version %d, but this paddock reads version %d", v.Version, formatVersion)
	}
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return provision.Config{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return provision.Config{}, errors.New("it has something after its end")
	}
	return f.Config, f.Validate()
}

// Save keeps c as the preset called name. The error is [ErrExists] if there
// already is one, which is left alone.
func (s Store) Save(name string, c provision.Config) error {
	if !Valid(name) {
		return fmt.Errorf("invalid preset name %q: %s", name, Rule)
	}
	if err := c.Validate(); err != nil {
		return err
	}
	if c.Tools == nil {
		c.Tools = []string{}
	}
	data, err := json.MarshalIndent(file{Version: formatVersion, Config: c}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, ".new-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(append(data, '\n'))
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	// Unlike a rename, a link never replaces a file.
	err = os.Link(tmp.Name(), s.Path(name))
	if errors.Is(err, fs.ErrExist) {
		return ErrExists
	}
	return err
}

// Remove deletes the preset called name. The error is [ErrNotFound] if there is
// none.
func (s Store) Remove(name string) error {
	err := os.Remove(s.Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}
