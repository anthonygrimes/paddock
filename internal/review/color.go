package review

import (
	"bytes"
	"io"
	"regexp"
	"strconv"
)

// Escape sequences, rather than Lip Gloss styles, because a line may be written
// in parts: its color starts before its end is known.
const (
	bold  = "\x1b[1m"
	red   = "\x1b[31m"
	green = "\x1b[32m"
	cyan  = "\x1b[36m"
	reset = "\x1b[m"
)

// maxHeader is how much of a line outside a hunk is needed to tell what it is.
const maxHeader = 80

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)

// colorWriter colors a patch, whose control characters must have been escaped
// already. It keeps count of the lines in each hunk, so that a file's contents
// cannot pass for a header.
type colorWriter struct {
	w        io.Writer
	old, new int    // the lines that are left in the hunk
	head     []byte // the start of a line outside a hunk
	inLine   bool   // whether the current line's color is decided
	colored  bool   // whether it has one
}

// NewColorWriter returns a writer that colors the patch written to it. Close
// must be called at the end; it does not close w.
func NewColorWriter(w io.Writer) io.WriteCloser { return &colorWriter{w: w} }

func (c *colorWriter) Write(p []byte) (int, error) {
	var out bytes.Buffer
	for rest := p; len(rest) > 0; {
		if !c.inLine && !c.startLine(&out, &rest) {
			continue
		}
		line, after, ended := bytes.Cut(rest, []byte("\n"))
		out.Write(line)
		rest = after
		if ended {
			c.endLine(&out)
			out.WriteByte('\n')
		}
	}
	if _, err := c.w.Write(out.Bytes()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// startLine decides the color of a line, and reports whether it could.
func (c *colorWriter) startLine(out *bytes.Buffer, rest *[]byte) bool {
	if c.old > 0 || c.new > 0 {
		switch (*rest)[0] {
		case '+':
			c.new--
			c.begin(out, green)
		case '-':
			c.old--
			c.begin(out, red)
		case '\\': // "\ No newline at end of file"
			c.begin(out, "")
		default:
			c.old--
			c.new--
			c.begin(out, "")
		}
		return true
	}

	n := min(maxHeader-len(c.head), len(*rest))
	i := bytes.IndexByte((*rest)[:n], '\n')
	if i >= 0 {
		n = i
	}
	c.head = append(c.head, (*rest)[:n]...)
	*rest = (*rest)[n:]
	if i < 0 && len(c.head) < maxHeader {
		return false
	}
	c.header(out)
	return true
}

// header writes the start of a line outside a hunk.
func (c *colorWriter) header(out *bytes.Buffer) {
	color := bold
	if m := hunkHeader.FindSubmatch(c.head); m != nil {
		color = cyan
		c.old, c.new = lineCount(m[1]), lineCount(m[2])
	} else if bytes.HasPrefix(c.head, []byte(`\`)) || len(c.head) == 0 {
		color = ""
	}
	c.begin(out, color)
	out.Write(c.head)
	c.head = c.head[:0]
}

// lineCount returns a count in a hunk's header, which git leaves out if it is 1.
func lineCount(s []byte) int {
	if len(s) == 0 {
		return 1
	}
	n, _ := strconv.Atoi(string(s)) // the pattern only allows digits
	return n
}

func (c *colorWriter) begin(out *bytes.Buffer, color string) {
	out.WriteString(color)
	c.inLine, c.colored = true, color != ""
}

func (c *colorWriter) endLine(out *bytes.Buffer) {
	if c.colored {
		out.WriteString(reset)
	}
	c.inLine, c.colored = false, false
}

func (c *colorWriter) Close() error {
	var out bytes.Buffer
	if len(c.head) > 0 {
		c.header(&out)
	}
	c.endLine(&out)
	_, err := c.w.Write(out.Bytes())
	return err
}
