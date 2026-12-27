package review

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/git"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// File is a change and why it deserves a closer look, if it does.
type File struct {
	Change
	Level   Level
	Reasons []string // escaped
	Hook    bool     // whether git may run it as a hook
}

func (f *File) flag(level Level, format string, args ...any) {
	reason := fmt.Sprintf(format, args...)
	if !slices.Contains(f.Reasons, reason) {
		f.Reasons = append(f.Reasons, reason)
	}
	if f.Level == None || level < f.Level {
		f.Level = level
	}
}

// Submodule reports whether the file is a submodule, or a repository inside of
// another, whose contents are not there.
func (f File) Submodule() bool { return f.NewMode == modeSubmodule }

// maxRead is how much of a symlink or package.json is read.
const maxRead = 1 << 20

// Inspect returns the files that differ between two trees in repo, the most
// serious ones first and otherwise in git's order. hooksDir is the folder in the
// tree that the user's git runs hooks from, or "".
func Inspect(ctx context.Context, repo git.Repo, emptyTree, from, to, hooksDir string) ([]File, error) {
	changes, err := changedFiles(ctx, repo, emptyTree, from, to)
	if err != nil {
		return nil, err
	}
	files := make([]File, len(changes))
	for i, c := range changes {
		files[i] = File{Change: c}
		files[i].checkNames(hooksDir)
		files[i].checkModes()
	}
	if err := checkTree(ctx, repo, to, files); err != nil {
		return nil, err
	}
	if err := checkContents(ctx, repo, files); err != nil {
		return nil, err
	}
	slices.SortStableFunc(files, func(a, b File) int { return a.Level.order() - b.Level.order() })
	return files, nil
}

// order returns where files of the level go in a list.
func (l Level) order() int {
	if l == None {
		return int(NotShown) + 1
	}
	return int(l)
}

func changedFiles(ctx context.Context, repo git.Repo, emptyTree, from, to string) ([]Change, error) {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(repo.DiffFiles(ctx, emptyTree, from, to, pw)) }()
	changes, err := parse(pr)
	pr.CloseWithError(err)
	return changes, err
}

func (f *File) checkNames(hooksDir string) {
	for _, p := range f.Paths() {
		for _, r := range matchRules(p) {
			f.flag(r.level, "%s", r.reason)
			f.Hook = f.Hook || r.reason == reasonHooks
		}
		if hooksDir != "" && strings.HasPrefix(fold(p)+"/", fold(hooksDir)+"/") {
			f.flag(ByItself, reasonHooks)
			f.Hook = true
		}
		if escape.Line(p) != p {
			f.flag(ByItself, "its path has characters that cannot be seen")
		}
	}
}

func (f *File) checkModes() {
	switch {
	case f.NewMode == modeSubmodule:
		f.flag(ByItself, "submodule: its contents come from another repository and are not shown")
	case f.NewMode == modeExecutable && f.OldMode != modeExecutable:
		f.flag(ByItself, "became executable")
	case f.NewMode == modeExecutable || f.OldMode == modeExecutable:
		f.flag(WhenUsed, "executable")
	}
	if f.Binary {
		f.flag(NotShown, "binary or over 10 MB, so its contents are not shown")
	}
}

// fold returns path in the form in which macOS's file systems compare paths. That
// is not only lower case: they take "ſ" for "s" and "ß" for "ss" too, so that
// ".vſcode" opens as ".vscode".
func fold(path string) string {
	if strings.IndexFunc(path, func(r rune) bool { return r >= utf8.RuneSelf }) < 0 {
		return strings.ToLower(path)
	}
	return norm.NFD.String(cases.Fold().String(norm.NFD.String(path)))
}

// prefixes calls visit with every folder that a file is in, and the file.
func prefixes(file string, visit func(string)) {
	for i := range len(file) {
		if file[i] == '/' {
			visit(file[:i])
		}
	}
	visit(file)
}

// checkTree flags the files that are only a danger because of what else is in the
// tree that they end up in.
func checkTree(ctx context.Context, repo git.Repo, tree string, files []File) error {
	// The spellings of what changed, for finding others that macOS takes for the
	// same path.
	spellings := map[string]map[string]bool{}
	for _, f := range files {
		if !f.deleted() {
			prefixes(f.Path, func(p string) { spellings[fold(p)] = map[string]bool{} })
		}
	}
	const head, other = 1, 2
	repoParts := map[string]int{} // what of a bare repository is in a folder

	var last string // folders of the file before, which need no second look
	err := repo.TreeFiles(ctx, tree, func(file string) {
		prefixes(file, func(p string) {
			if strings.HasPrefix(last, p+"/") {
				return
			}
			if s, ok := spellings[fold(p)]; ok {
				s[p] = true
			}
			switch dir := path.Dir(p); fold(path.Base(p)) {
			case "head":
				repoParts[dir] |= head
			case "config", "objects", "refs":
				repoParts[dir] |= other
			}
		})
		last = file
	})
	if err != nil {
		return err
	}

	for i := range files {
		f := &files[i]
		if f.deleted() {
			continue
		}
		prefixes(f.Path, func(p string) {
			// Not the top folder: its .git comes first.
			if repoParts[p] == head|other {
				f.flag(ByItself, "in %s, which git may take for a repository and run programs from its config", escape.Line(p))
			}
			if s := spellings[fold(p)]; len(s) > 1 {
				var others []string
				for o := range s {
					if o != p {
						others = append(others, escape.Line(o))
					}
				}
				slices.Sort(others)
				f.flag(ByItself, "macOS takes its path for the same as %s", strings.Join(others, ", "))
			}
		})
	}
	return nil
}

// checkContents flags files for what is in them.
func checkContents(ctx context.Context, repo git.Repo, files []File) error {
	var hashes []string
	var visits []func(io.Reader) error
	read := func(hash string, visit func(io.Reader) error) {
		hashes = append(hashes, hash)
		visits = append(visits, visit)
	}
	for i := range files {
		f := &files[i]
		switch {
		case f.NewMode == modeSymlink:
			read(f.NewHash, func(r io.Reader) error {
				target, err := io.ReadAll(io.LimitReader(r, maxRead))
				f.flag(ByItself, "symlink to %s", describeTarget(f.Path, string(target)))
				return err
			})
		case isFile(f.NewMode) && !f.Binary:
			var before bool
			if isFile(f.OldMode) {
				read(f.OldHash, func(r io.Reader) error {
					before = isScript(r)
					return nil
				})
			}
			read(f.NewHash, func(r io.Reader) error {
				if isScript(r) && !before {
					f.flag(WhenUsed, "script")
				}
				return nil
			})
		}
		if fold(path.Base(f.Path)) == "package.json" && isFile(f.NewMode) && !f.Binary {
			var before map[string]string
			if isFile(f.OldMode) {
				read(f.OldHash, func(r io.Reader) error {
					before = installScripts(r)
					return nil
				})
			}
			read(f.NewHash, func(r io.Reader) error {
				after := installScripts(r)
				for _, name := range installScriptNames {
					if after[name] != "" && after[name] != before[name] {
						f.flag(ByItself, "changes the %q script, which runs on install", name)
					}
				}
				return nil
			})
		}
	}
	return repo.Blobs(ctx, hashes, func(i int, r io.Reader) error { return visits[i](r) })
}

// isScript reports whether a file starts by naming the program to run it with.
func isScript(r io.Reader) bool {
	start := make([]byte, 2)
	n, _ := io.ReadFull(r, start)
	return n == 2 && string(start) == "#!"
}

func isFile(mode string) bool { return strings.HasPrefix(mode, "100") }

// describeTarget describes where a symlink at file points.
func describeTarget(file, target string) string {
	s := escape.Line(target)
	if clean := path.Join(path.Dir(file), target); path.IsAbs(target) || clean == ".." || strings.HasPrefix(clean, "../") {
		s += ", outside the repository"
	}
	return s
}

var installScriptNames = []string{"preinstall", "install", "postinstall", "prepublish", "preprepare", "prepare", "postprepare"}

// installScripts returns the scripts in a package.json, or none if it is not one.
func installScripts(r io.Reader) map[string]string {
	var pkg struct {
		Scripts map[string]any `json:"scripts"`
	}
	// npm would not run anything from a file that does not parse either.
	if json.NewDecoder(io.LimitReader(r, maxRead)).Decode(&pkg) != nil {
		return nil
	}
	scripts := map[string]string{}
	for name, script := range pkg.Scripts {
		scripts[name], _ = script.(string)
	}
	return scripts
}
