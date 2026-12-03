package gui

import (
	"context"
	"fmt"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// NavRow is one file row of a list window (directory diff, Conflicts
// window) in the order the list shows it, for moving between its files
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
	case *session.DirDiffSession, *session.ResolveSession:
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
// a list's files: a directory comparison's entry and a conflict's merge.
var navPrefixes = []string{entryKeyPrefix, mergeKeyPrefix}

// navPrefix returns the key prefix of a child that can move between its
// list's files, or "".
func navPrefix(key string) string {
	for _, p := range navPrefixes {
		if strings.HasPrefix(key, p) {
			return p
		}
	}
	return ""
}
