package lima

import (
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	sha := strings.Repeat("a", 40)
	got, err := parseStatus("Welcome!\npaddock: branch ai/x " + sha + " 2\npaddock: commit " + sha + " \x1b[2Jhi  there\npaddock: end ai/x 3\n")
	if err != nil || got.Current != "ai/x" || got.Changes != 3 || len(got.Branches) != 1 {
		t.Fatalf("parseStatus() = %+v, %v", got, err)
	}
	if b := got.Branches[0]; b.New != 2 || len(b.Commits) != 1 || b.Commits[0].Subject != `\x1b[2Jhi  there` {
		t.Errorf("the branch is %+v, want 2 new commits and an escaped subject", b)
	}
	for _, bad := range []string{
		"", "paddock: branch x " + sha + " 0\n", "paddock: branch x --all 0\npaddock: end x 0\n",
		"paddock: branch x " + sha + " -1\npaddock: end x 0\n", "paddock: commit " + sha + " x\npaddock: end x 0\n", "paddock: end x y\n",
	} {
		if got, err := parseStatus(bad); err == nil {
			t.Errorf("parseStatus(%q) = %+v, want an error", bad, got)
		}
	}
}
