package instance

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/anthonygrimes/paddock/internal/provision"
	"github.com/charmbracelet/x/ansi"
)

// driver fills in a form one key at a time, without a terminal.
type driver struct {
	t *testing.T
	f *createForm
}

func newDriver(t *testing.T, l limits) *driver {
	d := &driver{t: t, f: newForm("dev", l, func(name string) error {
		if name == "taken" {
			return errors.New("already exists")
		}
		return nil
	})}
	d.f.form.SubmitCmd, d.f.form.CancelCmd = tea.Quit, tea.Interrupt
	d.run(d.f.form.Init())
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	return d
}

func (d *driver) send(msg tea.Msg) {
	_, cmd := d.f.form.Update(msg)
	d.run(cmd)
}

// run runs cmd and what follows from it, but does not wait for the cursor to blink.
func (d *driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-time.After(100 * time.Millisecond):
	case msg := <-done:
		// Both batches and sequences, whose type is not exported, are lists.
		if v := reflect.ValueOf(msg); v.IsValid() && v.Type().ConvertibleTo(reflect.TypeFor[[]tea.Cmd]()) {
			for _, cmd := range v.Convert(reflect.TypeFor[[]tea.Cmd]()).Interface().([]tea.Cmd) {
				d.run(cmd)
			}
		} else if msg != nil {
			d.send(msg)
		}
	}
}

func (d *driver) press(codes ...rune) {
	for _, code := range codes {
		msg := tea.KeyPressMsg{Code: code}
		if code >= ' ' && code < 0x7f {
			msg.Text = string(code)
		}
		d.send(msg)
	}
}

// replace types text over what is in an input.
func (d *driver) replace(text string) {
	d.press(slices.Repeat([]rune{tea.KeyBackspace}, 6)...)
	d.press([]rune(text)...)
}

func (d *driver) see(want string) {
	d.t.Helper()
	if view := ansi.Strip(d.f.form.View()); !strings.Contains(view, want) {
		d.t.Fatalf("the form shows\n%s\nwant %q in it", view, want)
	}
}

func (d *driver) completed(want bool) {
	d.t.Helper()
	if got := d.f.form.State == huh.StateCompleted; got != want {
		d.t.Fatalf("completed = %v, want %v; the form shows\n%s", got, want, ansi.Strip(d.f.form.View()))
	}
}

var bigHost = limits{cpus: 10, memoryGiB: 32}

func TestFormDefaults(t *testing.T) {
	d := newDriver(t, bigHost)
	for _, page := range []string{`Create instance "dev"`, "Languages", "Build tools", "AI tooling", "Containers and browsers", "Summary"} {
		d.see(page)
		for _, tool := range provision.Tools(provision.Category(page)) {
			d.see(tool.Label)
		}
		if page == "Summary" {
			for line := range strings.Lines(provision.Default().Describe()) {
				d.see(strings.TrimSpace(line))
			}
		}
		d.press(tea.KeyEnter)
		if page == `Create instance "dev"` {
			d.press(tea.KeyEnter, tea.KeyEnter)
		}
	}
	d.press(tea.KeyEnter) // the summary has two fields
	d.completed(true)
	if got, want := d.f.answers(), (answers{config: provision.Default()}); !d.f.Create || !reflect.DeepEqual(got, want) {
		t.Errorf("answers = %+v (create %v), want %+v", got, d.f.Create, want)
	}
}

func TestFormChoices(t *testing.T) {
	d := newDriver(t, bigHost)
	d.replace("2")
	d.press(tea.KeyEnter)
	d.replace("32")
	d.press(tea.KeyEnter)
	d.see("use at most 31, to leave some for this host")
	d.replace("6")
	d.press(tea.KeyEnter)
	d.replace("x")
	d.press(tea.KeyEnter)
	d.see("enter a whole number")
	d.replace("25")
	d.press(tea.KeyEnter)

	// Leave Java out, the last one, which takes the build tools with it.
	d.see("Languages")
	d.press(tea.KeyDown, tea.KeyDown, tea.KeyDown, ' ', tea.KeyEnter)
	d.see("AI tooling")
	d.press(tea.KeyDown, tea.KeyDown, ' ', tea.KeyEnter) // Codex
	d.see("Containers and browsers")
	d.press(' ', tea.KeyEnter) // not Docker

	d.see("2 CPUs, 6 GiB memory, 25 GiB disk")
	d.see("Languages: Node.js, Python, Go  ") // padding, so no Java
	d.see("AI tooling: Claude Code, OpenCode, Codex")
	d.see("Containers and browsers: Chromium")
	d.press([]rune("taken")...)
	d.press(tea.KeyEnter)
	d.see("already exists")
	d.replace("mine")
	d.press(tea.KeyEnter, tea.KeyEnter)
	d.completed(true)

	want := answers{saveAs: "mine", config: provision.Config{
		CPUs: 2, MemoryGiB: 6, DiskGiB: 25,
		Tools: []string{"node", "python", "go", "claude-code", "opencode", "codex", "chromium"},
	}}
	if got := d.f.answers(); !reflect.DeepEqual(got, want) {
		t.Errorf("answers = %+v, want %+v", got, want)
	}
	if err := d.f.config().Validate(); err != nil {
		t.Errorf("the form let through what is not valid: %v", err)
	}
}

func TestFormArrowKeys(t *testing.T) {
	d := newDriver(t, bigHost)
	if view := ansi.Strip(d.f.form.View()); !strings.Contains(view, "↓/enter next") || strings.Contains(view, "back") || strings.Contains(view, "submit") {
		t.Errorf("the first field shows\n%s\nwant only the key for the next one", view)
	}
	d.press(tea.KeyUp) // there is nothing above
	d.replace("2")
	d.press(tea.KeyDown)
	d.replace("99")
	d.press(tea.KeyDown)
	d.see("use at most 31") // so it stays there
	d.replace("6")
	d.press(tea.KeyDown, tea.KeyDown, tea.KeyDown) // the last two do not leave the page
	d.see(`Create instance "dev"`)
	d.replace("25")
	d.press(tea.KeyUp, tea.KeyUp)
	d.replace("3")
	d.press(tea.KeyEnter, tea.KeyEnter, tea.KeyEnter)
	d.see("Languages")
	d.press(slices.Repeat([]rune{tea.KeyEnter}, 4)...)

	d.see("3 CPUs, 6 GiB memory, 25 GiB disk")
	d.press(tea.KeyUp) // does not leave the page either
	d.press([]rune("min")...)
	d.press(tea.KeyDown, tea.KeyUp, 'e', tea.KeyDown, tea.KeyEnter)
	d.completed(true)
	if got := d.f.answers().saveAs; got != "mine" {
		t.Errorf("the preset is called %q, want \"mine\"", got)
	}
}

func TestFormCancel(t *testing.T) {
	d := newDriver(t, bigHost)
	d.press(slices.Repeat([]rune{tea.KeyEnter}, 8)...)
	d.see(`Create instance "dev"?`)
	d.press('n')
	d.completed(true)
	if d.f.Create {
		t.Error("the form creates the instance after Cancel")
	}

	d = newDriver(t, bigHost)
	d.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if d.f.form.State != huh.StateAborted {
		t.Error("Ctrl+C did not end the form")
	}
}

// TestFormFitsHost checks that what the form suggests passes its own checks.
func TestFormFitsHost(t *testing.T) {
	for _, l := range []limits{{}, {cpus: 2, memoryGiB: 8}, {cpus: 1, memoryGiB: 2}, bigHost} {
		c := l.fit(provision.Default())
		if err := c.Validate(); err != nil || l.cpus > 0 && c.CPUs > l.cpus || l.memoryGiB > 0 && c.MemoryGiB >= l.memoryGiB {
			t.Errorf("a host with %+v is suggested %+v (%v)", l, c, err)
		}
	}
}
