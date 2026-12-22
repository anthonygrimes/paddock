package clierr

import (
	"errors"
	"strings"
	"testing"
)

func TestPrintJSON(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{
			name: "all fields",
			err:  Conflict(errors.New("cause"), "paddock instance destroy", "already exists"),
			want: `{"error":{"code":"CONFLICT","exit_code":5,"message":"already exists","detail":"cause","run":"paddock instance destroy","retryable":false}}` + "\n",
		},
		{
			name: "interrupted",
			err:  &Error{Code: ExitInterrupted, Msg: "interrupted"},
			want: `{"error":{"code":"INTERRUPTED","exit_code":130,"message":"interrupted","retryable":true}}` + "\n",
		},
		{
			name: "plain error",
			err:  errors.New("boom"),
			want: `{"error":{"code":"RUNTIME","exit_code":1,"message":"boom","retryable":false}}` + "\n",
		},
		{name: "exit code to pass on", err: Exit(7), want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got strings.Builder
			PrintJSON(&got, tc.err)
			if got.String() != tc.want {
				t.Errorf("PrintJSON(%#v) wrote %s, want %s", tc.err, got.String(), tc.want)
			}
		})
	}
}

func TestExitIsPassedOnSilently(t *testing.T) {
	var got strings.Builder
	Print(&got, Exit(7))
	if got.String() != "" {
		t.Errorf("Print(Exit(7)) wrote %q, want nothing", got.String())
	}
	if code := ExitCode(Exit(7)); code != 7 {
		t.Errorf("ExitCode(Exit(7)) = %d, want 7", code)
	}
}
