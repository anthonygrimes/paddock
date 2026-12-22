package prompt

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestConfirmName(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  bool
	}{
		{name: "the name", input: "paddock\n", want: true},
		{name: "spaces", input: " paddock \n", want: true},
		{name: "no trailing newline", input: "paddock", want: true},
		{name: "capitals", input: "Paddock\n"},
		{name: "part of the name", input: "pad\n"},
		{name: "yes", input: "yes\n"},
		{name: "empty line", input: "\n"},
		{name: "end of file", input: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr strings.Builder
			got, err := ConfirmName(context.Background(), strings.NewReader(tc.input), &stderr, "paddock")
			if err != nil || got != tc.want {
				t.Errorf("ConfirmName(%q) = %v, %v, want %v, nil", tc.input, got, err, tc.want)
			}
			if !strings.HasPrefix(stderr.String(), `Type "paddock" to confirm: `) {
				t.Errorf("ConfirmName(%q) wrote %q, want the question", tc.input, stderr.String())
			}
		})
	}
}

func TestConfirmNameCancelled(t *testing.T) {
	stdin, w := io.Pipe() // blocks: nobody answers
	defer func() { _ = w.Close() }()
	cause := errors.New("interrupted")
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(cause)
	got, err := ConfirmName(ctx, stdin, io.Discard, "paddock")
	if got || !errors.Is(err, cause) {
		t.Errorf("ConfirmName(cancelled) = %v, %v, want false, %v", got, err, cause)
	}
}

func TestConfirm(t *testing.T) {
	for input, want := range map[string]bool{
		"y\n": true, "Y\n": true, "yes\n": true, " y \n": true,
		"n\n": false, "\n": false, "": false, "yep\n": false,
	} {
		var stderr strings.Builder
		got, err := Confirm(context.Background(), strings.NewReader(input), &stderr, "Sure?")
		if err != nil || got != want {
			t.Errorf("Confirm(%q) = %v, %v, want %v, nil", input, got, err, want)
		}
		if !strings.HasPrefix(stderr.String(), "Sure? [y/N] ") {
			t.Errorf("Confirm(%q) wrote %q, want the question", input, stderr.String())
		}
	}
}

func TestInteractive(t *testing.T) {
	stdin, stderr := strings.NewReader(""), new(strings.Builder)
	for _, tc := range []struct {
		name      string
		ci        string
		terminals []any
		want      bool
	}{
		{name: "both terminals", terminals: []any{stdin, stderr}, want: true},
		{name: "stdin only", terminals: []any{stdin}},
		{name: "stderr only", terminals: []any{stderr}},
		{name: "CI", ci: "true", terminals: []any{stdin, stderr}},
		{name: "CI=false", ci: "false", terminals: []any{stdin, stderr}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI", tc.ci)
			isTerminal := func(stream any) bool {
				for _, s := range tc.terminals {
					if s == stream {
						return true
					}
				}
				return false
			}
			if got := Interactive(isTerminal, stdin, stderr); got != tc.want {
				t.Errorf("Interactive() = %v, want %v", got, tc.want)
			}
		})
	}
}
