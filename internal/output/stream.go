package output

import (
	"encoding/json"
	"io"
)

// JSONText writes text to another writer as the inside of a JSON string, for
// text that is too long to keep. Each write must hold whole characters, as those
// of an [escape.Writer] do. It does not write the quotes.
type JSONText struct{ W io.Writer }

func (t JSONText) Write(p []byte) (int, error) {
	quoted, err := json.Marshal(string(p))
	if err != nil {
		return 0, err
	}
	if _, err := t.W.Write(quoted[1 : len(quoted)-1]); err != nil {
		return 0, err
	}
	return len(p), nil
}
