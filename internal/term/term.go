// Package term answers questions about the terminal paddock runs in.
package term

import (
	"os"

	"golang.org/x/term"
)

// IsTerminal reports whether stream is a file attached to a terminal.
func IsTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
