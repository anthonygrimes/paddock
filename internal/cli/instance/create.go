package instance

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/style"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

//go:embed paddock.yaml
var defaultTemplate []byte

type createOptions struct {
	template  string
	overwrite bool
	confirm   string // the name of the instance to overwrite, or "" to ask
	json      bool
	noInput   bool
}

type createResult struct {
	// Outcome is "created", or "replaced" when --overwrite deleted an
	// existing instance first.
	Outcome  string          `json:"outcome"`
	Template string          `json:"template"` // "built-in", "stdin" or the template's path
	Instance output.Instance `json:"instance"`
	Next     string          `json:"next"` // the command to run next
}

// creator is one run of the create command.
type creator struct {
	client     limaClient
	name       string // the instance to create
	isTerminal func(stream any) bool
	opts       createOptions
	canAsk     bool // whether there is someone to confirm
	stdin      io.Reader
	stdout     io.Writer
	stderr     io.Writer
}

func newCreateCommand(client limaClient, isTerminal func(stream any) bool) *cobra.Command {
	var opts createOptions
	cmd := &cobra.Command{
		Use:   "create [name]",
		Short: "Create an instance",
		Long: `Create an instance: a Lima VM for paddock to run projects in. Without a name,
that is the default instance, "paddock".

Names are up to 30 lowercase letters and digits, with single hyphens between
them. In limactl, the VM of an instance named "dev" is called "paddock-dev".

The VM is created from a built-in Debian 13 template unless --template names
one of your own. The VM is created but not started; run "paddock instance
start" to boot it.

The built-in template comes with git, Node.js LTS, Python, Go, Java LTS (Eclipse
Temurin), Maven, Gradle, Docker, Chromium, Claude Code and OpenCode. They are
downloaded and installed the first time the VM starts.

If an instance with that name already exists, create fails unless --overwrite
is given. --overwrite deletes the existing instance, even if it is running,
along with its disk and all data in it, and creates a new one in its place.
Other instances are not affected. This cannot be undone, so create first prints
what will be deleted, then asks you to type the instance's name. --confirm
<name> gives it up front and skips the question. With --json or --no-input, in
CI, or when stdin or stderr is not a terminal, create does not ask: it fails
unless --confirm is given.

limactl's own output is hidden; if create fails, it is shown under the error.

With --json, the outcome and the new instance's details are printed to
stdout as one JSON object, and errors are printed to stderr as JSON.`,
		Example: `  # Create the default instance from the built-in template
  paddock instance create

  # Create another instance, named "dev"
  paddock instance create dev

  # Replace the default instance with a fresh one, without being asked
  paddock instance create --overwrite --confirm paddock

  # Create it from your own Lima template (a file, or - for stdin)
  paddock instance create --template ./my-paddock.yaml

  # Create it and read its details as JSON
  paddock instance create --json | jq .instance`,
		Args: argcheck.Instance,
		RunE: func(cmd *cobra.Command, args []string) error {
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			c := creator{
				client:     client,
				name:       argcheck.InstanceFrom(args),
				isTerminal: isTerminal,
				opts:       opts,
				canAsk:     !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr),
				stdin:      stdin,
				stdout:     cmd.OutOrStdout(),
				stderr:     output.Progress(stderr, opts.json),
			}
			if err := checkConfirmFlag(cmd, c.name); err != nil {
				return err
			}
			return c.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.template, "template", "", "Lima template YAML to use instead of the built-in one (- reads stdin)")
	f.BoolVar(&opts.overwrite, "overwrite", false, "delete an existing instance of that name and create a new one")
	f.StringVar(&opts.confirm, "confirm", "", "overwrite without asking; `name` must be the instance's name")
	f.BoolVar(&opts.json, "json", false, "print the outcome and instance details as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if confirmation is needed")
	return cmd
}

func (c creator) run(ctx context.Context) error {
	// Check every precondition before mutating anything.
	if err := preflight.LimaVersion(ctx, c.client); err != nil {
		return err
	}
	exists, err := c.client.InstanceExists(ctx, c.name)
	if err != nil {
		return clierr.Unexpected(err, "could not check for an existing instance %q", c.name)
	}
	if exists && !c.opts.overwrite {
		return clierr.Conflict(nil, suggest.Instance("create", c.name, "--overwrite"),
			"instance %q already exists; choose another name, or replace it with --overwrite", c.name)
	}
	template, source, err := c.loadTemplate()
	if err != nil {
		return err
	}

	if exists {
		if err := c.deleteExisting(ctx, template, source); err != nil {
			return err
		}
	}

	style.Action(c.stderr, "Creating instance %q from %s template...", c.name, source)
	if err := c.client.Create(ctx, c.name, bytes.NewReader(template)); err != nil {
		rollbackErr := c.rollback(ctx)
		if ctx.Err() != nil {
			return errors.Join(context.Cause(ctx), rollbackErr)
		}
		err = errors.Join(err, rollbackErr)
		if c.opts.template != "" {
			// Most likely a mistake in the user's template, not in paddock.
			return clierr.Runtime(err, "", "could not create instance %q; check that the Lima template from %s is valid", c.name, source)
		}
		return clierr.Unexpected(err, "could not create instance %q", c.name)
	}

	// The instance exists now: failing to describe it must not fail create.
	inst, err := c.client.Instance(ctx, c.name)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		style.Warning(c.stderr, "created %s, but could not read its details: %v", c.name, err)
		inst = lima.Instance{Name: c.name}
	}

	if c.opts.json {
		outcome := "created"
		if exists {
			outcome = "replaced"
		}
		return output.WriteJSON(c.stdout, createResult{
			Outcome:  outcome,
			Template: source,
			Instance: output.NewInstance(inst),
			Next:     suggest.Instance("start", c.name),
		})
	}
	if _, err := fmt.Fprintln(c.stdout, summary(inst)); err != nil {
		return err
	}
	if c.isTerminal(c.stderr) {
		style.Hint(c.stderr, "run %q to boot it", suggest.Instance("start", c.name))
	}
	return nil
}

// deleteExisting deletes the existing instance, once it is sure that the template
// to replace it with is valid and that the user wants to.
func (c creator) deleteExisting(ctx context.Context, template []byte, source string) error {
	if c.opts.template != "" {
		if err := c.client.Validate(ctx, bytes.NewReader(template)); err != nil {
			var cmdErr *lima.CommandError
			if errors.As(err, &cmdErr) {
				return clierr.Usage(err, "", "the Lima template from %s is not valid; the existing instance was kept", source)
			}
			return clierr.Unexpected(err, "could not check the Lima template from %s; the existing instance was kept", source)
		}
	}

	// The details are only for the warning: carry on without them.
	inst, err := c.client.Instance(ctx, c.name)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		inst = lima.Instance{Name: c.name}
	}
	_, _ = fmt.Fprint(c.stderr, deletionWarning(inst))
	if c.opts.confirm == "" {
		if err := c.confirm(ctx); err != nil {
			return err
		}
	}

	style.Action(c.stderr, "Deleting existing instance %q...", c.name)
	if err := c.client.Delete(ctx, c.name); err != nil {
		return clierr.Unexpected(err, "could not delete the existing instance %q", c.name)
	}
	return nil
}

// confirm returns nil only if the user types the existing instance's name.
func (c creator) confirm(ctx context.Context) error {
	flags := []string{"--overwrite", "--confirm", c.name}
	if c.opts.template != "" {
		flags = append(flags, "--template", "<path>")
	}
	refused := clierr.Usage(nil, suggest.Instance("create", c.name, flags...),
		"refusing to delete the existing instance %q without confirmation: pass --confirm %s", c.name, c.name)
	cancelled := clierr.Conflict(nil, "", "cancelled: the existing instance %q was kept", c.name)
	return prompt.Require(c.canAsk, refused, cancelled, func() (bool, error) {
		return prompt.ConfirmName(ctx, c.stdin, c.stderr, c.name)
	})
}

// summary is the one-line human report of a created instance, e.g.
// `Created instance "paddock": 4 CPUs, 8 GiB memory, 40 GiB disk (vz, aarch64)`.
func summary(i lima.Instance) string {
	line := fmt.Sprintf("Created instance %q", i.Name)
	if i.CPUs == 0 && i.Memory == 0 && i.Disk == 0 {
		return line // details unavailable
	}
	line += fmt.Sprintf(": %d CPUs, %s memory, %s disk", i.CPUs, formatBytes(i.Memory), formatBytes(i.Disk))
	if i.VMType != "" && i.Arch != "" {
		line += fmt.Sprintf(" (%s, %s)", i.VMType, i.Arch)
	}
	return line
}

// formatBytes renders n in GiB, or MiB below 1 GiB, dropping a ".0".
func formatBytes(n int64) string {
	const mib, gib = 1 << 20, 1 << 30
	v, unit := float64(n)/gib, "GiB"
	if n < gib {
		v, unit = float64(n)/mib, "MiB"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + " " + unit
}

// loadTemplate returns the template to use, unchecked, and where it came from.
func (c creator) loadTemplate() ([]byte, string, error) {
	path := c.opts.template
	switch path {
	case "":
		return defaultTemplate, "built-in", nil
	case "-":
		if c.isTerminal(c.stdin) {
			return nil, "", clierr.Usage(nil, "cat my-paddock.yaml | "+suggest.Instance("create", c.name, "--template", "-"), "--template - reads the template from stdin, but stdin is a terminal")
		}
		data, err := io.ReadAll(c.stdin)
		if err != nil {
			return nil, "", clierr.Runtime(err, "", "could not read the Lima template from stdin")
		}
		return c.nonEmpty(data, "stdin")
	}

	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, "", clierr.NotFound(nil, suggest.Instance("create", c.name, "--template", "<path>"), "Lima template %q does not exist", path)
	case errors.Is(err, os.ErrPermission):
		return nil, "", clierr.Permission(err, "", "no permission to read Lima template %q", path)
	case err != nil:
		return nil, "", clierr.Runtime(err, "", "could not read Lima template %q", path)
	}
	return c.nonEmpty(data, path)
}

func (c creator) nonEmpty(data []byte, source string) ([]byte, string, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, "", clierr.Usage(nil, suggest.Instance("create", c.name, "--template", "<path>"), "Lima template from %s is empty", source)
	}
	return data, source, nil
}

// rollback removes an instance that a failed create left behind, even if ctx is
// cancelled.
func (c creator) rollback(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	exists, err := c.client.InstanceExists(ctx, c.name)
	if err != nil {
		return fmt.Errorf("could not check for a partly created instance: %w", err)
	}
	if !exists {
		return nil
	}
	if err := c.client.Delete(ctx, c.name); err != nil {
		return fmt.Errorf("could not remove the partly created instance, so run %q: %w", suggest.Instance("destroy", c.name), err)
	}
	_, _ = fmt.Fprintln(c.stderr, "Removed the partly created instance")
	return nil
}
