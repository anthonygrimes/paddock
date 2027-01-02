package term

import (
	"io"

	"charm.land/lipgloss/v2"
)

var noColor bool

// SetNoColor sets whether the user asked for no color with --no-color. It must
// be called before anything is printed.
func SetNoColor(off bool) { noColor = off }

// ColorAllowed reports whether the user allows color. Whether a stream can show
// it is a separate question, which [Color] answers too.
func ColorAllowed() bool {
	return !noColor
}

// Color reports whether to style what is written to w: it is a terminal, and the
// user allows color.
//
// Lip Gloss's own writers are not used, because they decide differently: they
// follow environment variables, and can be made to color what is piped.
func Color(w io.Writer) bool { return ColorAllowed() && IsTerminal(w) }

// Paint returns text, which must be one line, in style s if w shows color.
func Paint(w io.Writer, s lipgloss.Style, text string) string {
	return paint(s, text, Color(w))
}

func paint(s lipgloss.Style, text string, color bool) string {
	if !color {
		return text
	}
	return s.TabWidth(lipgloss.NoTabConversion).Render(text)
}
