package gui

import (
	"context"

	"github.com/hadi-susanto/mergediff/internal/dirdiff"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// Bound methods of the directory diff window (mergediff LEFTDIR RIGHTDIR).

// DirEntries waits for the calling window's directory comparison and
// returns its entries. The frontend shows progress meanwhile.
func (w *Windows) DirEntries(ctx context.Context) ([]dirdiff.Entry, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirEntries")
	if err != nil {
		return nil, err
	}
	entries, err := dir.DirEntries()
	if err == nil && entries == nil {
		entries = []dirdiff.Entry{}
	}
	return entries, err
}

// DirStats returns the line counts of the calling window's directory
// comparison computed since the previous call.
func (w *Windows) DirStats(ctx context.Context) (dirdiff.StatsBatch, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirStats")
	if err != nil {
		return dirdiff.StatsBatch{}, err
	}
	return dir.DirStats()
}

// DirProgress reports how far the calling window's directory comparison got.
func (w *Windows) DirProgress(ctx context.Context) (dirdiff.Snapshot, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirProgress")
	if err != nil {
		return dirdiff.Snapshot{}, err
	}
	return dir.DirProgress(), nil
}

// OpenEntry opens a file of the calling window's directory comparison
// (path relative, "/" separators) in a diff window of its own, or focuses
// the window already showing it.
func (w *Windows) OpenEntry(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openEntry(name, win, path)
}

// UnsavedEntries returns the files the calling directory window has open
// in diff windows with unsaved edits, so it can ask before closing them.
func (w *Windows) UnsavedEntries(ctx context.Context) ([]string, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return nil, err
	}
	return w.openChildren(name, session.KeyEntry, true), nil
}

// DirRecheck compares again the calling directory window's entries saved
// from their diff windows since the last call, and returns them.
func (w *Windows) DirRecheck(ctx context.Context) ([]session.EntryUpdate, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirRecheck")
	if err != nil {
		return nil, err
	}
	return dir.Rechecks()
}
