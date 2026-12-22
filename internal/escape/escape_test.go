package escape

import (
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"plain, with spaces": "plain, with spaces",
		"a\tb\nc":            "a\tb\nc",
		"café ✓":             "café ✓",
		"\x1b[2Jgone":        `\x1b[2Jgone`,
		"over\rwrite":        `over\x0dwrite`,
		"\u009b31m":          `\u009b31m`,
		"\u202eevil":         `\u202eevil`,
		"\xff":               `\xff`,
		// Payloads have been hidden in these, which most fonts show as nothing.
		"a\ufe00\U000e0100b":   `a\ufe00\U000e0100b`,
		"x\u3164\u115f\u2800":  `x\u3164\u115f\u2800`,
		"a\ufe0f":              `a\ufe0f`,
		"\u26a0\ufe0f careful": "\u26a0\ufe0f careful", // an emoji
		"\u26a0\ufe0f\ufe0f":   "\u26a0\ufe0f" + `\ufe0f`,
	} {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
	if got, want := Line("a\nb"), `a\nb`; got != want {
		t.Errorf("Line() = %q, want %q", got, want)
	}
}

// TestWriter checks that it does not matter how the text is split.
func TestWriter(t *testing.T) {
	const in = "\u26a0\ufe0f a\x1b[2J é\n世界 \u202e\xff\xe4\xb8 x\xe4"
	want := Text(in)
	for size := 1; size <= len(in); size++ {
		var b strings.Builder
		w := NewWriter(&b)
		for rest := in; rest != ""; {
			n := min(size, len(rest))
			if got, err := w.Write([]byte(rest[:n])); got != n || err != nil {
				t.Fatalf("Write of %d bytes = %d, %v", n, got, err)
			}
			rest = rest[n:]
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if b.String() != want || !w.Invisible() {
			t.Errorf("writing %d bytes at a time gave %q (invisible: %t), want %q (true)", size, &b, w.Invisible(), want)
		}
	}
}
