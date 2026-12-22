package review

import (
	"fmt"
	"io"
	"strings"

	"github.com/anthonygrimes/paddock/internal/escape"
)

// JSONFile is how --json output describes a file. Its text is escaped.
type JSONFile struct {
	Path    string   `json:"path"`
	OldPath string   `json:"old_path,omitempty"` // if it was renamed
	Status  string   `json:"status"`             // git's letter for it, such as "M"
	Added   int      `json:"added"`              // lines
	Deleted int      `json:"deleted"`            // lines
	Level   string   `json:"level"`              // "none", "by_itself", "when_used" or "not_shown"
	Reasons []string `json:"reasons"`
	// These are only there if the diff was asked for.
	Diff      *string `json:"diff,omitempty"`
	Invisible *bool   `json:"invisible_characters,omitempty"`
}

// NewJSONFile returns f in the form paddock prints.
func NewJSONFile(f File) JSONFile {
	return JSONFile{
		Path:    escape.Line(f.Path),
		OldPath: escape.Line(f.OldPath),
		Status:  f.Status,
		Added:   f.Added,
		Deleted: f.Deleted,
		Level:   f.Level.String(),
		Reasons: append([]string{}, f.Reasons...),
	}
}

// String describes the file on one line, with its text escaped.
func (f File) String() string {
	name := escape.Line(f.Path)
	if f.OldPath != "" {
		name = escape.Line(f.OldPath) + " -> " + name
	}
	s := f.Status + " " + name
	if !f.Binary {
		s += fmt.Sprintf(" +%d -%d", f.Added, f.Deleted)
	}
	if len(f.Reasons) > 0 {
		s += "  [" + strings.Join(f.Reasons, "; ") + "]"
	}
	return s
}

// Flagged returns the files that deserve a closer look. files must be in the
// order that [Inspect] gives.
func Flagged(files []File) []File {
	for i, f := range files {
		if f.Level == None {
			return files[:i]
		}
	}
	return files
}

// HasHook reports whether git may run any of files as a hook.
func HasHook(files []File) bool {
	for _, f := range files {
		if f.Hook {
			return true
		}
	}
	return false
}

// WriteList writes files to w under a title for each level, numbered from 1. It
// writes all flagged files, and up to maxOther others if that is not negative.
func WriteList(w io.Writer, files []File, maxOther int) error {
	flagged := len(Flagged(files))
	shown := len(files)
	if maxOther >= 0 {
		shown = min(shown, flagged+maxOther)
	}
	width := len(fmt.Sprint(len(files)))
	for i, f := range files[:shown] {
		if i == 0 || f.Level != files[i-1].Level {
			mark := "! "
			if f.Level == None {
				mark = ""
			}
			if _, err := fmt.Fprintf(w, "\n%s%s:\n", mark, f.Level.Title()); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "  %*d  %s\n", width, i+1, f); err != nil {
			return err
		}
	}
	if more := len(files) - shown; more > 0 {
		_, err := fmt.Fprintf(w, "  ... and %d more\n", more)
		return err
	}
	return nil
}
