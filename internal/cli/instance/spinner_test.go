package instance

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/clierr"
)

func TestSpin(t *testing.T) {
	for _, want := range []error{nil, errors.New("boom")} {
		ctx, cancel := context.WithCancelCause(context.Background())
		var stderr strings.Builder
		err := spin(cancel, strings.NewReader(""), &stderr, "Waiting...", func() error { return want })
		if err != want || ctx.Err() != nil {
			t.Errorf("spin = %v and cancelled: %v, want %v and nil", err, ctx.Err(), want)
		}
		cancel(nil)
	}
}

// TestSpinInterrupted checks that Ctrl+C cancels the action, and that spin waits
// for it to clean up.
func TestSpinInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	cleanedUp := errors.New("cleaned up")
	err := spin(cancel, strings.NewReader("\x03"), io.Discard, "Waiting...", func() error {
		<-ctx.Done()
		return cleanedUp
	})
	if err != cleanedUp {
		t.Errorf("spin = %v, want %v", err, cleanedUp)
	}
	var e *clierr.Error
	if !errors.As(context.Cause(ctx), &e) || e.Code != clierr.ExitInterrupted {
		t.Errorf("cause = %v, want code %d", context.Cause(ctx), clierr.ExitInterrupted)
	}
}
