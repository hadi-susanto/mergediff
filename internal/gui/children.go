package gui

import (
	"strings"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// childKind describes one kind of child window, by its key prefix
// (session.Key*). Its session is built by the list window's session
// (session.Parent.Child), so the window layer knows no list's types.
type childKind struct {
	prefix string
	// nav: the window can move to its list's next / previous file
	// (AdjacentFile, SwitchFile).
	nav bool
	// navPrefix, when set, is the part of a key that stays when the window
	// moves to another file (default: prefix).
	navPrefix func(key string) string
	// reserve: AcceptSide may not resolve the file while its window opens
	// (Windows.reserve), and the list shows the window as a lock: it is
	// told when the window opens, closes or switches (conflicts-changed).
	reserve bool
	// label turns the rest of a key into what "open windows" questions
	// show (default: the rest, a path).
	label func(rest string) string
}

// childKinds are every kind of child window.
var childKinds = []childKind{
	{prefix: session.KeyEntry, nav: true},
	{prefix: session.KeyMerge, nav: true, reserve: true},
	{prefix: session.KeyChanges},
	// "commit:<n>:<path>": moving keeps the parent number n.
	{prefix: session.KeyCommit, nav: true, navPrefix: commitNavPrefix, label: func(rest string) string {
		_, path, _ := strings.Cut(rest, ":")
		return path
	}},
	// "logfile:<hash>:<n>:<path>": a Log window's files change with the
	// selected commit, so they take no part in next file.
	{prefix: session.KeyLogFile, label: func(rest string) string {
		hash, rest, _ := strings.Cut(rest, ":")
		_, path, _ := strings.Cut(rest, ":")
		return shortHash(hash) + ":" + path
	}},
	{prefix: session.KeyShow, label: func(hash string) string { return "commit " + shortHash(hash) }},
	{prefix: session.KeyCompare, nav: true},
	{prefix: session.KeyLog, label: func(spec string) string { return "log " + spec }},
}

// kindOf returns the kind of child window key.
func kindOf(key string) (childKind, bool) {
	for _, k := range childKinds {
		if strings.HasPrefix(key, k.prefix) {
			return k, true
		}
	}
	return childKind{}, false
}

// commitNavPrefix keeps "commit:<n>:" of a Show window's file key.
func commitNavPrefix(key string) string {
	rest := strings.TrimPrefix(key, session.KeyCommit)
	if i := strings.IndexByte(rest, ':'); i > 0 {
		return session.KeyCommit + rest[:i+1]
	}
	return ""
}

// navPrefix returns the key prefix of a child that can move between its
// list's files, or "".
func navPrefix(key string) string {
	k, ok := kindOf(key)
	switch {
	case !ok || !k.nav:
		return ""
	case k.navPrefix != nil:
		return k.navPrefix(key)
	}
	return k.prefix
}

// openKey opens the child window key of list window parent (whose state is
// win), or focuses the one already showing it; method names the bound call
// for errors.
func (w *Windows) openKey(parent string, win *window, key, method string) error {
	if w.focusChild(parent, key) {
		return nil
	}
	list, err := as[session.Parent](win, method)
	if err != nil {
		return err
	}
	k, _ := kindOf(key)
	if k.reserve {
		release, err := w.reserve(parent, key)
		if err != nil {
			return err
		}
		defer release()
	}
	sess, err := list.Child(key)
	if err != nil {
		return err
	}
	if err := w.openChild(parent, key, sess); err != nil {
		return err
	}
	if k.reserve {
		w.emit(conflictsChangedEvent(parent))
	}
	return nil
}

// The open helpers of the bound calls (api.go).

func (w *Windows) openEntry(parent string, win *window, path string) error {
	return w.openKey(parent, win, session.KeyEntry+path, "OpenEntry")
}

func (w *Windows) openMerge(parent string, win *window, path string) error {
	return w.openKey(parent, win, mergeKey(path), "OpenMerge")
}

func (w *Windows) showChanges(parent string, win *window, path string) error {
	return w.openKey(parent, win, session.KeyChanges+path, "ShowChanges")
}

func (w *Windows) openCommitFile(parent string, win *window, n int, path string) error {
	return w.openKey(parent, win, session.CommitKey(n, path), "OpenCommitFile")
}

func (w *Windows) openLogFile(parent string, win *window, hash string, n int, path string) error {
	return w.openKey(parent, win, session.LogFileKey(hash, n, path), "OpenLogFile")
}

func (w *Windows) openLogShow(parent string, win *window, hash string) error {
	return w.openKey(parent, win, session.KeyShow+hash, "OpenLogShow")
}

func (w *Windows) openRevFile(parent string, win *window, path string) error {
	return w.openKey(parent, win, session.KeyCompare+path, "OpenRevFile")
}

// logRanger is a compare window's session: which count's range it opens.
type logRanger interface {
	session.Parent
	LogRange(which string) (string, error)
}

// openRevLog opens the log of a compare window's count which ("ahead":
// A..B, "behind": B..A).
func (w *Windows) openRevLog(parent string, win *window, which string) error {
	cmp, err := as[logRanger](win, "OpenRevLog")
	if err != nil {
		return err
	}
	spec, err := cmp.LogRange(which)
	if err != nil {
		return err
	}
	return w.openKey(parent, win, session.KeyLog+spec, "OpenRevLog")
}

// mergeKey is the child-window key of a conflicted file's merge window.
func mergeKey(path string) string { return session.KeyMerge + path }
