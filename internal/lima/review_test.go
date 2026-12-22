package lima

import (
	"errors"
	"strings"
	"testing"
)

func TestAnswerWriter(t *testing.T) {
	const in = "Welcome!\npaddock: bundle a\n# v2\npaddock: empty\n\x00rest"
	for size := 1; size <= len(in); size++ {
		var rest strings.Builder
		w := &answerWriter{rest: &rest, max: 100}
		for s := in; s != ""; {
			n := min(size, len(s))
			if got, err := w.Write([]byte(s[:n])); got != n || err != nil {
				t.Fatalf("Write of %d bytes = %d, %v", n, got, err)
			}
			s = s[n:]
		}
		if got := strings.Join(w.fields, " "); got != "bundle a" || rest.String() != "# v2\npaddock: empty\n\x00rest" {
			t.Errorf("%d bytes at a time: answer %q and rest %q", size, got, &rest)
		}
	}

	w := &answerWriter{rest: &strings.Builder{}, max: 4}
	if _, err := w.Write([]byte("paddock: bundle a\n12345")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a bundle over the limit = %v, want ErrTooLarge", err)
	}
}
