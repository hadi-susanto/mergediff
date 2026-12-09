package history

import (
	"context"
	"time"

	"github.com/hadi-susanto/mergediff/internal/crash"
)

// pending is a result computed in the background (a Log or Compare
// window's count): Wait blocks until it is done, Peek looks without
// blocking, Cancel stops it and Stop also waits for it to return.
type pending[T any] struct {
	ready  chan struct{} // closed once val and err are set
	val    T
	err    error
	cancel context.CancelFunc
}

// startPending runs f in the background with a context that ends with
// parent or Cancel.
func startPending[T any](parent context.Context, f func(context.Context) (T, error)) *pending[T] {
	ctx, cancel := context.WithCancel(parent)
	p := &pending[T]{ready: make(chan struct{}), cancel: cancel}
	crash.Go(func() {
		defer close(p.ready)
		defer cancel()
		p.val, p.err = f(ctx)
	})
	return p
}

// Wait blocks until the result is there.
func (p *pending[T]) Wait() (T, error) {
	<-p.ready
	return p.val, p.err
}

// Peek returns the result and true once it is there, without blocking.
func (p *pending[T]) Peek() (T, error, bool) {
	select {
	case <-p.ready:
		return p.val, p.err, true
	default:
		var zero T
		return zero, nil, false
	}
}

// Cancel stops the work; Wait then returns what it returned.
func (p *pending[T]) Cancel() { p.cancel() }

// closeWait bounds how long Stop waits for the stopped work to return.
const closeWait = 3 * time.Second

// Stop cancels the work and waits, at most closeWait, for it to return.
// exec.CommandContext kills git from a goroutine, and closing the main
// window exits the process right after the sessions are closed: without
// the wait, git would be left running.
func (p *pending[T]) Stop() {
	p.cancel()
	select {
	case <-p.ready:
	case <-time.After(closeWait):
	}
}
