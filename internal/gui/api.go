package gui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/hadi-susanto/mergediff/internal/diff"
	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/session"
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

// DirStats returns the line counts of the calling window's directory

// comparison computed since the previous call.

// DirProgress reports how far the calling window's directory comparison got.

// OpenEntry opens a file of the calling window's directory comparison

// (path relative, "/" separators) in a diff window of its own, or focuses

// the window already showing it.

// Conflicts re-reads the calling window's conflicts (mergediff resolve).

// Open lists the files it has open in merge windows.

// OpenMerge opens a text conflict of the calling Conflicts window in a

// merge window of its own, or focuses the one already showing it.

// ShowCommit returns the header of the commit the calling Show window lists:

// its message, refs and parents.

// CommitChanges returns the files the calling Show window's commit changed

// against its parent number parent (0-based; a root commit has one, the

// empty tree).

// OpenCommitFile opens a file of the calling Show window's commit, compared

// with its parent number parent, in a read-only diff window of its own, or

// focuses the window already showing it.

// LogInfo returns the calling Log window's range as typed, its PATH limits

// and its -n limit.

// Commits returns up to n commits of the calling Log window's list from

// offset, with the total when it is known.

// LogCount waits for the number of commits in the calling Log window's range

// (counted in the background) and returns it.

// LogCommit returns the header of a commit the calling Log window lists.

// LogChanges returns the files a commit the calling Log window lists changed

// against its parent number parent (0-based).

// OpenLogFile opens a file of a commit the calling Log window lists in a

// read-only diff window of its own, or focuses the window already showing it.

// OpenLogShow opens a commit the calling Log window lists in a Show window

// of its own, or focuses the one already showing it.

// LogRowCopyChoices lists the ways to copy the path of a file of a commit

// the calling Log window lists.

// RefreshLog resolves the calling Log window's range again and drops what it

// read (F5): new commits show.

// RevCompareInfo returns the calling compare window's header: both

// revisions, the merge base and the commit counts so far.

// RevCounts waits for the calling compare window's commit counts.

// RevChanges returns the files that differ between the calling compare

// window's revisions.

// OpenRevFile opens a file the calling compare window lists in a read-only

// diff window.

// OpenRevLog opens the commits of one of the calling compare window's

// counts ("ahead": A..B, "behind": B..A) in a log window.

// ReloadRevCompare resolves the calling compare window's names again and

// reads its list and counts again (F5).

// ShowChanges opens a modify/delete conflict's changes in a diff window.

// UnsavedMerges returns the files the calling window has open in merge

// windows with unsaved edits, so it can ask before closing them.

// UnsavedEntries returns the files the calling directory window has open

// in diff windows with unsaved edits, so it can ask before closing them.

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

// MergeCounts counts the conflicts and non-conflicting changes of a text

// conflict of the calling window, for its side panel.

// Edited returns those of paths (conflicts of the calling window) whose

// working-tree file was edited since Git stopped.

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
