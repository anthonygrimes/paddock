package preset

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/provision"
)

func TestOpen(t *testing.T) {
	xdg, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if s, err := Open(); err != nil || s.Dir != filepath.Join(xdg, "paddock", "presets") {
		t.Errorf("Open() with XDG_CONFIG_HOME = %q, %v", s.Dir, err)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if s, err := Open(); err != nil || s.Dir != filepath.Join(config, "paddock", "presets") || !strings.HasPrefix(s.Dir, home) {
		t.Errorf("Open() = %q, %v, want it in %q", s.Dir, err, config)
	}

	t.Setenv("XDG_CONFIG_HOME", "relative")
	if s, err := Open(); err == nil {
		t.Errorf("Open() with a relative XDG_CONFIG_HOME = %q, want an error", s.Dir)
	}
}

func TestStore(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "new", "presets")}
	if names, err := s.Names(); err != nil || names != nil {
		t.Errorf("Names() without a directory = %q, %v, want none", names, err)
	}
	if _, err := s.Load("web"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Load() = %v, want %v", err, ErrNotFound)
	}
	if err := s.Remove("web"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Remove() = %v, want %v", err, ErrNotFound)
	}

	want := provision.Config{CPUs: 2, MemoryGiB: 4, DiskGiB: 20, Tools: []string{"go", "codex"}}
	if err := s.Save("web", want); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("bare", provision.Config{CPUs: 1, MemoryGiB: 1, DiskGiB: 10}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("web", provision.Default()); !errors.Is(err, ErrExists) {
		t.Errorf("Save() over a preset = %v, want %v", err, ErrExists)
	}
	if got, err := s.Load("web"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, %v, want %+v", got, err, want)
	}
	if names, err := s.Names(); err != nil || !slices.Equal(names, []string{"bare", "web"}) {
		t.Errorf("Names() = %q, %v", names, err)
	}
	if entries, err := os.ReadDir(s.Dir); err != nil || len(entries) != 2 {
		t.Errorf("the directory has %v, %v, want no other files", entries, err)
	}
	if err := s.Remove("web"); err != nil {
		t.Errorf("Remove() = %v", err)
	}
	if ok, err := s.Exists("web"); ok || err != nil {
		t.Errorf("Exists() after Remove = %v, %v", ok, err)
	}
}

func TestSaveInvalid(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "presets")}
	for _, name := range []string{"", "../x", "Web", "a--b", ".hidden", strings.Repeat("a", 31)} {
		if err := s.Save(name, provision.Default()); err == nil {
			t.Errorf("Save(%q) = nil, want an error", name)
		}
	}
	if err := s.Save("web", provision.Config{}); err == nil {
		t.Error("Save() of an invalid configuration = nil, want an error")
	}
	if _, err := os.Stat(s.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the directory was made for nothing: %v", err)
	}
}

func TestLoadDamaged(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for content, want := range map[string]string{
		``:               "not valid JSON",
		`{"cpus": 2}`:    "version 0",
		`{"version": 2}`: "version 2",
		`{"version": 1, "cpus": 2, "memory_gib": 4, "disk_gib": 20, "tools": [], "gpu": 1}`: "gpu",
		`{"version": 1, "cpus": 0, "memory_gib": 4, "disk_gib": 20, "tools": []}`:           "CPU",
		`{"version": 1, "cpus": 2, "memory_gib": 4, "disk_gib": 20, "tools": ["x; rm"]}`:    "unknown tool",
	} {
		if err := os.WriteFile(s.Path("bad"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Load("bad"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load() of %q = %v, want %q in it", content, err, want)
		}
	}
}
