package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/charmbracelet/x/ansi"
)

// screenDriver uses a review screen one key at a time, without a terminal.
type screenDriver struct {
	t           *testing.T
	m           *reviewScreen
	quit        bool
	interrupted bool
}

func drive(t *testing.T, m *reviewScreen, width, height int) *screenDriver {
	d := &screenDriver{t: t, m: m}
	m.delay = 0
	m.exec = func(c tea.ExecCommand, done tea.ExecCallback) tea.Cmd {
		return func() tea.Msg { return done(c.Run()) }
	}
	d.send(tea.WindowSizeMsg{Width: width, Height: height})
	return d
}

func (d *screenDriver) send(msg tea.Msg) {
	d.t.Helper()
	_, cmd := d.m.Update(msg)
	d.checkSize()
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.QuitMsg:
		d.quit = true
	case tea.InterruptMsg:
		d.interrupted = true
	default:
		d.send(msg)
	}
}

// checkSize checks that the screen is exactly as large as the terminal.
func (d *screenDriver) checkSize() {
	d.t.Helper()
	lines := strings.Split(d.m.render(), "\n")
	if len(lines) != d.m.height {
		d.t.Fatalf("the screen has %d lines, want %d:\n%s", len(lines), d.m.height, strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > d.m.width {
			d.t.Fatalf("a line is %d wide, want at most %d: %q", w, d.m.width, l)
		}
	}
}

var screenKeys = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown},
	"tab": {Code: tea.KeyTab}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"space": {Code: tea.KeySpace, Text: " "}, "ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
}

func (d *screenDriver) press(keys ...string) {
	d.t.Helper()
	for _, k := range keys {
		msg, ok := screenKeys[k]
		if !ok {
			msg = tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		}
		d.send(msg)
	}
}

func (d *screenDriver) view() string { return ansi.Strip(d.m.render()) }

func (d *screenDriver) see(wants ...string) {
	d.t.Helper()
	for _, want := range wants {
		if !strings.Contains(d.view(), want) {
			d.t.Errorf("the screen does not show %q:\n%s", want, d.view())
		}
	}
}

func (d *screenDriver) notSee(want string) {
	d.t.Helper()
	if strings.Contains(d.view(), want) {
		d.t.Errorf("the screen shows %q:\n%s", want, d.view())
	}
}

func (d *screenDriver) verdicts(want ...verdict) {
	d.t.Helper()
	if fmt.Sprint(d.m.verdicts) != fmt.Sprint(want) {
		d.t.Errorf("the verdicts are %v, want %v", d.m.verdicts, want)
	}
}

func testFiles(paths ...string) []review.File {
	files := make([]review.File, len(paths))
	for i, p := range paths {
		files[i].Path, files[i].Status, files[i].Added = p, "M", 1
	}
	return files
}

func testScreen(files []review.File) *reviewScreen {
	return newReviewScreen(context.Background(), reviewScreenOptions{
		title: "app ai/x · 1 commit", overview: "the commits\n", pull: "Pull 1 commit as paddock/ai/x?", files: files,
		patch: func(_ context.Context, f *review.File, w io.Writer) (bool, error) {
			_, err := fmt.Fprintf(w, "@@ -0,0 +1 @@\n\x1b[32m+changes to %s\x1b[m\n", escape.Line(f.Path))
			return false, err
		},
		page: func(context.Context, int) error { return nil },
	})
}

func TestScreenNavigation(t *testing.T) {
	d := drive(t, testScreen(testFiles("a.go", "b.go", "c.go")), 100, 24)
	d.see("the commits", "Files (3)", "> Overview", "• ", "0/3 accepted")
	d.press("up", "down")
	d.see("> •   M a.go", "+changes to a.go", "Files 1/3")
	d.press("down", "j", "down")
	d.see("+changes to c.go", "Files 3/3")
	d.press("home")
	d.see("the commits")
	d.press("end", "k")
	d.see("+changes to b.go")
	d.press("right", "down", "down")
	d.see("+changes to b.go") // the arrows scroll now
	d.press("left", "down")
	d.see("+changes to c.go")
	d.press("?")
	d.see("open in pager")
	d.press("home", "a")
	d.see("Select a file first.")
	d.verdicts(inReview, inReview, inReview)
}

func TestScreenVerdicts(t *testing.T) {
	d := drive(t, testScreen(testFiles("a.go", "b.go", "c.go")), 100, 24)
	d.press("down", "down", "a")
	d.see("✓   M b.go", "> •   M c.go", "1/3 accepted")
	d.press("r") // c, then around to a
	d.see("✗   M c.go", "> •   M a.go", "1 rejected")
	d.press("enter")
	d.see("Not finished: 1 file still in review")
	d.press("end", "u")
	d.verdicts(inReview, accepted, inReview)
	d.press("r", "A")
	d.verdicts(accepted, accepted, rejected)
	d.press("enter")
	d.see("You rejected:", "M c.go", "nothing will be pulled")
	d.press("n", "enter")
	if d.quit {
		t.Fatal("the screen closed without a yes")
	}
	d.press("y")
	if !d.quit || d.m.outcome != reviewRejected {
		t.Errorf("finishing = %v, %v, want a rejection", d.quit, d.m.outcome)
	}
}

func TestScreenLeaving(t *testing.T) {
	for _, tc := range []struct {
		name              string
		files             []review.File
		keys              []string
		quit, interrupted bool
		outcome           reviewOutcome
	}{
		{"accept", testFiles("a"), []string{"down", "a", "enter", "y"}, true, false, reviewAccepted},
		{"enter is not yes", testFiles("a"), []string{"down", "a", "enter", "enter"}, false, false, reviewQuit},
		{"quit", testFiles("a"), []string{"q"}, true, false, reviewQuit},
		{"quit asks", testFiles("a"), []string{"down", "a", "q"}, false, false, reviewQuit},
		{"quit after all", testFiles("a"), []string{"down", "a", "esc", "y"}, true, false, reviewQuit},
		{"no files", nil, []string{"down", "a", "r", "A", "o", "enter", "y"}, true, false, reviewAccepted},
		{"interrupt", testFiles("a"), []string{"down", "a", "ctrl+c"}, false, true, reviewQuit},
		{"interrupt a question", testFiles("a"), []string{"down", "a", "q", "ctrl+c"}, false, true, reviewQuit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := drive(t, testScreen(tc.files), 100, 24)
			d.press(tc.keys...)
			if d.quit != tc.quit || d.interrupted != tc.interrupted || d.m.outcome != tc.outcome {
				t.Errorf("quit %v, interrupted %v, outcome %v", d.quit, d.interrupted, d.m.outcome)
			}
		})
	}
}

func TestScreenUnopened(t *testing.T) {
	files := testFiles("danger.sh", "b.go", "c.go")
	files[0].Level, files[0].Reasons = review.WhenUsed, []string{"script"}
	d := drive(t, testScreen(files), 100, 24)
	d.see("! M danger.sh")
	d.press("end", "A")
	d.see("accepts 3 files, 2 of which you have not opened", "1 file that you have not opened can run code", "danger.sh +1 -0  [script]")
	d.press("n")
	d.verdicts(inReview, inReview, inReview)
	d.press("up", "up")
	d.see("Run or take effect when you install", "script")
	d.press("end", "A")
	d.verdicts(accepted, accepted, accepted) // all were opened
}

func TestScreenLoads(t *testing.T) {
	m := testScreen(testFiles("a", "b"))
	patch := "+x\n"
	var patchErr error
	m.patch = func(_ context.Context, _ *review.File, w io.Writer) (bool, error) {
		_, _ = io.WriteString(w, patch)
		return true, patchErr
	}
	d := drive(t, m, 100, 24)

	patchErr = errors.New("bad\x1b[2J")
	d.press("down")
	d.see(`Could not read the changes: bad\x1b[2J`)
	d.press("a")
	d.see("not been shown all changes")
	d.press("n")
	patchErr = nil
	d.press("down")
	d.see("Invisible characters")

	patch = strings.Repeat("+a line of text\n", maxPatch/10)
	d.press("up")
	d.see("Not all changes are shown")
	if last := m.content[len(m.content)-3]; last != "+a line of text" {
		t.Errorf("the last line shown is %q, want a whole one", last)
	}
	if m.opened[0] {
		t.Error("a file that was cut short counts as opened")
	}
	m.page = func(context.Context, int) error { return errors.New("no") }
	d.press("o")
	d.see("Could not show the changes: no")
	m.page = func(context.Context, int) error { return nil }
	m.hasPager = false
	d.press("o")
	if m.opened[0] {
		t.Error("a file counts as opened without a pager to open it in")
	}
	m.hasPager = true
	d.press("o", "a")
	d.verdicts(accepted, inReview)

	// What was asked for before the selection moved is not shown.
	m.choose(0)
	late := m.load
	m.choose(1)
	d.send(patchMsg{load: late, patch: "+late"})
	d.notSee("+late")
}

func TestScreenCancelsLoads(t *testing.T) {
	m := testScreen(testFiles("a", "b"))
	m.delay = time.Hour
	load := m.choose(0)
	m.choose(1)
	if msg := load(); msg != nil {
		t.Errorf("a cancelled load = %v, want nothing", msg)
	}
}

func TestScreenSizes(t *testing.T) {
	m := testScreen(testFiles(strings.Repeat("long/", 30)+"name.go", "b"))
	d := drive(t, m, 100, 24)
	d.see("…", "name.go")
	d.press("down")
	for _, size := range [][2]int{{100, 24}, {70, 12}, {69, 12}, {200, 60}, {40, 10}} {
		d.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
	}

	// With one pane, a file is only opened once its changes are in sight.
	d = drive(t, testScreen(testFiles("a", "b")), 50, 20)
	d.press("down")
	d.notSee("+changes")
	if d.m.opened[0] {
		t.Error("a file counts as opened while its changes are hidden")
	}
	d.press("tab")
	d.see("+changes to a")
	d.notSee("> ")
	if !d.m.opened[0] {
		t.Error("a file in sight does not count as opened")
	}
}

func TestScreenManyFiles(t *testing.T) {
	const n = 5000
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("f%04d.go", i)
	}
	files := testFiles(paths...)
	for i := range 100 {
		files[i].Level, files[i].Reasons = review.ByItself, []string{"hook"}
	}
	d := drive(t, testScreen(files), 100, 24)
	start := time.Now()
	for i := range n {
		d.press("down")
		if view := d.view(); !strings.Contains(view, "M "+paths[i]) || !strings.Contains(view, "+changes to "+paths[i]) {
			t.Fatalf("file %d cannot be reached:\n%s", i, view)
		}
	}
	t.Logf("%v for each file", time.Since(start)/n)
	d.see("Files 5000/5000")

	d = drive(t, testScreen(files), 100, 24)
	d.press("A")
	d.see("accepts 5000 files, 5000 of which", "f0000.go")
	d.press("end")
	d.see("f0099.go", "Accept anyway?")
	d.press("y")
	d.see("5000/5000 accepted")
}

// TestScreenHelp checks that the keys below the panes follow the focus, and that all
// of them fit in 80 columns.
func TestScreenHelp(t *testing.T) {
	d := drive(t, testScreen(testFiles("a.go", "b.go")), 80, 24)
	actions := "a accept • r reject • enter finish • q quit • u undo • A accept all • o pager"
	files := "↑/↓ select file • pgup/pgdn scroll changes • tab to changes • ? help"
	diff := "↑/↓ scroll • pgup/pgdn page • tab to files • ? help"
	d.see(files+"\n", actions)
	d.press("tab")
	d.see(diff+"\n", actions)
	d.notSee("select file")
	d.press("left")
	d.see(files)
	d.press("?")
	d.see("scroll changes down", "accept all")

	// A question does not move the changes, even at their end.
	m := testScreen(testFiles("a.go"))
	m.patch = func(_ context.Context, _ *review.File, w io.Writer) (bool, error) {
		_, err := io.WriteString(w, strings.Repeat("+x\n", 100))
		return false, err
	}
	d = drive(t, m, 80, 24)
	for _, toggle := range []string{"", "?"} {
		if toggle != "" {
			d.press(toggle)
		}
		d.press("down", "tab", "end", "a", "enter")
		d.see("y yes • n no")
		at := m.diff.YOffset()
		d.press("n")
		if m.diff.YOffset() != at || !m.diff.AtBottom() {
			t.Errorf("the question moved the changes from line %d to %d", at, m.diff.YOffset())
		}
		d.press("tab", "up", "u")
	}
}

// TestScreenPages checks that the selected file stays in sight when the list turns
// a page or the screen changes size.
func TestScreenPages(t *testing.T) {
	paths := make([]string, 60)
	for i := range paths {
		paths[i] = fmt.Sprintf("f%02d.go", i)
	}
	d := drive(t, testScreen(testFiles(paths...)), 100, 20)
	page := d.m.rows.Paginator.PerPage
	for range page - 1 {
		d.press("down")
	}
	d.see("> ", "Overview", "Files "+fmt.Sprint(page-1)+"/60")
	d.press("down")
	d.notSee("Overview")
	d.see("> •   M " + paths[page-1])
	d.press("up")
	d.see("Overview", "> •   M "+paths[page-2])
	d.press("end")
	d.see("> •   M f59.go")
	for _, height := range []int{9, 40, 13, 70, 20} {
		d.send(tea.WindowSizeMsg{Width: 100, Height: height})
		d.see("> •   M f59.go", "Files 60/60")
	}
}

// TestScreenHostile checks that what comes from the VM cannot draw on the screen
// or be out of sight.
func TestScreenHostile(t *testing.T) {
	files := testFiles("esc\x1b[2J\u202e\n\t.go")
	m := testScreen(files)
	m.patch = func(_ context.Context, _ *review.File, w io.Writer) (bool, error) {
		esc := escape.NewWriter(review.NewColorWriter(w))
		_, err := io.WriteString(esc, "@@ -0,0 +1,2 @@\n+\x1b[2J\u202e\thi\r\n+"+strings.Repeat(" ", 300)+"evil()\n")
		return esc.Invisible(), err
	}
	d := drive(t, m, 100, 30)
	d.press("down")
	d.see(`esc\x1b[2J\u202e\n    .go`, `+\x1b[2J\u202e    hi\x0d`, "evil()")
	for _, bad := range []string{"\x1b[2J", "\u202e", "\t", "\r"} {
		if strings.Contains(m.render(), bad) {
			t.Errorf("the screen has %q in it", bad)
		}
	}
	d.press("A", "a")
	if strings.Contains(m.render(), "\x1b[2J") {
		t.Error("the screen has an escape sequence in it")
	}
}

func TestWrapLines(t *testing.T) {
	got := wrapLines([]string{"\x1b[32m+abcdef\x1b[m", "", "a\tb", "ab世世", "  x "}, 3)
	want := []string{"\x1b[32m+ab\x1b[m", "\x1b[32mcde\x1b[m", "\x1b[32mf\x1b[m", "", "a  ", "  b", "ab", "世", "世", "  x", " "}
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Errorf("wrapLines = %q, want %q", got, want)
	}
	start := time.Now()
	long := strings.Repeat("x", maxPatch)
	if joined := strings.Join(wrapLines([]string{long}, 80), ""); joined != long {
		t.Error("wrapping a long line lost some of it")
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("wrapping a long line took %v", took)
	}
}
