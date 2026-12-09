package gui

import (
	"context"
	"fmt"

	"github.com/hadi-susanto/mergediff/internal/session/conflicts"
)

// Bound methods of the Conflicts window (mergediff resolve).

// Conflicts re-reads the calling window's conflicts (mergediff resolve).
// Open lists the files it has open in merge windows.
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

// OpenMerge opens a text conflict of the calling Conflicts window in a
// merge window of its own, or focuses the one already showing it.
func (w *Windows) OpenMerge(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openMerge(name, win, path)
}

// ShowChanges opens a modify/delete conflict's changes in a diff window.
func (w *Windows) ShowChanges(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.showChanges(name, win, path)
}

// UnsavedMerges returns the files the calling window has open in merge
// windows with unsaved edits, so it can ask before closing them.
func (w *Windows) UnsavedMerges(ctx context.Context) ([]string, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return nil, err
	}
	return w.openMerges(name, true), nil
}

// AcceptSide resolves the calling window's conflicts at paths by taking
// side ("yours" or "theirs"; others are refused), and returns the
// refreshed list. Files open in a merge window are refused.
func (w *Windows) AcceptSide(ctx context.Context, paths []string, side string) (conflicts.ConflictList, error) {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return conflicts.ConflictList{}, err
	}
	list, err := w.acceptSide(name, win, paths, side)
	list.Open = w.openMerges(name, false)
	return list, err
}

// MergeCounts counts the conflicts and non-conflicting changes of a text
// conflict of the calling window, for its side panel.
func (w *Windows) MergeCounts(ctx context.Context, path string) (conflicts.MergeCounts, error) {
	res, err := callerAs[*conflicts.ResolveSession](w, ctx, "MergeCounts")
	if err != nil {
		return conflicts.MergeCounts{}, err
	}
	return res.MergeCounts(path)
}

// Edited returns those of paths (conflicts of the calling window) whose
// working-tree file was edited since Git stopped.
func (w *Windows) Edited(ctx context.Context, paths []string) ([]string, error) {
	res, err := callerAs[*conflicts.ResolveSession](w, ctx, "Edited")
	if err != nil {
		return nil, err
	}
	return res.Edited(paths)
}

// acceptSide resolves paths from window parent's resolve session, unless
// one of them is open (or opening) in a merge window.
// While it runs, those files' merge windows cannot open (errAccepting).
func (w *Windows) acceptSide(parent string, win *window, paths []string, side string) (conflicts.ConflictList, error) {
	w.mu.Lock()
	for _, p := range paths {
		k := childKey{parent, mergeKey(p)}
		if w.childLocked(parent, k.key) != nil || w.opening[k] > 0 {
			w.mu.Unlock()
			return conflicts.ConflictList{}, fmt.Errorf("%s: %w", p, errMergeOpen)
		}
		if w.accepting[k] {
			w.mu.Unlock()
			return conflicts.ConflictList{}, fmt.Errorf("%s: %w", p, errAccepting)
		}
	}
	for _, p := range paths {
		w.accepting[childKey{parent, mergeKey(p)}] = true
	}
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		for _, p := range paths {
			delete(w.accepting, childKey{parent, mergeKey(p)})
		}
		w.mu.Unlock()
	}()
	res, err := as[*conflicts.ResolveSession](win, "AcceptSide")
	if err != nil {
		return conflicts.ConflictList{}, err
	}
	return res.Accept(paths, side)
}
