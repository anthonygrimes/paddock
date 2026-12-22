package transfer

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"
)

// Send bundles src's branch and has deliver read the bundle as it is made.
func Send(ctx context.Context, src Source, deliver func(bundle io.Reader) error) error {
	pr, pw := io.Pipe()
	var stopped atomic.Bool // whether deliver returned before git was done
	bundled := make(chan error, 1)
	go func() {
		err := src.Repo.Bundle(ctx, src.Branch, pw)
		if stopped.Load() {
			err = nil // git failed because nobody was reading any more
		}
		pw.CloseWithError(err)
		bundled <- err
	}()

	err := deliver(pr)
	stopped.Store(true)
	_ = pr.Close()
	// If git failed then so did deliver, but only because its bundle was cut off.
	if gitErr := <-bundled; gitErr != nil {
		return fmt.Errorf("git could not bundle the branch: %w", gitErr)
	}
	return err
}
