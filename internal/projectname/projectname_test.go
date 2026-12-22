package projectname

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	for name, want := range map[string]bool{
		"app": true, "my-app-2": true, strings.Repeat("a", 100): true,
		".github": true, "App": true, "a_b": true, "next.js": true, "a.lock": true, "a..b": true,
		"-a": true, "a-": true, "a--b": true, "...": true, "app.wiki": true,
		"": false, ".": false, "..": false, "../a": false, "a/b": false, "a\n": false, "a b": false, "é": false,
		".git": false, "app.git": false, "app.GIT": false, strings.Repeat("a", 101): false,
	} {
		if got := Valid(name); got != want {
			t.Errorf("Valid(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestFromFolder(t *testing.T) {
	for folder, want := range map[string]string{
		"app":                    "app",
		".github":                ".github",
		"My_App.js":              "My_App.js",
		"My  App":                "My-App",
		"café":                   "caf-",
		"app.git":                "app",
		".git":                   "",
		"日本":                     "",
		"/":                      "",
		strings.Repeat("a", 101): strings.Repeat("a", 100),
	} {
		got, ok := FromFolder(folder)
		if ok != (want != "") || ok && (got != want || !Valid(got)) {
			t.Errorf("FromFolder(%q) = %q, %v, want %q", folder, got, ok, want)
		}
	}
}
