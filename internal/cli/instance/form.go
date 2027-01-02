package instance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/host"
	"github.com/anthonygrimes/paddock/internal/preset"
	"github.com/anthonygrimes/paddock/internal/provision"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/charmbracelet/colorprofile"
)

// answers is what a user chose in the form.
type answers struct {
	config provision.Config
	saveAs string // the name of the preset to save it as, or ""
}

// asker asks the user for the configuration of the instance called name. It
// returns an error if they do not want to create it after all.
type asker func(ctx context.Context, name string, stdin io.Reader, stderr io.Writer) (answers, error)

// askForm is the [asker] that shows the form.
func askForm(ctx context.Context, name string, stdin io.Reader, stderr io.Writer) (answers, error) {
	memory, err := host.Host{}.Memory()
	if err != nil {
		memory = 0 // not known, so not checked
	}
	f := newForm(name, limits{cpus: runtime.NumCPU(), memoryGiB: int(memory >> 30)}, checkNewPreset)

	// paddock handles signals itself. This must come first: it drops options that
	// were set before.
	opts := []tea.ProgramOption{tea.WithoutSignalHandler()}
	if !term.ColorAllowed() {
		opts = append(opts, tea.WithColorProfile(colorprofile.ASCII))
	}
	err = f.form.WithProgramOptions(opts...).WithInput(stdin).WithOutput(stderr).RunWithContext(ctx)
	switch {
	case ctx.Err() != nil:
		return answers{}, context.Cause(ctx)
	case errors.Is(err, huh.ErrUserAborted):
		// The form reads Ctrl+C as a key, so there was no signal.
		return answers{}, &clierr.Error{Code: clierr.ExitInterrupted, Msg: "interrupted"}
	case err != nil:
		return answers{}, clierr.Unexpected(err, "could not show the form")
	case !f.Create:
		return answers{}, clierr.Conflict(nil, "", "cancelled: nothing was created")
	}
	return f.answers(), nil
}

// checkNewPreset returns an error unless a preset can be saved as name.
func checkNewPreset(name string) error {
	if !preset.Valid(name) {
		return errors.New(preset.Rule)
	}
	store, err := preset.Open()
	if err != nil {
		return err
	}
	exists, err := store.Exists(name)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("preset %q already exists; choose another name", name)
	}
	return nil
}

// limits are the most that an instance can have on this host. 0 means unknown.
type limits struct{ cpus, memoryGiB int }

// fit returns c with no more than what the host can spare.
func (l limits) fit(c provision.Config) provision.Config {
	if l.cpus > 0 {
		c.CPUs = min(c.CPUs, l.cpus)
	}
	if l.memoryGiB > 0 && c.MemoryGiB >= l.memoryGiB {
		c.MemoryGiB = max(1, l.memoryGiB/2)
	}
	return c
}

// createForm is the form and what was entered in it. Fields that the summary
// depends on are exported because huh only notices changes to those.
type createForm struct {
	form *huh.Form

	CPUs, Memory, Disk string
	Tools              map[provision.Category]*[]string

	saveAs string
	Create bool
}

func newForm(name string, l limits, checkName func(string) error) *createForm {
	defaults := l.fit(provision.Default())
	f := &createForm{
		CPUs:   strconv.Itoa(defaults.CPUs),
		Memory: strconv.Itoa(defaults.MemoryGiB),
		Disk:   strconv.Itoa(defaults.DiskGiB),
		Tools:  map[provision.Category]*[]string{},
		Create: true,
	}

	cpuHelp, memoryHelp := "How many of the host's processors it can use", "In GiB"
	if l.cpus > 0 {
		cpuHelp = fmt.Sprintf("This host has %d", l.cpus)
	}
	if l.memoryGiB > 0 {
		memoryHelp = fmt.Sprintf("In GiB; this host has %d", l.memoryGiB)
	}
	cpus := huh.NewInput().Title("CPUs").Description(cpuHelp).Value(&f.CPUs).
		Validate(wholeNumber(1, l.cpus, "this host has only %d"))
	memory := huh.NewInput().Title("Memory").Description(memoryHelp).Value(&f.Memory).
		// The VM must leave something for the host.
		Validate(wholeNumber(1, l.memoryGiB-1, "use at most %d, to leave some for this host"))
	disk := huh.NewInput().Title("Disk").Description("In GiB; it only takes up what the instance uses").Value(&f.Disk).
		Validate(wholeNumber(provision.MinDiskGiB, 0, ""))
	groups := []*huh.Group{huh.NewGroup(cpus, memory, disk).Title(fmt.Sprintf("Create instance %q", name))}
	for _, category := range provision.Categories {
		groups = append(groups, f.toolGroup(category, defaults))
	}
	saveAs := huh.NewInput().Title("Save as a preset").
		Description("A name to create more like it with --preset, or nothing").
		Value(&f.saveAs).
		Validate(func(s string) error {
			if s = strings.TrimSpace(s); s == "" {
				return nil
			}
			return checkName(s)
		})
	create := huh.NewConfirm().Title(fmt.Sprintf("Create instance %q?", name)).
		Affirmative("Create").Negative("Cancel").Value(&f.Create)
	groups = append(groups, huh.NewGroup(
		// Its height is set before its text is known: the sizes, a line for each
		// category, and an empty line on both sides.
		huh.NewNote().Height(len(provision.Categories)+3).
			DescriptionFunc(func() string { return f.config().Describe() }, f),
		saveAs,
		create,
	).Title("Summary"))
	f.form = huh.NewForm(groups...).WithTheme(huh.ThemeFunc(formTheme)).WithKeyMap(formKeys(false, false))

	// The arrow keys stay on the page, as they do in the lists of tools. This must
	// come after the form has set the keys of every field.
	cpus.WithKeyMap(formKeys(false, true))
	memory.WithKeyMap(formKeys(true, true))
	disk.WithKeyMap(formKeys(true, false))
	saveAs.WithKeyMap(formKeys(false, true))
	create.WithKeyMap(formKeys(true, false))
	// New keys are all enabled, even those that do nothing on the first or last field.
	f.form.UpdateFieldPositions()
	return f
}

// formTheme uses the terminal's own colors, as the rest of paddock does.
func formTheme(isDark bool) *huh.Styles {
	t := huh.ThemeBase16(isDark)
	// Its light text on a light background cannot be read in many color schemes.
	button := t.Focused.FocusedButton.Foreground(lipgloss.Black).Background(lipgloss.Cyan)
	t.Focused.FocusedButton, t.Blurred.FocusedButton = button, button
	return t
}

// formKeys returns the keys for a field. up and down are whether those arrow keys
// move to the field above and below it.
func formKeys(up, down bool) *huh.KeyMap {
	keys := huh.NewDefaultKeyMap()
	keys.MultiSelect.Toggle.SetHelp("space", "select")
	if up {
		for _, prev := range []*key.Binding{&keys.Input.Prev, &keys.Confirm.Prev} {
			prev.SetKeys("shift+tab", "up")
			prev.SetHelp("↑", "back")
		}
	}
	if down {
		keys.Input.Next.SetKeys("enter", "tab", "down")
		keys.Input.Next.SetHelp("↓/enter", "next")
	}
	return keys
}

// toolGroup returns the page for the tools in category. It is left out if none of
// them would work.
func (f *createForm) toolGroup(category provision.Category, defaults provision.Config) *huh.Group {
	selected := []string{}
	f.Tools[category] = &selected
	tools := provision.Tools(category)
	var options []huh.Option[string]
	for _, t := range tools {
		options = append(options, huh.NewOption(t.Label, t.ID).Selected(defaults.Has(t.ID)))
	}
	return huh.NewGroup(
		huh.NewMultiSelect[string]().Title(string(category)).
			Description("Space selects or leaves out, Enter continues").
			Options(options...).Filterable(false).Value(&selected).
			// Left to itself, huh hides the last two options.
			Height(len(options) + 2),
	).WithHideFunc(func() bool {
		for _, t := range tools {
			if f.works(t) {
				return false
			}
		}
		return true
	})
}

// works reports whether what t needs is selected.
func (f *createForm) works(t provision.Tool) bool {
	if t.Requires == "" {
		return true
	}
	for _, selected := range f.Tools {
		for _, id := range *selected {
			if id == t.Requires {
				return true
			}
		}
	}
	return false
}

// config returns what was entered. It is only valid once the form is completed.
func (f *createForm) config() provision.Config {
	number := func(s string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(s)) // the form has checked it
		return n
	}
	c := provision.Config{CPUs: number(f.CPUs), MemoryGiB: number(f.Memory), DiskGiB: number(f.Disk), Tools: []string{}}
	for _, category := range provision.Categories {
		for _, t := range provision.Tools(category) {
			for _, id := range *f.Tools[category] {
				// A page that was left out may still have tools selected.
				if id == t.ID && f.works(t) {
					c.Tools = append(c.Tools, id)
				}
			}
		}
	}
	return c
}

func (f *createForm) answers() answers {
	return answers{config: f.config(), saveAs: strings.TrimSpace(f.saveAs)}
}

// wholeNumber returns a check for a number from least to most, which has no limit
// if it is below 1. tooMuch is the error above it, with a verb for most.
func wholeNumber(least, most int, tooMuch string) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return errors.New("enter a whole number")
		}
		if n < least {
			return fmt.Errorf("use at least %d", least)
		}
		if most > 0 && n > most {
			return fmt.Errorf(tooMuch, most)
		}
		return nil
	}
}
