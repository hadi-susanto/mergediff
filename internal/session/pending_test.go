package session

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPending(t *testing.T) {
	release := make(chan struct{})
	p := startPending(context.Background(), func(ctx context.Context) (int, error) {
		<-release
		return 7, nil
	})
	if _, _, done := p.Peek(); done {
		t.Fatal("Peek: done before the work returned")
	}
	close(release)
	if n, err := p.Wait(); n != 7 || err != nil {
		t.Fatalf("Wait = %d, %v; want 7, nil", n, err)
	}
	if n, err, done := p.Peek(); !done || n != 7 || err != nil {
		t.Errorf("Peek = %d, %v, %v; want 7, nil, true", n, err, done)
	}
}

// TestPendingStop: Stop cancels the work and returns only once it has
// returned, so a killed git is gone before the process exits.
func TestPendingStop(t *testing.T) {
	returned := false
	p := startPending(context.Background(), func(ctx context.Context) (int, error) {
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond) // as git being killed
		returned = true
		return 0, ctx.Err()
	})
	p.Stop()
	if !returned {
		t.Error("Stop returned before the work did")
	}
	if _, err := p.Wait(); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait after Stop = %v, want context.Canceled", err)
	}
}

// TestPendingParent: the work ends with its parent context (the window's).
func TestPendingParent(t *testing.T) {
	parent, end := context.WithCancel(context.Background())
	p := startPending(parent, func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	end()
	select {
	case <-p.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("the work did not stop with its parent")
	}
}
