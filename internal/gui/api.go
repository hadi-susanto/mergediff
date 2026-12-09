package gui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/hadi-susanto/mergediff/internal/diff"
	"github.com/hadi-susanto/mergediff/internal/dirdiff"
	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/conflicts"
	"github.com/hadi-susanto/mergediff/internal/session/history"
)

// errWrongMode is returned for a bound call the calling window's kind of
// session does not serve, e.g. DirEntries from a merge window. The
// frontend never makes such calls.
var errWrongMode = errors.New("not available in this window")

// as returns the calling window's session as a T, or errWrongMode naming
// method.
func as[T session.Session](win *window, method string) (T, error) {
	s, ok := win.session().(T)
	if !ok {
		var zero T
		return zero, fmt.Errorf("%s: %w", method, errWrongMode)
	}
	return s, nil
}

// callerAs returns the calling window's session as T, or an error
// wrapping errWrongMode naming method: what most bound methods start with.
func callerAs[T session.Session](w *Windows, ctx context.Context, method string) (T, error) {
	win, err := w.caller(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	return as[T](win, method)
}

// The exported methods below are bound to the frontend. Each one finds the
// calling window's state and uses its session; the leading context is
// supplied by Wails and does not appear in the generated bindings.

// LoadSession returns what the calling window shows: its session's View.
func (w *Windows) LoadSession(ctx context.Context) (session.View, error) {
	win, err := w.caller(ctx)
	if err != nil {
		return session.View{}, err
	}
	return win.session().View(), nil
}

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

// UnsavedEntries returns the files the calling directory window has open
// in diff windows with unsaved edits, so it can ask before closing them.
func (w *Windows) UnsavedEntries(ctx context.Context) ([]string, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return nil, err
	}
	return w.openChildren(name, session.KeyEntry, true), nil
}

// OpenChildren returns the files the calling list window has open in child
// windows (diff, merge, Show changes, a commit's file, a Log window's file
// or commit, a compare window's file or log), so it can ask before closing
// them with it.
func (w *Windows) OpenChildren(ctx context.Context) ([]string, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return nil, err
	}
	return w.openWindows(name), nil
}

// SetDirty records whether the calling merge window's result, or a diff
// window's panes, have unsaved edits.
func (w *Windows) SetDirty(ctx context.Context, dirty bool) error {
	win, err := w.caller(ctx)
	if err != nil {
		return err
	}
	win.SetDirty(dirty)
	return nil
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

// Save writes the calling window's merge result. A Conflicts-window merge
// whose file changed on disk since it opened fails with
// session.ErrChangedOnDisk (error code changedOnDisk) unless force is set.
func (w *Windows) Save(ctx context.Context, result string, force bool) error {
	win, err := w.caller(ctx)
	if err != nil {
		return err
	}
	m, err := as[*session.MergeSession](win, "Save")
	if err != nil {
		return err
	}
	return m.Save(result, force)
}

// sideSaver is a session whose panes Save writes per side: a diff (its
// files) or the scratch window (refused for now).
type sideSaver interface {
	session.Session
	SaveSide(side, text string, force bool) error
}

// sideOpener is a session whose panes Load fills per side: a diff (the
// pane switches to the file) or the scratch window (text only).
type sideOpener interface {
	session.Session
	OpenSide(side, path string) (session.PaneFile, error)
	SidePath(side string) string
}

// OpenFile shows the system file dialog over the calling window, starting
// in the directory of the file behind side ("left" or "right"), and loads
// the chosen file into that side (OpenSide). Cancelling returns an empty
// PaneFile (Path ""). Too large, binary and non-UTF-8 files are refused
// with their errors, and the side is unchanged.
func (w *Windows) OpenFile(ctx context.Context, side string) (session.PaneFile, error) {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return session.PaneFile{}, err
	}
	return w.openFile(name, win, side)
}

// openFile is OpenFile for window name.
func (w *Windows) openFile(name string, win *window, side string) (session.PaneFile, error) {
	s, err := as[sideOpener](win, "OpenFile")
	if err != nil {
		return session.PaneFile{}, err
	}
	if side != session.SideLeft && side != session.SideRight {
		return session.PaneFile{}, fmt.Errorf("unknown side %q", side)
	}
	dir := ""
	if p := s.SidePath(side); p != "" {
		dir = filepath.Dir(p)
	}
	path, err := w.pickFile(name, "Open "+side+" file", dir)
	if err != nil {
		return session.PaneFile{}, fmt.Errorf("file dialog: %w", err)
	}
	if path == "" {
		return session.PaneFile{}, nil
	}
	return s.OpenSide(side, path)
}

// SaveSide writes the calling diff window's pane side ("left" or "right").
// A refusal (session.ErrNotSaveable) and a file changed on disk
// (session.ErrChangedOnDisk) reach the frontend with an error code
// (marshalError), so it can tell them apart without reading the message.
//
// A window opened from a directory comparison tells its list, which
// compares that entry again (DirRecheck).
func (w *Windows) SaveSide(ctx context.Context, side, text string, force bool) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	s, err := as[sideSaver](win, "SaveSide")
	if err != nil {
		return err
	}
	if err := s.SaveSide(side, text, force); err != nil {
		return err
	}
	w.entrySaved(name, s)
	return nil
}

// copyChooser is a session whose panes have a copy-path menu: a diff
// ("left", "right") or a merge ("result").
type copyChooser interface {
	session.Session
	CopyChoices(pane string) ([]session.CopyChoice, error)
}

// CopyChoices lists the ways to copy the path of the file behind the
// calling window's pane: file name, path from the common folder, from the
// repository root, and full path (disabled ones with a reason).
func (w *Windows) CopyChoices(ctx context.Context, pane string) ([]session.CopyChoice, error) {
	s, err := callerAs[copyChooser](w, ctx, "CopyChoices")
	if err != nil {
		return nil, err
	}
	return s.CopyChoices(pane)
}

// rowCopyChooser is a list window whose selected row has a copy-path menu:
// a directory comparison, the Conflicts window or a Show window.
type rowCopyChooser interface {
	session.Session
	RowCopyChoices(path string) ([]session.CopyChoice, error)
}

// RowCopyChoices lists the ways to copy the path of the calling list
// window's file at path (a directory comparison's entry or a conflicted
// file), disabled ones with a reason.
func (w *Windows) RowCopyChoices(ctx context.Context, path string) ([]session.CopyChoice, error) {
	s, err := callerAs[rowCopyChooser](w, ctx, "RowCopyChoices")
	if err != nil {
		return nil, err
	}
	return s.RowCopyChoices(path)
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

// Quit closes the calling window. For the main window the process then
// exits with code; a child window just closes.
func (w *Windows) Quit(ctx context.Context, code int) error {
	win, err := w.caller(ctx)
	if err != nil {
		return err
	}
	win.Quit(code)
	return nil
}

// GuardClose turns the calling window's close guard on or off.
func (w *Windows) GuardClose(ctx context.Context, on bool) error {
	win, err := w.caller(ctx)
	if err != nil {
		return err
	}
	win.GuardClose(on)
	return nil
}

// CloseRequestSeen acknowledges the calling window's close request.
func (w *Windows) CloseRequestSeen(ctx context.Context) error {
	win, err := w.caller(ctx)
	if err != nil {
		return err
	}
	win.CloseRequestSeen()
	return nil
}

// Settings returns the effective settings of the calling window.
func (w *Windows) Settings(ctx context.Context) (map[string]string, error) {
	win, err := w.caller(ctx)
	if err != nil {
		return nil, err
	}
	return win.settingValues(), nil
}

// TextPair is two texts to diff by character (CharDiffs).
type TextPair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// CharDiffs returns the character-level differences of each pair, in
// order: a pane's chunks in one call, rather than one call per chunk.
func (w *Windows) CharDiffs(pairs []TextPair) [][]diff.Span {
	out := make([][]diff.Span, len(pairs))
	for i, p := range pairs {
		out[i] = diff.Chars(p.Left, p.Right)
		if out[i] == nil {
			out[i] = []diff.Span{}
		}
	}
	return out
}

// Compare diffs two texts for the scratch view.
func (w *Windows) Compare(left, right string) ([]merge.Chunk, error) {
	return session.Compare(left, right)
}

// Version returns the build version for the status bar.
func (w *Windows) Version() string {
	return w.version
}
