package clierr

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

func setArgs(t *testing.T, args ...string) {
	t.Helper()
	old := os.Args
	os.Args = args
	t.Cleanup(func() { os.Args = old })
}

func TestPrintUnexpected(t *testing.T) {
	setArgs(t, "/usr/local/bin/paddock", "stop")
	var out strings.Builder
	Print(&out, Unexpected(errors.New("boom"), "could not stop"))
	for _, want := range []string{
		"Error: could not stop\n  boom\n",
		"Please report it, with this output: " + issuesURL + "\n",
		"(" + runtime.GOOS + "/" + runtime.GOARCH + ")\n",
		"  command: paddock stop\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output %q does not contain %q", out.String(), want)
		}
	}
}

func TestPrintJSONUnexpected(t *testing.T) {
	setArgs(t, "paddock", "stop", "--json")
	var out strings.Builder
	PrintJSON(&out, Unexpected(errors.New("boom"), "could not stop"))
	var got struct{ Error jsonError }
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatal(err)
	}
	r := got.Error.Report
	if got.Error.Code != "RUNTIME" || r == nil || r.URL != issuesURL || r.Version == "" || r.Command != "paddock stop --json" {
		t.Fatalf("output = %s", out.String())
	}
}

func TestExpectedErrorsAreNotReported(t *testing.T) {
	var text, js strings.Builder
	err := NotFound(nil, "paddock instance create", "no paddock instance exists")
	Print(&text, err)
	PrintJSON(&js, err)
	if strings.Contains(text.String()+js.String(), "report") {
		t.Fatalf("output = %q, %q", text.String(), js.String())
	}
}
