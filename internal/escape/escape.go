// Package escape makes text that paddock did not write safe to print.
package escape

import (
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text returns s with everything but visible characters, spaces, tabs and
// newlines written as escapes, such as \x1b. Printed as it is, text from a VM could
// move the cursor, hide what is around it or drive the terminal in other ways.
func Text(s string) string {
	var e escaper
	return e.text(s)
}

// escaper escapes text that comes in parts.
type escaper struct {
	last      rune // the last character, or 0
	invisible bool // whether there were characters that isInvisible reports
}

func (e *escaper) text(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		// Emoji such as U+26A0 are followed by U+FE0F to give them color.
		hidden := isInvisible(r) && (r != '\ufe0f' || !unicode.Is(unicode.S, e.last))
		e.invisible = e.invisible || hidden
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\n' || r == '\t' || unicode.IsPrint(r) && !hidden:
			b.WriteRune(r)
		case r < 0x80:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
		e.last = r
		i += size
	}
	return b.String()
}

// isInvisible reports whether r cannot be seen, but may hide data or change how
// the text around it looks: format characters, variation selectors, fillers and
// the like.
func isInvisible(r rune) bool {
	const brailleBlank = '\u2800'
	return r == brailleBlank ||
		unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

// Line is [Text] for what must stay on one line: it escapes newlines too.
func Line(s string) string {
	return strings.ReplaceAll(Text(s), "\n", `\n`)
}

// Writer writes what is written to it to another writer, as [Text] would.
// [Writer.Close] must be called at the end; it does not close the other writer.
type Writer struct {
	w    io.Writer
	rest []byte // the start of a character whose end has not been written yet
	esc  escaper
}

// NewWriter returns a Writer that writes to w.
func NewWriter(w io.Writer) *Writer { return &Writer{w: w} }

func (w *Writer) Write(p []byte) (int, error) {
	n := len(p)
	if len(w.rest) > 0 {
		p = append(w.rest, p...)
		w.rest = nil
	}
	// Keep back a character that p may only have the start of.
	for i := 1; i < utf8.UTFMax && i <= len(p); i++ {
		if b := p[len(p)-i]; utf8.RuneStart(b) {
			if !utf8.FullRune(p[len(p)-i:]) {
				w.rest = append([]byte(nil), p[len(p)-i:]...)
				p = p[:len(p)-i]
			}
			break
		}
	}
	return n, w.write(p)
}

func (w *Writer) write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	_, err := io.WriteString(w.w, w.esc.text(string(p)))
	return err
}

// Close writes what is left.
func (w *Writer) Close() error {
	rest := w.rest
	w.rest = nil
	return w.write(rest)
}

// Invisible reports whether there were characters that cannot be seen but hide
// data or change how text looks or is read, such as those that reverse its
// direction.
func (w *Writer) Invisible() bool { return w.esc.invisible }
