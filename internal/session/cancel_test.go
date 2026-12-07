package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// blockingCounts makes the background counts wait until their context
// ends, and returns the contexts they were started with.
func blockingCounts(t *testing.T) <-chan context.Context {
	t.Helper()
	started := make(chan context.Context, 8)
	oldLog, oldAhead := countCommits, countAhead
	countCommits = func(ctx context.Context, _ *githistory.Repo, _ githistory.Range, _ []string) (int, error) {
		started <- ctx
		<-ctx.Done()
		return 0, ctx.Err()
	}
	countAhead = func(ctx context.Context, _ *githistory.Repo, _ githistory.Compared, _ []string) (int, int, error) {
		started <- ctx
		<-ctx.Done()
		return 0, 0, ctx.Err()
	}
	t.Cleanup(func() { countCommits, countAhead = oldLog, oldAhead })
	return started
}

func next(t *testing.T, started <-chan context.Context) context.Context {
	t.Helper()
	select {
	case ctx := <-started:
		return ctx
	case <-time.After(5 * time.Second):
		t.Fatal("no count started")
		return nil
	}
}

func waitDone(t *testing.T, ctx context.Context, what string) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Errorf("%s: the count was not stopped", what)
	}
}

// TestLogCountsStop: F5 stops the count it replaces, and closing the window
// (Close) stops the running one, so git processes never pile up.
func TestLogCountsStop(t *testing.T) {
	started := blockingCounts(t)
	h := testrepo.Linear(t, LogPageSize+10) // more than a page: counted in the background
	s, err := StartLog(h.Dir, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	first := next(t, started)
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	second := next(t, started)
	waitDone(t, first, "Refresh")
	if second.Err() != nil {
		t.Fatal("the new count was stopped too")
	}
	s.Close()
	waitDone(t, second, "Close")
}

func TestRevCompareCountsStop(t *testing.T) {
	started := blockingCounts(t)
	h := testrepo.History(t)
	s, err := StartRevCompare(h.Dir, "feature", "main", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := next(t, started)
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	second := next(t, started)
	waitDone(t, first, "Reload")
	s.Close()
	waitDone(t, second, "Close")
}

// TestLogFailedRefreshKeepsList: a Refresh that fails half way (git log
// cannot read the history) leaves the window's list and count as they were.
func TestLogFailedRefreshKeepsList(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartLog(h.Dir, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Commits(0, 100)
	if err != nil || len(before.Commits) != 6 {
		t.Fatalf("Commits = %+v, %v", before, err)
	}
	root := h.Commit["root"]
	if err := os.Remove(filepath.Join(h.Dir, ".git", "objects", root[:2], root[2:])); err != nil {
		t.Skipf("root is not a loose object: %v", err)
	}
	if err := s.Refresh(); err == nil {
		t.Fatal("Refresh with a missing commit succeeded")
	}
	after, err := s.Commits(0, 100)
	if err != nil || len(after.Commits) != 6 || after.Total != 6 {
		t.Errorf("after a failed Refresh: Commits = %d rows, total %d, %v; want the 6 from before", len(after.Commits), after.Total, err)
	}
	if n, err := s.Count(); n != 6 || err != nil {
		t.Errorf("Count = %d, %v; want 6", n, err)
	}
	if _, err := s.ShowFor(h.Commit["change"]); err != nil { // still listed
		t.Errorf("ShowFor(change) = %v", err)
	}
}
