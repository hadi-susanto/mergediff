package gui

import (
	"context"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/history"
)

// Bound methods of the Git history windows: Show, Log and Compare.

// ShowCommit returns the header of the commit the calling Show window lists:
// its message, refs and parents.
func (w *Windows) ShowCommit(ctx context.Context) (history.CommitView, error) {
	show, err := callerAs[*history.ShowSession](w, ctx, "ShowCommit")
	if err != nil {
		return history.CommitView{}, err
	}
	return show.Commit()
}

// CommitChanges returns the files the calling Show window's commit changed
// against its parent number parent (0-based; a root commit has one, the
// empty tree).
func (w *Windows) CommitChanges(ctx context.Context, parent int) ([]history.FileChange, error) {
	show, err := callerAs[*history.ShowSession](w, ctx, "CommitChanges")
	if err != nil {
		return nil, err
	}
	return show.Changes(parent)
}

// OpenCommitFile opens a file of the calling Show window's commit, compared
// with its parent number parent, in a read-only diff window of its own, or
// focuses the window already showing it.
func (w *Windows) OpenCommitFile(ctx context.Context, parent int, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openCommitFile(name, win, parent, path)
}

// LogInfo returns the calling Log window's range as typed, its PATH limits
// and its -n limit.
func (w *Windows) LogInfo(ctx context.Context) (history.LogInfo, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogInfo")
	if err != nil {
		return history.LogInfo{}, err
	}
	return log.Info(), nil
}

// Commits returns up to n commits of the calling Log window's list from
// offset, with the total when it is known.
func (w *Windows) Commits(ctx context.Context, offset, n int) (history.CommitPage, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "Commits")
	if err != nil {
		return history.CommitPage{}, err
	}
	return log.Commits(offset, n)
}

// LogCount waits for the number of commits in the calling Log window's range
// (counted in the background) and returns it.
func (w *Windows) LogCount(ctx context.Context) (int, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogCount")
	if err != nil {
		return 0, err
	}
	return log.Count()
}

// LogCommit returns the header of a commit the calling Log window lists.
func (w *Windows) LogCommit(ctx context.Context, hash string) (history.CommitView, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogCommit")
	if err != nil {
		return history.CommitView{}, err
	}
	return log.Commit(hash)
}

// LogChanges returns the files a commit the calling Log window lists changed
// against its parent number parent (0-based).
func (w *Windows) LogChanges(ctx context.Context, hash string, parent int) ([]history.FileChange, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogChanges")
	if err != nil {
		return nil, err
	}
	return log.Changes(hash, parent)
}

// OpenLogFile opens a file of a commit the calling Log window lists in a
// read-only diff window of its own, or focuses the window already showing it.
func (w *Windows) OpenLogFile(ctx context.Context, hash string, parent int, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openLogFile(name, win, hash, parent, path)
}

// OpenLogShow opens a commit the calling Log window lists in a Show window
// of its own, or focuses the one already showing it.
func (w *Windows) OpenLogShow(ctx context.Context, hash string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openLogShow(name, win, hash)
}

// LogRowCopyChoices lists the ways to copy the path of a file of a commit
// the calling Log window lists.
func (w *Windows) LogRowCopyChoices(ctx context.Context, hash, path string) ([]session.CopyChoice, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogRowCopyChoices")
	if err != nil {
		return nil, err
	}
	return log.RowCopyChoices(hash, path)
}

// RefreshLog resolves the calling Log window's range again and drops what it
// read (F5): new commits show.
func (w *Windows) RefreshLog(ctx context.Context) error {
	log, err := callerAs[*history.LogSession](w, ctx, "RefreshLog")
	if err != nil {
		return err
	}
	return log.Refresh()
}

// RevCompareInfo returns the calling compare window's header: both
// revisions, the merge base and the commit counts so far.
func (w *Windows) RevCompareInfo(ctx context.Context) (history.RevCompareInfo, error) {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "RevCompareInfo")
	if err != nil {
		return history.RevCompareInfo{}, err
	}
	return cmp.Info(), nil
}

// RevCounts waits for the calling compare window's commit counts.
func (w *Windows) RevCounts(ctx context.Context) (history.RevCounts, error) {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "RevCounts")
	if err != nil {
		return history.RevCounts{}, err
	}
	return cmp.Counts()
}

// RevChanges returns the files that differ between the calling compare
// window's revisions.
func (w *Windows) RevChanges(ctx context.Context) ([]history.FileChange, error) {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "RevChanges")
	if err != nil {
		return nil, err
	}
	return cmp.Changes(), nil
}

// OpenRevFile opens a file the calling compare window lists in a read-only
// diff window.
func (w *Windows) OpenRevFile(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openRevFile(name, win, path)
}

// OpenRevLog opens the commits of one of the calling compare window's
// counts ("ahead": A..B, "behind": B..A) in a log window.
func (w *Windows) OpenRevLog(ctx context.Context, which string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openRevLog(name, win, which)
}

// ReloadRevCompare resolves the calling compare window's names again and
// reads its list and counts again (F5).
func (w *Windows) ReloadRevCompare(ctx context.Context) error {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "ReloadRevCompare")
	if err != nil {
		return err
	}
	return cmp.Reload()
}
