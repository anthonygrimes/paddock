package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/escape"
	"github.com/anthonygrimes/paddock/internal/output"
	"github.com/anthonygrimes/paddock/internal/pager"
	"github.com/anthonygrimes/paddock/internal/review"
	"github.com/anthonygrimes/paddock/internal/term"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

const (
	// maxPatch is how much of a file's changes the screen shows. The pager shows
	// all of them.
	maxPatch = 1 << 20
	// loadDelay keeps git from being started for every file that is scrolled past.
	loadDelay = 40 * time.Millisecond
	// minTwoPanes is how many columns it takes to show both panes.
	minTwoPanes = 70
)

// verdict is what the user decided about a file.
type verdict int

const (
	inReview verdict = iota
	accepted
	rejected
)

// reviewOutcome is how the user left the review screen.
type reviewOutcome int

const (
	reviewQuit     reviewOutcome = iota // without finishing
	reviewAccepted                      // every file was accepted
	reviewRejected                      // finished, with files that were rejected
)

// reviewScreenOptions are what the review screen shows and how it gets more. Its
// text must have been escaped, except for what is in files.
type reviewScreenOptions struct {
	title    string // what is reviewed
	overview string
	pull     string // the question to ask before pulling
	files    []review.File
	// patch writes the changes to a file, escaped, and reports whether they have
	// invisible characters.
	patch func(ctx context.Context, file *review.File, w io.Writer) (invisible bool, err error)
	// page shows the changes to a file in the pager.
	page func(ctx context.Context, i int) error
}

// reviewScreen is the Bubble Tea model of the review screen: the files on the
// left, and the changes to the selected one on the right. The first row is an
// overview, so file i is in row i+1.
type reviewScreen struct {
	reviewScreenOptions
	ctx      context.Context
	verdicts []verdict
	opened   []bool // whether all changes to each file have been on the screen
	outcome  reviewOutcome

	width, height int
	onDiff        bool // whether the right pane has the focus
	notice        string
	rows          list.Model
	diff          viewport.Model
	help          help.Model
	dialog        *reviewDialog

	// The changes to the selected file.
	content  []string // the lines in the right pane, before wrapping
	complete bool     // whether content has all changes
	load     int      // counts loads, to tell late results
	cancel   context.CancelFunc

	// These are replaced in tests.
	delay    time.Duration
	hasPager bool
	exec     func(tea.ExecCommand, tea.ExecCallback) tea.Cmd
}

// reviewDialog is a question that takes the place of the panes.
type reviewDialog struct {
	lines []string
	text  viewport.Model
	yes   func() tea.Cmd
}

// patchMsg is the result of loading the changes to a file.
type patchMsg struct {
	load      int
	patch     string
	truncated bool
	invisible bool
	err       error
}

// pagedMsg says that the user is back from the pager.
type pagedMsg struct {
	file int
	err  error
}

func newReviewScreen(ctx context.Context, opts reviewScreenOptions) *reviewScreen {
	m := &reviewScreen{
		reviewScreenOptions: opts,
		ctx:                 ctx,
		verdicts:            make([]verdict, len(opts.files)),
		opened:              make([]bool, len(opts.files)),
		rows:                newRows(len(opts.files) + 1),
		diff:                viewport.New(),
		help:                help.New(),
		cancel:              func() {},
		delay:               loadDelay,
		hasPager:            true,
		exec:                tea.Exec,
	}
	m.rows.SetDelegate(rowDelegate{m})
	// The default colors are for dark terminals only.
	keys, plain := lipgloss.NewStyle().Bold(true), lipgloss.NewStyle()
	m.help.Styles = help.Styles{
		Ellipsis: plain, ShortKey: keys, ShortDesc: plain, ShortSeparator: plain, FullKey: keys, FullDesc: plain, FullSeparator: plain,
	}
	m.content = strings.Split(strings.TrimRight(opts.overview, "\n"), "\n")
	return m
}

// showReviewScreen shows the screen until the user leaves it.
func showReviewScreen(ctx context.Context, m *reviewScreen, stdin io.Reader, stderr io.Writer) error {
	m.hasPager = pager.Available()
	defer func() { m.cancel() }()
	// paddock handles signals itself.
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(stdin), tea.WithOutput(stderr), tea.WithoutSignalHandler()}
	if !term.ColorAllowed() {
		opts = append(opts, tea.WithColorProfile(colorprofile.ASCII))
	}
	_, err := tea.NewProgram(m, opts...).Run()
	switch {
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case errors.Is(err, tea.ErrInterrupted):
		// The screen reads Ctrl+C as a key, so there was no signal.
		return &clierr.Error{Code: clierr.ExitInterrupted, Msg: "interrupted"}
	case err != nil:
		return clierr.Unexpected(err, "could not show the review")
	}
	return nil
}

// The keys of the review screen.
var reviewKeys = struct {
	up, down, top, bottom, pageUp, pageDown, left, right, tab key.Binding
	accept, reject, undo, acceptAll, pager, finish, quit      key.Binding
	help, yes, no, interrupt                                  key.Binding
}{
	up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
	down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	top:       key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("home/g", "to the top")),
	bottom:    key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("end/G", "to the end")),
	pageUp:    key.NewBinding(key.WithKeys("pgup", "b"), key.WithHelp("pgup/b", "scroll changes up")),
	pageDown:  key.NewBinding(key.WithKeys("pgdown", "space"), key.WithHelp("pgdn/space", "scroll changes down")),
	left:      key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "to the files")),
	right:     key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "to the changes")),
	tab:       key.NewBinding(key.WithKeys("tab", "shift+tab"), key.WithHelp("tab", "switch pane")),
	accept:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "accept")),
	reject:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reject")),
	undo:      key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "undo")),
	acceptAll: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "accept all")),
	pager:     key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open in pager")),
	finish:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "finish")),
	quit:      key.NewBinding(key.WithKeys("q", "esc"), key.WithHelp("q", "quit")),
	help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	yes:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes")),
	no:        key.NewBinding(key.WithKeys("n", "q", "esc"), key.WithHelp("n", "no")),
	interrupt: key.NewBinding(key.WithKeys("ctrl+c")),
}

// shortHelp returns the rows of keys below the panes: those that move, which depend
// on the focus, and those that act. What matters most comes first, as the end of a
// row is cut off if the screen is narrow.
func (m *reviewScreen) shortHelp() [][]key.Binding {
	// These only describe keys.
	hint := func(keys, does string) key.Binding {
		return key.NewBinding(key.WithKeys(keys), key.WithHelp(keys, does))
	}
	k := reviewKeys
	if m.dialog != nil {
		return [][]key.Binding{{k.yes, k.no, hint("↑/↓", "scroll"), hint("pgup/pgdn", "page")}}
	}
	move := []key.Binding{hint("↑/↓", "select file"), hint("pgup/pgdn", "scroll changes"), hint("tab", "to changes"), k.help}
	if m.onDiff {
		move = []key.Binding{hint("↑/↓", "scroll"), hint("pgup/pgdn", "page"), hint("tab", "to files"), k.help}
	}
	return [][]key.Binding{move, {k.accept, k.reject, k.finish, k.quit, k.undo, k.acceptAll, hint("o", "pager")}}
}

func (m *reviewScreen) fullHelp() [][]key.Binding {
	k := reviewKeys
	return [][]key.Binding{
		{k.accept, k.reject, k.undo, k.acceptAll, k.pager, k.finish},
		{k.up, k.down, k.top, k.bottom, k.quit, k.help},
		{k.left, k.right, k.tab, k.pageUp, k.pageDown},
	}
}

func (m *reviewScreen) Init() tea.Cmd { return nil }

func (m *reviewScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
	case patchMsg:
		if msg.load == m.load {
			m.loaded(msg)
		}
	case pagedMsg:
		if msg.err != nil {
			m.notice = "Could not show the changes: " + line(msg.err.Error())
		} else {
			m.opened[msg.file] = true
		}
	case tea.KeyPressMsg:
		m.notice = ""
		switch {
		case key.Matches(msg, reviewKeys.interrupt):
			return m, tea.Interrupt
		case m.dialog != nil:
			cmd = m.answer(msg)
		default:
			cmd = m.press(msg)
		}
	}
	m.markOpened()
	return m, cmd
}

// file returns the index of the selected file, or -1 for the overview.
func (m *reviewScreen) file() int { return m.rows.Index() - 1 }

// twoPanes reports whether there is room for both panes.
func (m *reviewScreen) twoPanes() bool { return m.width >= minTwoPanes }

// markOpened notes that the user can see the changes to the selected file.
func (m *reviewScreen) markOpened() {
	if i := m.file(); i >= 0 && m.complete && m.dialog == nil && m.diff.Height() > 0 && (m.twoPanes() || m.onDiff) {
		m.opened[i] = true
	}
}

func (m *reviewScreen) press(msg tea.KeyPressMsg) tea.Cmd {
	k, i := reviewKeys, m.file()
	switch {
	case key.Matches(msg, k.left):
		m.onDiff = false
	case key.Matches(msg, k.right):
		m.onDiff = true
	case key.Matches(msg, k.tab):
		m.onDiff = !m.onDiff
	case key.Matches(msg, k.help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout()
	case key.Matches(msg, k.pageUp):
		m.diff.PageUp()
	case key.Matches(msg, k.pageDown):
		m.diff.PageDown()
	case key.Matches(msg, k.up, k.down, k.top, k.bottom):
		if m.onDiff {
			scroll(&m.diff, msg)
			return nil
		}
		return m.move(msg)
	case key.Matches(msg, k.finish):
		return m.finish()
	case key.Matches(msg, k.quit):
		return m.quit()
	case key.Matches(msg, k.acceptAll):
		return m.acceptAll()
	case key.Matches(msg, k.accept, k.reject, k.undo, k.pager) && i < 0:
		m.notice = "Select a file first."
		if len(m.files) == 0 {
			m.notice = "These commits change no files."
		}
	case key.Matches(msg, k.accept):
		if !m.opened[i] {
			m.ask(func() tea.Cmd { return m.decide(i, accepted) },
				"You have not been shown all changes to this file:", "", "  "+describe(m.files[i]), "", "Accept it anyway?")
			return nil
		}
		return m.decide(i, accepted)
	case key.Matches(msg, k.reject):
		return m.decide(i, rejected)
	case key.Matches(msg, k.undo):
		m.verdicts[i] = inReview
	case key.Matches(msg, k.pager):
		if !m.hasPager {
			m.notice = "There is no less to open it in; use paddock project review --diff to see all changes."
			return nil
		}
		return m.exec(pageCommand{func() error { return m.page(m.ctx, i) }}, func(err error) tea.Msg { return pagedMsg{i, err} })
	}
	return nil
}

// scroll moves v as a key for up, down, top or bottom says.
func scroll(v *viewport.Model, msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, reviewKeys.up):
		v.ScrollUp(1)
	case key.Matches(msg, reviewKeys.down):
		v.ScrollDown(1)
	case key.Matches(msg, reviewKeys.top):
		v.GotoTop()
	case key.Matches(msg, reviewKeys.bottom):
		v.GotoBottom()
	}
}

// move selects another file as a key says.
func (m *reviewScreen) move(msg tea.KeyPressMsg) tea.Cmd {
	row := m.rows.Index()
	switch {
	case key.Matches(msg, reviewKeys.up):
		row--
	case key.Matches(msg, reviewKeys.down):
		row++
	case key.Matches(msg, reviewKeys.top):
		row = 0
	case key.Matches(msg, reviewKeys.bottom):
		row = len(m.files)
	}
	return m.choose(min(max(row, 0), len(m.files)) - 1)
}

// rowsHeight returns how many rows of files are in sight.
func (m *reviewScreen) rowsHeight() int {
	return max(0, m.bodyHeight()-paneBorder-paneTitle)
}

// choose selects file i, or the overview if it is -1, and loads its changes.
func (m *reviewScreen) choose(i int) tea.Cmd {
	if i == m.file() {
		return nil
	}
	m.rows.Select(i + 1)
	m.cancel()
	m.load++
	m.complete = false
	if i < 0 {
		m.setContent(strings.Split(strings.TrimRight(m.overview, "\n"), "\n"))
		return nil
	}
	m.setContent(append(m.heading(i), "Loading..."))

	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	id, file, delay := m.load, &m.files[i], m.delay
	return func() tea.Msg {
		defer cancel()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		w := &cappedWriter{left: maxPatch}
		invisible, err := m.patch(ctx, file, w)
		patch := w.b.String()
		if w.truncated { // only show whole lines
			patch = patch[:strings.LastIndexByte(patch, '\n')+1]
		}
		return patchMsg{load: id, patch: patch, truncated: w.truncated, invisible: invisible, err: err}
	}
}

func (m *reviewScreen) loaded(msg patchMsg) {
	lines := m.heading(m.file())
	if msg.err != nil {
		m.setContent(append(lines, "Could not read the changes: "+line(msg.err.Error())))
		return
	}
	if msg.invisible {
		lines = append(lines, paint(lipgloss.Yellow, `! Invisible characters, shown as escapes such as \u202e, can make this code look different from what it does.`), "")
	}
	more := paint(lipgloss.Yellow, "! Not all changes are shown here. Press o to open all of them.")
	if msg.truncated {
		lines = append(lines, more, "")
	}
	lines = append(lines, strings.Split(strings.TrimRight(msg.patch, "\n"), "\n")...)
	if msg.truncated {
		lines = append(lines, "", more)
	}
	m.complete = !msg.truncated
	m.setContent(lines)
}

// heading returns the lines above the changes to file i. The left pane may have
// had to shorten its path.
func (m *reviewScreen) heading(i int) []string {
	f := m.files[i]
	lines := []string{"\x1b[1m" + describeName(f) + "\x1b[m"}
	if f.Level != review.None {
		lines = append(lines, paint(lipgloss.Yellow, "! "+f.Level.Title()+":"))
		for _, reason := range f.Reasons {
			lines = append(lines, paint(lipgloss.Yellow, "  "+expand(reason)))
		}
	}
	return append(lines, "")
}

// setContent shows lines in the right pane, from the top.
func (m *reviewScreen) setContent(lines []string) {
	m.content = lines
	m.diff.SetContentLines(m.wrapContent())
	m.diff.GotoTop()
}

// wrapContent fits the lines in the right pane to its width.
func (m *reviewScreen) wrapContent() []string {
	if m.file() < 0 {
		return wrapWords(m.content, m.diff.Width())
	}
	return wrapLines(m.content, m.diff.Width())
}

// decide gives file i a verdict and selects the next file without one.
func (m *reviewScreen) decide(i int, v verdict) tea.Cmd {
	m.verdicts[i] = v
	for n := range len(m.files) {
		if next := (i + n + 1) % len(m.files); m.verdicts[next] == inReview {
			return m.choose(next)
		}
	}
	m.notice = "Every file has been reviewed. Press enter to finish."
	return nil
}

func (m *reviewScreen) count(v verdict) int {
	n := 0
	for _, have := range m.verdicts {
		if have == v {
			n++
		}
	}
	return n
}

func (m *reviewScreen) acceptAll() tea.Cmd {
	left, unopened := 0, 0
	var flagged []string
	for i, f := range m.files {
		if m.verdicts[i] != inReview {
			continue
		}
		left++
		if !m.opened[i] {
			unopened++
			if f.Level != review.None {
				flagged = append(flagged, "  "+describe(f))
			}
		}
	}
	if left == 0 {
		m.notice = "There are no files left to review."
		return nil
	}
	accept := func() tea.Cmd {
		for i, v := range m.verdicts {
			if v == inReview {
				m.verdicts[i] = accepted
			}
		}
		m.notice = "Every file has been reviewed. Press enter to finish."
		return nil
	}
	if unopened == 0 {
		return accept()
	}
	lines := []string{fmt.Sprintf("This accepts %s, %d of which you have not opened.", output.Count(left, "file"), unopened), ""}
	if len(flagged) > 0 {
		lines = append(lines, paint(lipgloss.Yellow, fmt.Sprintf("! %s that you have not opened can run code or cannot be shown:", output.Count(len(flagged), "file"))))
		lines = append(append(lines, flagged...), "")
	}
	m.ask(accept, append(lines, "Accept anyway?")...)
	return nil
}

func (m *reviewScreen) finish() tea.Cmd {
	if left := m.count(inReview); left > 0 {
		var cmd tea.Cmd
		for i, v := range m.verdicts {
			if v == inReview {
				cmd = m.choose(i)
				break
			}
		}
		m.notice = fmt.Sprintf("Not finished: %s still in review.", output.Count(left, "file"))
		return cmd
	}
	if m.count(rejected) == 0 {
		m.ask(m.leave(reviewAccepted), m.pull)
		return nil
	}
	lines := []string{"You rejected:", ""}
	for i, v := range m.verdicts {
		if v == rejected {
			lines = append(lines, "  "+describe(m.files[i]))
		}
	}
	m.ask(m.leave(reviewRejected), append(lines, "", "Commits are only pulled if every file is accepted, so nothing will be pulled. Finish?")...)
	return nil
}

func (m *reviewScreen) quit() tea.Cmd {
	if decided := len(m.files) - m.count(inReview); decided > 0 {
		m.ask(m.leave(reviewQuit), fmt.Sprintf("Quit without pulling? What you decided about %s is not saved.", output.Count(decided, "file")))
		return nil
	}
	return m.leave(reviewQuit)()
}

func (m *reviewScreen) leave(outcome reviewOutcome) func() tea.Cmd {
	return func() tea.Cmd {
		m.outcome = outcome
		m.cancel()
		return tea.Quit
	}
}

// ask shows a question, and runs yes if that is the answer.
func (m *reviewScreen) ask(yes func() tea.Cmd, lines ...string) {
	m.dialog = &reviewDialog{lines: lines, text: viewport.New(), yes: yes}
	m.layout()
}

func (m *reviewScreen) answer(msg tea.KeyPressMsg) tea.Cmd {
	d := m.dialog
	switch {
	case key.Matches(msg, reviewKeys.yes):
		m.dialog = nil
		m.layout()
		return d.yes()
	case key.Matches(msg, reviewKeys.no):
		m.dialog = nil
		m.layout()
	case key.Matches(msg, reviewKeys.pageUp):
		d.text.PageUp()
	case key.Matches(msg, reviewKeys.pageDown):
		d.text.PageDown()
	default:
		scroll(&d.text, msg)
	}
	return nil
}

// Sizes of what surrounds the contents of a pane.
const (
	paneBorder = 2
	paneTitle  = 1
)

// bodyHeight returns how many lines there are for the panes, between the title
// and the notice and help.
func (m *reviewScreen) bodyHeight() int {
	return max(0, m.height-2-lipgloss.Height(m.helpView()))
}

func (m *reviewScreen) helpView() string {
	lines := make([]string, 2)
	if m.help.ShowAll {
		lines = strings.Split(m.help.FullHelpView(m.fullHelp()), "\n")
	}
	if !m.help.ShowAll || m.dialog != nil {
		// A question keeps the height, so that the panes are as they were after it.
		lines = make([]string, len(lines))
		for i, row := range m.shortHelp() {
			lines[i] = m.help.ShortHelpView(row)
		}
	}
	// Help does not always keep to its width.
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.width, "…")
	}
	return strings.Join(lines, "\n")
}

// paneWidths returns how wide the panes are, with their borders. If there is only
// room for one of them, both are as wide as the screen.
func (m *reviewScreen) paneWidths() (files, diff int) {
	if !m.twoPanes() {
		return m.width, m.width
	}
	files = min(max(m.width/3, 28), 50)
	return files, m.width - files
}

// layout fits everything to the size of the screen.
func (m *reviewScreen) layout() {
	m.help.SetWidth(m.width)
	files, diff := m.paneWidths()
	height := m.rowsHeight()
	m.rows.SetSize(max(0, files-paneBorder), height)
	if width := max(0, diff-paneBorder); width != m.diff.Width() {
		at := m.diff.ScrollPercent()
		m.diff.SetWidth(width)
		m.diff.SetContentLines(m.wrapContent())
		m.diff.SetYOffset(int(at * float64(max(0, m.diff.TotalLineCount()-height))))
	}
	m.diff.SetHeight(height)
	m.diff.SetYOffset(m.diff.YOffset()) // not past the end
	if d := m.dialog; d != nil {
		d.text.SetWidth(max(0, m.width-paneBorder))
		d.text.SetHeight(max(0, m.bodyHeight()-paneBorder))
		d.text.SetContentLines(wrapWords(d.lines, d.text.Width()))
	}
}

func (m *reviewScreen) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m *reviewScreen) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	title := fmt.Sprintf("%s · %d/%d accepted", m.title, m.count(accepted), len(m.files))
	if n := m.count(rejected); n > 0 {
		title += fmt.Sprintf(", %d rejected", n)
	}
	return strings.Join([]string{
		lipgloss.NewStyle().Bold(true).Render(ansi.Truncate(title, m.width, "…")),
		m.bodyView(),
		lipgloss.NewStyle().Foreground(lipgloss.Yellow).Render(ansi.Truncate(m.notice, m.width, "…")),
		m.helpView(),
	}, "\n")
}

func (m *reviewScreen) bodyView() string {
	height := m.bodyHeight()
	if m.dialog != nil {
		return paneStyle(true).Width(m.width).Height(height).Render(m.dialog.text.View())
	}
	filesWidth, diffWidth := m.paneWidths()
	position, name := fmt.Sprintf("(%d)", len(m.files)), ""
	if i := m.file(); i >= 0 {
		position = fmt.Sprintf("%d/%d", i+1, len(m.files))
		// At the top, the changes start with the name.
		if name = "Changes"; !m.diff.AtTop() {
			name = describeName(m.files[i])
		}
	}
	percent := fmt.Sprintf(" %3.0f%%", m.diff.ScrollPercent()*100)
	nameWidth := max(0, diffWidth-paneBorder-len(percent))
	name = ansi.Truncate(name, nameWidth, "…")
	name += strings.Repeat(" ", max(0, nameWidth-ansi.StringWidth(name))) + percent

	pane := func(focused bool, width int, title, content string) string {
		title = lipgloss.NewStyle().Bold(focused).Render(ansi.Truncate(title, max(0, width-paneBorder), "…"))
		return paneStyle(focused).Width(width).Height(height).Render(title + "\n" + content)
	}
	files := func() string {
		return pane(!m.onDiff, filesWidth, "Files "+position, m.rowsView())
	}
	diff := func() string { return pane(m.onDiff, diffWidth, name, m.diff.View()) }
	switch {
	case m.twoPanes():
		return lipgloss.JoinHorizontal(lipgloss.Top, files(), diff())
	case m.onDiff:
		return diff()
	}
	return files()
}

// paneStyle returns the border of a pane, which shows the focus without color too.
func paneStyle(focused bool) lipgloss.Style {
	if focused {
		return lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(lipgloss.Cyan)
	}
	return lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(lipgloss.BrightBlack)
}

// newRows returns the list in the left pane, which shows one page of its n rows at
// a time. The screen has its own title, keys and help, so those of the list are off.
func newRows(n int) list.Model {
	items := make([]list.Item, n)
	for i := range items {
		items[i] = fileRow{}
	}
	l := list.New(items, rowDelegate{}, 0, 0)
	l.SetFilteringEnabled(false)
	l.SetShowFilter(false)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	return l
}

// fileRow is a row of the left pane. What it shows depends only on its index.
type fileRow struct{}

func (fileRow) FilterValue() string { return "" }

// rowDelegate draws the rows of the left pane.
type rowDelegate struct{ m *reviewScreen }

func (rowDelegate) Height() int                         { return 1 }
func (rowDelegate) Spacing() int                        { return 0 }
func (rowDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }
func (d rowDelegate) Render(w io.Writer, l list.Model, row int, _ list.Item) {
	_, _ = io.WriteString(w, ansi.Truncate(d.m.rowView(row, l.Width()), l.Width(), ""))
}

// rowsView draws the left pane. The list draws a row even if it has no height.
func (m *reviewScreen) rowsView() string {
	if m.rowsHeight() == 0 {
		return ""
	}
	return m.rows.View()
}

func (m *reviewScreen) rowView(row, width int) string {
	cursor, style := "  ", lipgloss.NewStyle()
	if row == m.rows.Index() {
		cursor, style = "> ", style.Bold(true)
	}
	if row == 0 {
		return style.Render(cursor + "Overview")
	}
	i := row - 1
	f := m.files[i]
	symbol := "•"
	switch m.verdicts[i] {
	case accepted:
		symbol = paint(lipgloss.Green, "✓")
	case rejected:
		symbol = paint(lipgloss.Red, "✗")
	case inReview:
	}
	flag := " "
	if f.Level != review.None {
		flag = paint(lipgloss.Yellow, "!")
	}
	start := style.Render(cursor) + symbol + " " + flag + " " + f.Status + " "
	// The end of a path says more than its start.
	path := line(f.Path)
	room := max(0, width-ansi.StringWidth(start))
	if w := ansi.StringWidth(path); w > room {
		path = ansi.TruncateLeft(path, w-room+1, "…")
	}
	return start + style.Render(path)
}

func paint(c ansi.BasicColor, text string) string {
	return fmt.Sprintf("\x1b[%dm%s\x1b[m", 30+c, text)
}

// expand replaces tabs, whose width depends on where they are.
func expand(s string) string { return strings.ReplaceAll(s, "\t", "    ") }

// line makes text that paddock did not write safe to show on one line.
func line(s string) string { return expand(escape.Line(s)) }

// describe describes a file on one line.
func describe(f review.File) string { return expand(f.String()) }

// describeName is describe without the reasons that the file was flagged for.
func describeName(f review.File) string {
	f.Reasons = nil
	return describe(f)
}

// lineColor matches a line that is in one style from start to end, which is how
// all styled lines are written.
var lineColor = regexp.MustCompile(`^(\x1b\[\d*m)(.*)\x1b\[m$`)

// wrapLines breaks lines that are wider than width, so that nothing is out of
// sight to the right. The viewport can wrap too, but takes very long for lines
// that are very long, and may leave out a wide character where it breaks one.
func wrapLines(lines []string, width int) []string {
	return wrap(lines, width, func(l string) string { return ansi.Hardwrap(l, width, true) })
}

// wrapWords is wrapLines for prose: it breaks lines between words if it can.
func wrapWords(lines []string, width int) []string {
	return wrap(lines, width, func(l string) string { return ansi.Wrap(l, width, "") })
}

func wrap(lines []string, width int, split func(string) string) []string {
	if width <= 0 {
		return nil
	}
	wrapped := make([]string, 0, len(lines))
	for _, l := range lines {
		l = expand(l)
		start, end := "", ""
		if m := lineColor.FindStringSubmatch(l); m != nil {
			start, l, end = m[1], m[2], "\x1b[m"
		}
		for part := range strings.SplitSeq(split(l), "\n") {
			wrapped = append(wrapped, start+part+end)
		}
	}
	return wrapped
}

// cappedWriter keeps the start of what is written to it.
type cappedWriter struct {
	b         bytes.Buffer
	left      int
	truncated bool
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	n := min(len(p), w.left)
	w.b.Write(p[:n])
	w.left -= n
	w.truncated = w.truncated || n < len(p)
	return len(p), nil
}

// pageCommand is a [tea.ExecCommand] that has its own streams.
type pageCommand struct{ run func() error }

func (c pageCommand) Run() error        { return c.run() }
func (pageCommand) SetStdin(io.Reader)  {}
func (pageCommand) SetStdout(io.Writer) {}
func (pageCommand) SetStderr(io.Writer) {}
