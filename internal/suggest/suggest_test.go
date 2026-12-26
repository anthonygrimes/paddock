package suggest

import (
	"slices"
	"testing"
)

func TestCommands(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{Instance("start", "paddock"), "paddock instance start"},
		{Instance("start", "dev"), "paddock instance start dev"},
		{Instance("destroy", "paddock", "--confirm", "paddock"), "paddock instance destroy --confirm paddock"},
		{Instance("destroy", "dev", "--confirm", "dev"), "paddock instance destroy dev --confirm dev"},
		{Project("add", "paddock"), "paddock project add"},
		{Project("push", "dev", "../my app"), "paddock project push '../my app' --instance dev"},
		{Project("add", "paddock", "a<b>", "--name", "<name>"), "paddock project add 'a<b>' --name <name>"},
		{Port("remove", "paddock", "3000"), "paddock port remove 3000"},
		{Port("add", "dev", "3000", "--host-port", "<port>"), "paddock port add 3000 --host-port <port> --instance dev"},
		{RemoveProject("dev", ".github", "--yes"), "paddock project remove .github --yes --instance dev"},
		{RemoveProject("dev", "-x", "--yes"), "paddock project remove --yes --instance dev -- -x"},
		{ImportProject("paddock", "app", "", "--yes"), "paddock project import app --yes"},
		{ImportProject("dev", "-x", "a b", "--yes"), "paddock project import --yes --instance dev -- -x 'a b'"},
		{Quote("it's"), `'it'\''s'`},
	} {
		if tc.got != tc.want {
			t.Errorf("suggested %q, want %q", tc.got, tc.want)
		}
	}
}

func TestPathArgs(t *testing.T) {
	for path, want := range map[string][]string{".": nil, "../app": {"../app"}, "-app": {"./-app"}} {
		if got := PathArgs(path); !slices.Equal(got, want) {
			t.Errorf("PathArgs(%q) = %q, want %q", path, got, want)
		}
	}
}
