package pager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// install puts a script called less on PATH.
func install(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "less"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestShow(t *testing.T) {
	t.Setenv("LESSOPEN", "|evil %s")
	t.Setenv("LESS", "-X")
	install(t, `echo "$* [$LESS$LESSOPEN] $LESSSECURE"; cat`)
	var out strings.Builder
	hello := func(w io.Writer) error { _, err := io.WriteString(w, "hello\n"); return err }
	if err := Show(context.Background(), &out, io.Discard, hello); err != nil || out.String() != "-R -K [] 1\nhello\n" {
		t.Errorf("Show = %v and printed %q", err, &out)
	}

	want := errors.New("broken")
	if err := Show(context.Background(), io.Discard, io.Discard, func(io.Writer) error { return want }); !errors.Is(err, want) {
		t.Errorf("Show of what fails = %v, want %v", err, want)
	}

	t.Setenv("PATH", t.TempDir())
	out.Reset()
	if err := Show(context.Background(), &out, io.Discard, hello); err != nil || out.String() != "hello\n" {
		t.Errorf("Show without less = %v and printed %q", err, &out)
	}
}

// TestQuitEarly checks that leaving less before the end is not an error.
func TestQuitEarly(t *testing.T) {
	install(t, "head -n 1 >/dev/null")
	var writeErr error
	err := Show(context.Background(), io.Discard, io.Discard, func(w io.Writer) error {
		for range 1 << 20 {
			if _, writeErr = fmt.Fprintln(w, "a line of text"); writeErr != nil {
				return writeErr
			}
		}
		return nil
	})
	if err != nil || writeErr == nil {
		t.Errorf("Show = %v after a write failed with %v, want nil after an error", err, writeErr)
	}
}

func TestCancelled(t *testing.T) {
	install(t, "exec sleep 60")
	cause := errors.New("interrupted")
	ctx, cancel := context.WithCancelCause(context.Background())
	err := Show(ctx, io.Discard, io.Discard, func(io.Writer) error { cancel(cause); return nil })
	if !errors.Is(err, cause) {
		t.Errorf("cancelled Show = %v, want %v", err, cause)
	}
}
