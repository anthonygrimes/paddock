package argcheck

import (
	"errors"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/spf13/cobra"
)

// newTree returns a parent command and its one subcommand.
func newTree() (parent, child *cobra.Command) {
	parent = &cobra.Command{Use: "paddock", SuggestionsMinimumDistance: 2}
	child = &cobra.Command{Use: "start", Run: func(*cobra.Command, []string) {}}
	parent.AddCommand(child)
	return parent, child
}

func TestArgs(t *testing.T) {
	parent, child := newTree()
	for _, tc := range []struct {
		name    string
		check   cobra.PositionalArgs
		cmd     *cobra.Command
		args    []string
		wantMsg string // empty if args are valid
		wantRun string
	}{
		{name: "None without args", check: None, cmd: child},
		{
			name:    "None with args",
			check:   None,
			cmd:     child,
			args:    []string{"a", "b"},
			wantMsg: `start takes no arguments, got "a b"`,
			wantRun: "paddock start --help",
		},
		{name: "Subcommand without args", check: Subcommand, cmd: parent},
		{
			name:    "Subcommand with typo",
			check:   Subcommand,
			cmd:     parent,
			args:    []string{"strat"},
			wantMsg: `unknown command "strat" for "paddock"; did you mean "start"?`,
			wantRun: "paddock --help",
		},
		{
			name:    "Subcommand with no close match",
			check:   Subcommand,
			cmd:     parent,
			args:    []string{"zzzzzz"},
			wantMsg: `unknown command "zzzzzz" for "paddock"`,
			wantRun: "paddock --help",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check(tc.cmd, tc.args)
			if tc.wantMsg == "" {
				if err != nil {
					t.Fatalf("check(%q) = %v, want nil", tc.args, err)
				}
				return
			}
			var e *clierr.Error
			if !errors.As(err, &e) {
				t.Fatalf("check(%q) = %#v, want a *clierr.Error", tc.args, err)
			}
			if e.Code != clierr.ExitUsage || e.Msg != tc.wantMsg || e.Run != tc.wantRun {
				t.Errorf("check(%q) = %#v, want code %d, message %q and run %q", tc.args, e, clierr.ExitUsage, tc.wantMsg, tc.wantRun)
			}
		})
	}
}

func TestInstance(t *testing.T) {
	_, cmd := newTree()
	const help = "paddock start --help"
	for _, tc := range []struct {
		args     []string
		wantName string
		wantRun  string // empty if args are valid
	}{
		{args: nil, wantName: "paddock"},
		{args: []string{"paddock"}, wantName: "paddock"},
		{args: []string{"dev"}, wantName: "dev"},
		{args: []string{""}, wantRun: help},
		{args: []string{"Dev"}, wantRun: help},
		{args: []string{"paddock-dev"}, wantRun: "paddock start dev"},
		{args: []string{"paddock-paddock-dev"}, wantRun: help},
		{args: []string{"a", "b"}, wantRun: help},
	} {
		err := Instance(cmd, tc.args)
		if tc.wantRun == "" {
			if got := InstanceFrom(tc.args); err != nil || got != tc.wantName {
				t.Errorf("Instance(%q) = %v and InstanceFrom gives %q, want nil and %q", tc.args, err, got, tc.wantName)
			}
			continue
		}
		var e *clierr.Error
		if !errors.As(err, &e) || e.Code != clierr.ExitUsage || e.Run != tc.wantRun {
			t.Errorf("Instance(%q) = %#v, want a usage error with run %q", tc.args, err, tc.wantRun)
		}
	}
}
