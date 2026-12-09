package gui

import (
	"context"

	"github.com/hadi-susanto/mergediff/internal/session/conflicts"
)

// Bound methods of the Conflicts window (mergediff resolve).

func (w *Windows) Conflicts(ctx context.Context) (conflicts.ConflictList, error) {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return conflicts.ConflictList{}, err
	}
	res, err := as[*conflicts.ResolveSession](win, "Conflicts")
	if err != nil {
		return conflicts.ConflictList{}, err
	}
	list, err := res.Conflicts()
	list.Open = w.openMerges(name, false)
	return list, err
}

func (w *Windows) OpenMerge(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openMerge(name, win, path)
}

func (w *Windows) ShowChanges(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.showChanges(name, win, path)
}

func (w *Windows) UnsavedMerges(ctx context.Context) ([]string, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return nil, err
	}
	return w.openMerges(name, true), nil
}

func (w *Windows) AcceptSide(ctx context.Context, paths []string, side string) (conflicts.ConflictList, error) {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return conflicts.ConflictList{}, err
	}
	list, err := w.acceptSide(name, win, paths, side)
	list.Open = w.openMerges(name, false)
	return list, err
}

func (w *Windows) MergeCounts(ctx context.Context, path string) (conflicts.MergeCounts, error) {
	res, err := callerAs[*conflicts.ResolveSession](w, ctx, "MergeCounts")
	if err != nil {
		return conflicts.MergeCounts{}, err
	}
	return res.MergeCounts(path)
}

func (w *Windows) Edited(ctx context.Context, paths []string) ([]string, error) {
	res, err := callerAs[*conflicts.ResolveSession](w, ctx, "Edited")
	if err != nil {
		return nil, err
	}
	return res.Edited(paths)
}
