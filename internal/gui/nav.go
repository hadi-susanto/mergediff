package gui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// NavRow is one file row of a list window (directory diff, Conflicts
// window, Show) in the order the list shows it, for moving between its files
// from a file window (F7 pressed twice at the last change).
type NavRow struct {
	Path string `json:"path"`
	// Openable: the list would open the row in a window of its own (not
	// binary, not resolved, ...).
	Openable bool `json:"openable"`
}

// SetNavOrder records the calling list window's files in the order it
// shows them (filter, chips, grouping and folded groups applied). File
// windows opened from it move through this order.
func (w *Windows) SetNavOrder(ctx context.Context, rows []NavRow) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.setNavOrder(name, win, rows)
}

// setNavOrder records list window name's file order.
func (w *Windows) setNavOrder(name string, win *window, rows []NavRow) error {
	switch win.session().(type) {
	case *session.DirDiffSession, *session.ResolveSession, *session.ShowSession, *session.RevCompareSession:
	default:
		return fmt.Errorf("SetNavOrder: %w", errWrongMode)
	}
	w.mu.Lock()
	w.navOrder[name] = append([]NavRow(nil), rows...)
	w.mu.Unlock()
	return nil
}

// adjacent returns the path of the next (dir 1) or previous (dir -1)
// openable row after current in order that is not taken (open in another
// window), or "" when there is none or current is not in order.
func adjacent(order []NavRow, current string, dir int, taken func(string) bool) string {
	at := -1
	for i, r := range order {
		if r.Path == current {
			at = i
			break
		}
	}
	if at < 0 || (dir != 1 && dir != -1) {
		return ""
	}
	for i := at + dir; i >= 0 && i < len(order); i += dir {
		if r := order[i]; r.Openable && !taken(r.Path) {
			return r.Path
		}
	}
	return ""
}

// navPrefixes are the child-window keys that take part in moving between
// a list's files: a directory comparison's entry and a conflict's merge (a
// commit's files are keyed commit:<n>:, see navPrefix).
var navPrefixes = []string{entryKeyPrefix, mergeKeyPrefix, compareKeyPrefix}

// navPrefix returns the key prefix of a child that can move between its
// list's files, or "". A commit's file window keeps the parent it is
// compared with in the prefix ("commit:1:"), so the path that follows is
// the list's own.
func navPrefix(key string) string {
	for _, p := range navPrefixes {
		if strings.HasPrefix(key, p) {
			return p
		}
	}
	if rest, ok := strings.CutPrefix(key, commitKeyPrefix); ok {
		if i := strings.IndexByte(rest, ':'); i > 0 {
			return commitKeyPrefix + rest[:i+1]
		}
	}
	return ""
}

// commitParent is the parent number in a "commit:<n>:" prefix.
func commitParent(prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(prefix, commitKeyPrefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSuffix(rest, ":"))
	return n, err == nil
}

// Adjacent is the file a file window would move to (AdjacentFile).
type Adjacent struct {
	// InList: the window shows a file of a list window (a directory
	// comparison's entry or a conflict's merge) and can move between its
	// files. False for other windows: F7 at the last change does nothing.
	InList bool `json:"inList"`
	// Path is the next / previous file's path in the list; "" when there is
	// none.
	Path string `json:"path"`
}

// Errors of SwitchFile the frontend shows.
var (
	errNotAdjacent   = errors.New("not a file the list can open here")
	errOpenElsewhere = errors.New("it is open in another window")
)

// navChild describes file window name for moving between its list's
// files: its parent list window, its key prefix, the path it shows and the
// list's order. ok is false when it does not take part: not a child, a
// Show changes window, a directory entry switched to another file with
// Load, or a list that has not sent its order yet.
func (w *Windows) navChild(name string) (parent, prefix, path string, order []NavRow, ok bool) {
	w.mu.Lock()
	e := w.wins[name]
	if e != nil && e.parent != "" && w.wins[e.parent] != nil {
		parent, prefix = e.parent, navPrefix(e.key)
		path = strings.TrimPrefix(e.key, prefix)
		order, ok = w.navOrder[e.parent]
	}
	w.mu.Unlock()
	if !ok || prefix == "" {
		return "", "", "", nil, false
	}
	if u, isU := e.win.session().(untier); isU && u.Untied() {
		return "", "", "", nil, false
	}
	return parent, prefix, path, order, true
}

// taken reports whether parent has a child window showing prefix+path.
func (w *Windows) taken(parent, prefix string) func(string) bool {
	return func(path string) bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.childLocked(parent, prefix+path) != nil
	}
}

// AdjacentFile returns the file the calling file window would move to:
// the next (dir 1) or previous (dir -1) file of its list that can be
// opened and is not open in another window.
func (w *Windows) AdjacentFile(ctx context.Context, dir int) (Adjacent, error) {
	name, _, err := w.callerName(ctx)
	if err != nil {
		return Adjacent{}, err
	}
	return w.adjacentFile(name, dir), nil
}

func (w *Windows) adjacentFile(name string, dir int) Adjacent {
	parent, prefix, path, order, ok := w.navChild(name)
	if !ok {
		return Adjacent{}
	}
	return Adjacent{InList: true, Path: adjacent(order, path, dir, w.taken(parent, prefix))}
}

// SwitchFile makes the calling file window show path, another file of its
// list, instead of its file: the session is built as when the list opens
// it, the window is re-keyed (the list then knows it as path's window) and
// the list is told. The frontend settles unsaved edits first and reloads
// afterwards.
func (w *Windows) SwitchFile(ctx context.Context, path string) error {
	name, win, err := w.callerName(ctx)
	if err != nil {
		return err
	}
	return w.switchFile(name, win, path)
}

func (w *Windows) switchFile(name string, win *window, path string) error {
	parent, prefix, current, order, ok := w.navChild(name)
	if !ok {
		return fmt.Errorf("SwitchFile: %w", errWrongMode)
	}
	listed := false
	for _, r := range order {
		if r.Path == path {
			listed = r.Openable
			break
		}
	}
	if !listed || path == current {
		return fmt.Errorf("%s: %w", path, errNotAdjacent)
	}
	if w.taken(parent, prefix)(path) {
		return fmt.Errorf("%s: %w", path, errOpenElsewhere)
	}
	list, err := w.byName(parent)
	if err != nil {
		return err
	}
	release, err := w.reserve(parent, prefix+path)
	if err != nil {
		return err
	}
	defer release()
	sess, err := w.navSession(list, prefix, path)
	if err != nil {
		return err
	}
	w.mu.Lock()
	e := w.wins[name]
	switch {
	case e == nil:
		err = fmt.Errorf("window %s: %w", name, errUnknownWindow)
	case w.childLocked(parent, prefix+path) != nil:
		err = fmt.Errorf("%s: %w", path, errOpenElsewhere)
	case w.accepting[childKey{parent, prefix + path}]:
		err = fmt.Errorf("%s: %w", path, errAccepting)
	default:
		// Key and session change together: a call that reads both
		// (entrySaved) never sees the new key with the old session.
		e.key = prefix + path
		e.win.switchTo(sess)
	}
	w.mu.Unlock()
	if err != nil {
		return err
	}
	w.setTitle(name, windowTitle(sess.View()))
	w.emit(childSwitchedEvent(parent), path)
	if prefix == mergeKeyPrefix {
		// The lock moved from the old file's row to the new one.
		w.emit(conflictsChangedEvent(parent))
	}
	return nil
}

// navSession builds the session list window list would open for path:
// a directory comparison's entry, a conflict's merge, a commit's file or
// a file of a comparison.
func (w *Windows) navSession(list *window, prefix, path string) (session.Session, error) {
	if parent, ok := commitParent(prefix); ok {
		show, err := as[*session.ShowSession](list, "SwitchFile")
		if err != nil {
			return nil, err
		}
		return show.OpenFile(parent, path)
	}
	if prefix == compareKeyPrefix {
		cmp, err := as[*session.RevCompareSession](list, "SwitchFile")
		if err != nil {
			return nil, err
		}
		return cmp.OpenFile(path)
	}
	if prefix == mergeKeyPrefix {
		res, err := as[*session.ResolveSession](list, "SwitchFile")
		if err != nil {
			return nil, err
		}
		return res.Merge(path)
	}
	dir, err := as[*session.DirDiffSession](list, "SwitchFile")
	if err != nil {
		return nil, err
	}
	return dir.Entry(path)
}
