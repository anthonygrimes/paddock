package git

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// EmptyTree returns the name of the tree with nothing in it.
func (r Repo) EmptyTree(ctx context.Context) (string, error) {
	return r.run(ctx, "hash-object", "-w", "-t", "tree", "--stdin")
}

// diffArgs make diffs that depend on nothing but the two trees: attributes, which
// could mark a file as binary, come from the empty tree, and no program of the
// user's is run.
func diffArgs(emptyTree string) []string {
	return []string{"--attr-source=" + emptyTree, "diff-tree", "-r", "-M", "-l1000", "--no-ext-diff", "--no-textconv", "--no-color", "--no-abbrev"}
}

// DiffFiles writes the files that differ between two trees to w, as git's --raw
// and then --numstat, both with -z.
func (r Repo) DiffFiles(ctx context.Context, emptyTree, from, to string, w io.Writer) error {
	return r.start(ctx, nil, w, append(diffArgs(emptyTree), "-z", "--raw", "--numstat", from, to, "--")...)
}

// Patch writes the difference between two trees to w, for the files at paths or
// for all files if there are none.
func (r Repo) Patch(ctx context.Context, emptyTree, from, to string, paths []string, w io.Writer) error {
	args := append(diffArgs(emptyTree), "-p", from, to, "--")
	for _, path := range paths {
		args = append(args, ":(literal)"+path)
	}
	return r.start(ctx, nil, w, args...)
}

// TreeFiles calls visit with the path of every file in a tree.
func (r Repo) TreeFiles(ctx context.Context, tree string, visit func(path string)) error {
	return r.stream(ctx, nil, func(out *bufio.Reader) error {
		for {
			path, err := out.ReadString(0)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			visit(path[:len(path)-1])
		}
	}, "ls-tree", "-r", "-z", "--name-only", tree)
}

// Blobs calls visit with the contents of each of the blobs called hashes, in
// order. visit need not read them to the end.
func (r Repo) Blobs(ctx context.Context, hashes []string, visit func(i int, contents io.Reader) error) error {
	if len(hashes) == 0 {
		return nil
	}
	return r.stream(ctx, strings.NewReader(strings.Join(hashes, "\n")+"\n"), func(out *bufio.Reader) error {
		for i, hash := range hashes {
			header, err := out.ReadString('\n')
			if err != nil {
				return err
			}
			f := strings.Fields(header)
			if len(f) != 3 || f[0] != hash || f[1] != "blob" {
				return fmt.Errorf("git has no blob %s", hash)
			}
			size, err := strconv.ParseInt(f[2], 10, 64)
			if err != nil {
				return err
			}
			contents := io.LimitReader(out, size)
			if err := visit(i, contents); err != nil {
				return err
			}
			if _, err := io.Copy(io.Discard, contents); err != nil {
				return err
			}
			if _, err := out.Discard(1); err != nil { // the newline after it
				return err
			}
		}
		return nil
	}, "cat-file", "--batch")
}

// stream runs git and has read read what it prints.
func (r Repo) stream(ctx context.Context, stdin io.Reader, read func(*bufio.Reader) error, args ...string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := r.start(ctx, stdin, pw, args...)
		pw.CloseWithError(err) // io.EOF if nil
		done <- err
	}()
	err := read(bufio.NewReaderSize(pr, 64<<10))
	pr.CloseWithError(errors.New("no longer read"))
	if err != nil {
		cancel()
	}
	gitErr := <-done
	if err != nil {
		return err
	}
	return gitErr
}
