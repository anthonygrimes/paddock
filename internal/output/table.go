package output

import (
	"io"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/anthonygrimes/paddock/internal/term"
)

// Table writes rows to w in columns under headers, for people to read: what is
// piped should have one line per item instead, and nothing else. Each cell must be
// one line. If w is a terminal that is too narrow, lists in the last column, such
// as "a, b, c", continue on more lines within the column. style gives a cell's style, and may be nil.
func Table(w io.Writer, headers []string, rows [][]string, style func(row, col int) lipgloss.Style) error {
	_, err := io.WriteString(w, renderTable(headers, rows, style, term.Color(w), term.Width(w)))
	return err
}

// renderTable returns the table that [Table] writes. It wraps the last column to
// fit in width, unless that is 0.
func renderTable(headers []string, rows [][]string, style func(row, col int) lipgloss.Style, color bool, width int) string {
	if width > 0 {
		rows = wrapLast(headers, rows, width)
	}
	t := table.New().Headers(headers...).Rows(rows...).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderHeader(false).BorderColumn(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := lipgloss.NewStyle()
			switch {
			case !color:
			case row == table.HeaderRow:
				s = s.Faint(true)
			case style != nil:
				s = style(row, col)
			}
			if col < len(headers)-1 {
				s = s.PaddingRight(2)
			}
			return s
		})

	var b strings.Builder
	for line := range strings.Lines(t.String() + "\n") {
		// Spaces at the end would be copied along with the text.
		b.WriteString(strings.TrimRight(line, " \n") + "\n")
	}
	return b.String()
}

// wrapLast returns rows with the lists in the last column wrapped, so that the
// table fits in width if it can.
func wrapLast(headers []string, rows [][]string, width int) [][]string {
	last := len(headers) - 1
	for col := range last {
		widest := lipgloss.Width(headers[col])
		for _, row := range rows {
			widest = max(widest, lipgloss.Width(row[col]))
		}
		width -= widest + 2 // the padding
	}
	if width < lipgloss.Width(headers[last]) {
		return rows // there is no room for the column at all
	}
	wrapped := make([][]string, len(rows))
	for i, row := range rows {
		wrapped[i] = slices.Clone(row)
		wrapped[i][last] = wrapList(row[last], width)
	}
	return wrapped
}

// wrapList breaks list after commas, so that lines fit in width if they can. An
// item is never split, even if it is wider.
func wrapList(list string, width int) string {
	var b strings.Builder
	used := 0
	for i, item := range strings.SplitAfter(list, ", ") {
		w := lipgloss.Width(strings.TrimRight(item, " "))
		if i > 0 && used+w > width {
			b.WriteByte('\n')
			used = 0
		}
		b.WriteString(item)
		used += lipgloss.Width(item)
	}
	return b.String()
}
