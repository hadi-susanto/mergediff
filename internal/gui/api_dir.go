package gui

import (
	"context"

	"github.com/hadi-susanto/mergediff/internal/dirdiff"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// Bound methods of the directory diff window (mergediff LEFTDIR RIGHTDIR).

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

func (w *Windows) DirStats(ctx context.Context) (dirdiff.StatsBatch, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirStats")
	if err != nil {
		return dirdiff.StatsBatch{}, err
	}
	return dir.DirStats()
}

func (w *Windows) DirProgress(ctx context.Context) (dirdiff.Snapshot, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirProgress")
	if err != nil {
		return dirdiff.Snapshot{}, err
	}
	return dir.DirProgress(), nil
}

func (w *Windows) OpenEntry(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openEntry(name, win, path)
}

func (w *Windows) UnsavedEntries(ctx context.Context) ([]string, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return nil, err
	}
	return w.openChildren(name, session.KeyEntry, true), nil
}

func (w *Windows) DirRecheck(ctx context.Context) ([]session.EntryUpdate, error) {
	dir, err := callerAs[*session.DirDiffSession](w, ctx, "DirRecheck")
	if err != nil {
		return nil, err
	}
	return dir.Rechecks()
}
