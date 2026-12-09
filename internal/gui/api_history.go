package gui

import (
	"context"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/history"
)

// Bound methods of the Git history windows: Show, Log and Compare.

func (w *Windows) ShowCommit(ctx context.Context) (history.CommitView, error) {
	show, err := callerAs[*history.ShowSession](w, ctx, "ShowCommit")
	if err != nil {
		return history.CommitView{}, err
	}
	return show.Commit()
}

func (w *Windows) CommitChanges(ctx context.Context, parent int) ([]history.FileChange, error) {
	show, err := callerAs[*history.ShowSession](w, ctx, "CommitChanges")
	if err != nil {
		return nil, err
	}
	return show.Changes(parent)
}

func (w *Windows) OpenCommitFile(ctx context.Context, parent int, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openCommitFile(name, win, parent, path)
}

func (w *Windows) LogInfo(ctx context.Context) (history.LogInfo, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogInfo")
	if err != nil {
		return history.LogInfo{}, err
	}
	return log.Info(), nil
}

func (w *Windows) Commits(ctx context.Context, offset, n int) (history.CommitPage, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "Commits")
	if err != nil {
		return history.CommitPage{}, err
	}
	return log.Commits(offset, n)
}

func (w *Windows) LogCount(ctx context.Context) (int, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogCount")
	if err != nil {
		return 0, err
	}
	return log.Count()
}

func (w *Windows) LogCommit(ctx context.Context, hash string) (history.CommitView, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogCommit")
	if err != nil {
		return history.CommitView{}, err
	}
	return log.Commit(hash)
}

func (w *Windows) LogChanges(ctx context.Context, hash string, parent int) ([]history.FileChange, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogChanges")
	if err != nil {
		return nil, err
	}
	return log.Changes(hash, parent)
}

func (w *Windows) OpenLogFile(ctx context.Context, hash string, parent int, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openLogFile(name, win, hash, parent, path)
}

func (w *Windows) OpenLogShow(ctx context.Context, hash string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openLogShow(name, win, hash)
}

func (w *Windows) LogRowCopyChoices(ctx context.Context, hash, path string) ([]session.CopyChoice, error) {
	log, err := callerAs[*history.LogSession](w, ctx, "LogRowCopyChoices")
	if err != nil {
		return nil, err
	}
	return log.RowCopyChoices(hash, path)
}

func (w *Windows) RefreshLog(ctx context.Context) error {
	log, err := callerAs[*history.LogSession](w, ctx, "RefreshLog")
	if err != nil {
		return err
	}
	return log.Refresh()
}

func (w *Windows) RevCompareInfo(ctx context.Context) (history.RevCompareInfo, error) {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "RevCompareInfo")
	if err != nil {
		return history.RevCompareInfo{}, err
	}
	return cmp.Info(), nil
}

func (w *Windows) RevCounts(ctx context.Context) (history.RevCounts, error) {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "RevCounts")
	if err != nil {
		return history.RevCounts{}, err
	}
	return cmp.Counts()
}

func (w *Windows) RevChanges(ctx context.Context) ([]history.FileChange, error) {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "RevChanges")
	if err != nil {
		return nil, err
	}
	return cmp.Changes(), nil
}

func (w *Windows) OpenRevFile(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openRevFile(name, win, path)
}

func (w *Windows) OpenRevLog(ctx context.Context, which string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.openRevLog(name, win, which)
}

func (w *Windows) ReloadRevCompare(ctx context.Context) error {
	cmp, err := callerAs[*history.RevCompareSession](w, ctx, "ReloadRevCompare")
	if err != nil {
		return err
	}
	return cmp.Reload()
}
