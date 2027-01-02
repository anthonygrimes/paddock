package instance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/anthonygrimes/paddock/internal/cli/argcheck"
	"github.com/anthonygrimes/paddock/internal/cli/complete"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/preflight"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/prompt"
	"github.com/anthonygrimes/paddock/internal/provision"
	"github.com/anthonygrimes/paddock/internal/suggest"
	"github.com/spf13/cobra"
)

type createOptions struct {
	template  string
	preset    string
	overwrite bool
	confirm   string // the name of the instance to overwrite, or "" to ask
	json      bool
	noInput   bool
}

type createResult struct {
	// Outcome is "created", or "replaced" when --overwrite deleted an
	// existing instance first.
	Outcome  string          `json:"outcome"`
	Template string          `json:"template"`         // "preset", "stdin" or the template's path
	Preset   string          `json:"preset,omitempty"` // the preset's name, if there is one
	Instance output.Instance `json:"instance"`
	Next     string          `json:"next"` // the command to run next
}

// creator is one run of the create command.
type creator struct {
	client     limaClient
	name       string // the instance to create
	isTerminal func(stream any) bool
	ask        asker
	opts       createOptions
	canAsk     bool // whether there is someone to ask
	stdin      io.Reader
	stdout     io.Writer
	stderr     io.Writer
}

// limaTemplate is a template to create an instance from.
type limaTemplate struct {
	data   []byte
	source string // what is in createResult.Template
	from   string // where it came from, to follow "Creating instance", or ""
	preset string // the preset it was made from or saved as, or ""
}

func newCreateCommand(client limaClient, isTerminal func(stream any) bool, ask asker) *cobra.Command {
	var opts createOptions
	cmd := &cobra.Command{
		Use:   "create [name]",
		Short: "Create an instance",
		Long: `Create an instance: a Lima VM for paddock to run projects in. Without a name,
that is the default instance, "paddock".

Names are up to 30 lowercase letters and digits, with single hyphens between
them. In limactl, the VM of an instance named "dev" is called "paddock-dev".

create asks how large to make the VM and what to install in it: languages, build
tools, coding agents, Docker and Chromium. Press Enter on each page to accept
what is suggested. At the end, it offers to save your answers as a preset, which
--preset uses next time instead of asking.

--template names a Lima template of your own to use instead, and nothing is asked
either. With --json or --no-input, or without a terminal, create cannot ask, so
it fails unless one of the two is given.

The VM is created but not started; run "paddock instance start" to boot it. What
you chose is downloaded and installed the first time it starts.

If an instance with that name already exists, create fails unless --overwrite
is given. --overwrite deletes the existing instance, even if it is running,
along with its disk and all data in it, and creates a new one in its place.
Other instances are not affected. This cannot be undone, so create first prints
what will be deleted, then asks you to type the instance's name. --confirm
<name> gives it up front and skips the question. With --json or --no-input, or
without a terminal, create does not ask: it fails unless --confirm is given.

limactl's own output is hidden; if create fails, it is shown under the error.

With --json, the outcome and the new instance's details are printed to
stdout as one JSON object, and errors are printed to stderr as JSON.`,
		Example: `  # Choose what to install, then create the default instance
  paddock instance create

  # Create another instance, named "dev"
  paddock instance create dev

  # Create it from the preset named "web", without being asked anything
  paddock instance create --preset web

  # Replace the default instance with a fresh one, without being asked
  paddock instance create --preset web --overwrite --confirm paddock

  # Create it from your own Lima template (a file, or - for stdin)
  paddock instance create --template ./my-paddock.yaml

  # Create it and read its details as JSON
  paddock instance create --preset web --json | jq .instance`,
		Args: argcheck.Instance,
		RunE: func(cmd *cobra.Command, args []string) error {
			stdin, stderr := cmd.InOrStdin(), cmd.ErrOrStderr()
			c := creator{
				client:     client,
				name:       argcheck.InstanceFrom(args),
				isTerminal: isTerminal,
				ask:        ask,
				opts:       opts,
				canAsk:     !opts.json && !opts.noInput && prompt.Interactive(isTerminal, stdin, stderr),
				stdin:      stdin,
				stdout:     cmd.OutOrStdout(),
				stderr:     output.Progress(stderr, opts.json),
			}
			if err := checkConfirmFlag(cmd, c.name); err != nil {
				return err
			}
			if err := checkTemplateFlags(cmd); err != nil {
				return err
			}
			return c.run(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.template, "template", "", "Lima template YAML to use instead of asking (- reads stdin)")
	f.StringVar(&opts.preset, "preset", "", "the `name` of a preset to use instead of asking")
	f.BoolVar(&opts.overwrite, "overwrite", false, "delete an existing instance of that name and create a new one")
	f.StringVar(&opts.confirm, "confirm", "", "overwrite without asking; `name` must be the instance's name")
	f.BoolVar(&opts.json, "json", false, "print the outcome and instance details as JSON")
	f.BoolVar(&opts.noInput, "no-input", false, "do not ask anything; fail if an answer is needed")
	complete.PresetFlag(cmd)
	return cmd
}

// checkTemplateFlags returns a usage error if cmd's --template and --preset make no
// sense.
func checkTemplateFlags(cmd *cobra.Command) error {
	help := cmd.CommandPath() + " --help"
	template, preset := cmd.Flags().Lookup("template"), cmd.Flags().Lookup("preset")
	if template.Changed && preset.Changed {
		return clierr.Usage(nil, help, "--template and --preset cannot be used together")
	}
	if template.Changed && template.Value.String() == "" {
		// It may be an unset variable in a script.
		return clierr.Usage(nil, help, "the path of the Lima template is empty")
	}
	if preset.Changed {
		return argcheck.PresetName(cmd, preset.Value.String())
	}
	return nil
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
	template, err := c.loadTemplate(ctx)
	if err != nil {
		return err
	}

	if exists {
		if err := c.deleteExisting(ctx, template); err != nil {
			return err
		}
	}

	output.Action(c.stderr, "Creating instance %q%s...", c.name, template.from)
	if err := c.client.Create(ctx, c.name, bytes.NewReader(template.data)); err != nil {
		rollbackErr := c.rollback(ctx)
		if ctx.Err() != nil {
			return errors.Join(context.Cause(ctx), rollbackErr)
		}
		err = errors.Join(err, rollbackErr)
		if c.opts.template != "" {
			// Most likely a mistake in the user's template, not in paddock.
			return clierr.Runtime(err, "", "could not create instance %q; check that the Lima template from %s is valid", c.name, template.source)
		}
		return clierr.Unexpected(err, "could not create instance %q", c.name)
	}

	// The instance exists now: failing to describe it must not fail create.
	inst, err := c.client.Instance(ctx, c.name)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		output.Warning(c.stderr, "created %s, but could not read its details: %v", c.name, err)
		inst = lima.Instance{Name: c.name}
	} else if template.preset != "" {
		if err := c.client.RecordPreset(inst, template.preset); err != nil {
			output.Warning(c.stderr, "could not note which preset %s was made from: %v", c.name, err)
		} else {
			inst.Preset = template.preset
		}
	}

	if c.opts.json {
		outcome := "created"
		if exists {
			outcome = "replaced"
		}
		return output.WriteJSON(c.stdout, createResult{
			Outcome:  outcome,
			Template: template.source,
			Preset:   template.preset,
			Instance: output.NewInstance(inst),
			Next:     suggest.Instance("start", c.name),
		})
	}
	if _, err := fmt.Fprintln(c.stdout, summary(inst)); err != nil {
		return err
	}
	if c.isTerminal(c.stderr) {
		output.Hint(c.stderr, "run %q to boot it", suggest.Instance("start", c.name))
	}
	return nil
}

// deleteExisting deletes the existing instance, once it is sure that the template
// to replace it with is valid and that the user wants to.
func (c creator) deleteExisting(ctx context.Context, template limaTemplate) error {
	if c.opts.template != "" {
		if err := c.client.Validate(ctx, bytes.NewReader(template.data)); err != nil {
			var cmdErr *lima.CommandError
			if errors.As(err, &cmdErr) {
				return clierr.Usage(err, "", "the Lima template from %s is not valid; the existing instance was kept", template.source)
			}
			return clierr.Unexpected(err, "could not check the Lima template from %s; the existing instance was kept", template.source)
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
	_, _ = fmt.Fprint(c.stderr, deletionWarning(c.stderr, inst))
	if c.opts.confirm == "" {
		if err := c.confirm(ctx); err != nil {
			return err
		}
	}

	output.Action(c.stderr, "Deleting existing instance %q...", c.name)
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
	if c.opts.preset != "" {
		flags = append(flags, "--preset", c.opts.preset)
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

// loadTemplate returns the template to use: the user's own, which is not checked,
// or one made from a preset or from what the user answers.
func (c creator) loadTemplate(ctx context.Context) (limaTemplate, error) {
	switch {
	case c.opts.template != "":
		return c.readTemplate()
	case c.opts.preset != "":
		config, err := c.loadPreset()
		if err != nil {
			return limaTemplate{}, err
		}
		t, err := render(config)
		t.source, t.preset = "preset", c.opts.preset
		t.from = fmt.Sprintf(" from preset %q", t.preset)
		return t, err
	case !c.canAsk:
		return limaTemplate{}, clierr.Usage(nil, suggest.Instance("create", c.name, "--preset", "<name>"),
			"cannot ask what to install without a terminal: pass --preset or --template")
	}

	a, err := c.ask(ctx, c.name, c.stdin, c.stderr)
	if err != nil {
		return limaTemplate{}, err
	}
	t, err := render(a.config)
	if err != nil || a.saveAs == "" {
		return t, err
	}
	// Save it before anything else can fail, so that the answers are not lost.
	store, err := preset.Open()
	if err == nil {
		err = store.Save(a.saveAs, a.config)
	}
	if err != nil {
		return limaTemplate{}, clierr.Runtime(err, "", "could not save preset %q; nothing was created", a.saveAs)
	}
	output.Action(c.stderr, "Saved preset %q", a.saveAs)
	output.Hint(c.stderr, "next time, run %q to skip the questions", suggest.Instance("create", c.name, "--preset", a.saveAs))
	t.preset = a.saveAs
	return t, nil
}

func render(config provision.Config) (limaTemplate, error) {
	data, err := provision.Render(config)
	if err != nil {
		return limaTemplate{}, clierr.Unexpected(err, "could not make a Lima template")
	}
	return limaTemplate{data: data}, nil
}

func (c creator) loadPreset() (provision.Config, error) {
	name := c.opts.preset
	store, err := preset.Open()
	if err != nil {
		return provision.Config{}, clierr.Runtime(err, "", "could not find the directory for presets")
	}
	config, err := store.Load(name)
	if errors.Is(err, preset.ErrNotFound) {
		return config, clierr.NotFound(nil, "paddock preset list", "preset %q does not exist", name)
	}
	if err != nil {
		return config, clierr.Runtime(err, suggest.Preset("remove", name), "could not read preset %q; fix its file or remove it", name)
	}
	return config, nil
}

// readTemplate returns the user's own template.
func (c creator) readTemplate() (limaTemplate, error) {
	path := c.opts.template
	if path == "-" {
		if c.isTerminal(c.stdin) {
			return limaTemplate{}, clierr.Usage(nil, "cat my-paddock.yaml | "+suggest.Instance("create", c.name, "--template", "-"), "--template - reads the template from stdin, but stdin is a terminal")
		}
		data, err := io.ReadAll(c.stdin)
		if err != nil {
			return limaTemplate{}, clierr.Runtime(err, "", "could not read the Lima template from stdin")
		}
		return c.nonEmpty(data, "stdin")
	}

	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return limaTemplate{}, clierr.NotFound(nil, suggest.Instance("create", c.name, "--template", "<path>"), "Lima template %q does not exist", path)
	case errors.Is(err, os.ErrPermission):
		return limaTemplate{}, clierr.Permission(err, "", "no permission to read Lima template %q", path)
	case err != nil:
		return limaTemplate{}, clierr.Runtime(err, "", "could not read Lima template %q", path)
	}
	return c.nonEmpty(data, path)
}

func (c creator) nonEmpty(data []byte, source string) (limaTemplate, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return limaTemplate{}, clierr.Usage(nil, suggest.Instance("create", c.name, "--template", "<path>"), "Lima template from %s is empty", source)
	}
	return limaTemplate{data: data, source: source, from: " from the Lima template in " + source}, nil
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
