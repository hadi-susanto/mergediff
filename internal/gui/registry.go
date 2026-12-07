package gui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hadi-susanto/mergediff/internal/gitconflict"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// windowHandle is the part of a Wails window the registry uses. Tests fake it.
type windowHandle interface {
	Name() string
	Close()
	Focus()
}

// winEntry is one window: its state, its handle (nil until the
// window exists) and, for a child window, the window that opened it and
// what it shows (key).
type winEntry struct {
	win    *window
	handle windowHandle
	parent string // "" for the main window
	key    string
}

// errUnknownWindow is returned for a window the registry does not know,
// e.g. a call that arrives after its window closed.
var errUnknownWindow = errors.New("unknown window")

// Windows keeps one window state (session, exit code, close guard) per window,
// keyed by window name. The main window, opened from the command line,
// decides the process exit code; child windows close themselves and never
// end the process. Closing a window closes the windows it opened.
//
// A window is registered under its name before it is created, so its
// frontend can never call in before the registry knows it.
type Windows struct {
	mu        sync.Mutex
	wins      map[string]*winEntry
	nextChild int
	// navOrder is each list window's file order (SetNavOrder), by name.
	navOrder map[string][]NavRow
	// accepting are the merge windows that may not open while AcceptSide
	// resolves their files.
	accepting map[childKey]bool
	// opening counts the windows being opened or switched to for a key
	// whose session is still being built: AcceptSide refuses their files,
	// so a merge window never shows stages read before an accept.
	opening map[childKey]int

	// newWindow creates the window name showing sess. Set by Run;
	// tests fake it.
	newWindow func(name string, sess session.Session, win *window) windowHandle
	// quitApp ends the application; called when the main window closes.
	quitApp func()
	// settings are the effective settings, given to every child window.
	settings map[string]string
	// emit sends a custom event, with optional data, to the frontends.
	// Set by Run.
	emit func(event string, data ...any)
	// setTitle sets window name's title. Set by Run.
	setTitle func(name, title string)
	// version is the build version, for the status bar.
	version string
	// pickFile shows the system file dialog over window name, starting in
	// dir, and returns the chosen file ("" when cancelled). Set by Run.
	pickFile func(name, title, dir string) (string, error)
}

func newWindows() *Windows {
	return &Windows{
		wins:      map[string]*winEntry{},
		navOrder:  map[string][]NavRow{},
		accepting: map[childKey]bool{},
		opening:   map[childKey]int{},
		newWindow: func(name string, _ session.Session, _ *window) windowHandle { return nopWindow(name) },
		quitApp:   func() {},
		emit:      func(string, ...any) {},
		setTitle:  func(string, string) {},
		pickFile:  func(string, string, string) (string, error) { return "", nil },
	}
}

// nopWindow is a window handle that does nothing, used until Run sets
// Windows.newWindow.
type nopWindow string

func (n nopWindow) Name() string { return string(n) }
func (nopWindow) Close()         {}
func (nopWindow) Focus()         {}

// openMain registers win as the main window and creates the window.
func (w *Windows) openMain(win *window) windowHandle {
	w.mu.Lock()
	w.wins[mainWindowName] = &winEntry{win: win}
	w.mu.Unlock()
	return w.create(mainWindowName, win)
}

// openChild shows sess in a child window of parent. key identifies what the
// window shows: if parent already has a window for key, that window is
// focused instead and sess is dropped. A child's state closes only its own
// window and its exit code is ignored.
func (w *Windows) openChild(parent, key string, sess session.Session) error {
	w.mu.Lock()
	if _, ok := w.wins[parent]; !ok {
		w.mu.Unlock()
		return fmt.Errorf("open window for %s: parent %s: %w", key, parent, errUnknownWindow)
	}
	if e := w.childLocked(parent, key); e != nil {
		h := e.handle
		w.mu.Unlock()
		if h != nil {
			h.Focus()
		}
		return nil
	}
	if w.accepting[childKey{parent, key}] {
		w.mu.Unlock()
		return fmt.Errorf("open window for %s: %w", key, errAccepting)
	}
	w.nextChild++
	name := fmt.Sprintf("child-%d", w.nextChild)
	win := newWindowState(sess)
	win.settings = w.settings
	win.quit = func() {
		if h := w.handle(name); h != nil {
			h.Close()
		}
	}
	w.wins[name] = &winEntry{win: win, parent: parent, key: key}
	w.mu.Unlock()
	w.create(name, win)
	return nil
}

// childKey names a child window: its parent's name and its key.
type childKey struct{ parent, key string }

// errAccepting is returned when opening a merge window for a file that
// AcceptSide is resolving.
var errAccepting = errors.New("a side is being accepted for it")

// reserve marks parent's child window for key as being opened, before its
// session is built, until release is called (after the window is
// registered or switched, or on failure). It fails with errAccepting
// while AcceptSide resolves that file.
func (w *Windows) reserve(parent, key string) (release func(), err error) {
	k := childKey{parent, key}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.accepting[k] {
		return nil, fmt.Errorf("open window for %s: %w", key, errAccepting)
	}
	w.opening[k]++
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.opening[k]--; w.opening[k] <= 0 {
			delete(w.opening, k)
		}
	}, nil
}

// childLocked returns parent's child entry for key, or nil. w.mu is held.
func (w *Windows) childLocked(parent, key string) *winEntry {
	for _, e := range w.wins {
		if e.parent == parent && e.key == key {
			return e
		}
	}
	return nil
}

// focusChild focuses parent's child window for key and reports whether
// there is one.
func (w *Windows) focusChild(parent, key string) bool {
	w.mu.Lock()
	e := w.childLocked(parent, key)
	var h windowHandle
	if e != nil {
		h = e.handle
	}
	w.mu.Unlock()
	if h != nil {
		h.Focus()
	}
	return e != nil
}

// openEntry opens the directory comparison entry at path, from window
// parent, in a child window, or focuses the one already showing it.
func (w *Windows) openEntry(parent string, win *window, path string) error {
	key := entryKeyPrefix + path
	if w.focusChild(parent, key) {
		return nil
	}
	dir, err := as[*session.DirDiffSession](win, "OpenEntry")
	if err != nil {
		return err
	}
	sess, err := dir.Entry(path)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// entryKeyPrefix starts the child-window key of a directory comparison's
// entry: "entry:" + its path.
const entryKeyPrefix = "entry:"

// entrySaved: window name's session saved saved a file. If it shows a
// directory comparison's entry, its list is told to compare the entry
// again. The key is read together with the window's session, so a save
// that finished after the window switched files (SwitchFile changes both
// under w.mu) is not credited to the new file.
func (w *Windows) entrySaved(name string, saved session.Session) {
	w.mu.Lock()
	e := w.wins[name]
	var parent *winEntry
	var key, parentName string
	if e != nil && e.parent != "" && e.win.session() == saved {
		parent, key, parentName = w.wins[e.parent], e.key, e.parent
	}
	w.mu.Unlock()
	if parent == nil || !strings.HasPrefix(key, entryKeyPrefix) {
		return
	}
	// A pane switched to another file with Load: no longer the entry.
	if u, ok := saved.(untier); ok && u.Untied() {
		return
	}
	dir, ok := parent.win.session().(*session.DirDiffSession)
	if !ok {
		return
	}
	dir.MarkSaved(strings.TrimPrefix(key, entryKeyPrefix))
	w.emit(entrySavedEvent(parentName))
}

// untier is a diff session that a pane's Load can untie from its
// directory-comparison entry.
type untier interface{ Untied() bool }

// mergeKey is the child-window key of a conflicted file's merge window.
func mergeKey(path string) string { return mergeKeyPrefix + path }

const mergeKeyPrefix = "merge:"

// changesKeyPrefix keys a Show changes window: never part of next file.
const changesKeyPrefix = "changes:"

// openMerge opens the text conflict at path, from Conflicts window parent,
// in a merge window, or focuses the one already open. The Conflicts window
// is told to refresh, so the row shows as locked.
func (w *Windows) openMerge(parent string, win *window, path string) error {
	if w.focusChild(parent, mergeKey(path)) {
		return nil
	}
	res, err := as[*session.ResolveSession](win, "OpenMerge")
	if err != nil {
		return err
	}
	release, err := w.reserve(parent, mergeKey(path))
	if err != nil {
		return err
	}
	defer release()
	sess, err := res.Merge(path)
	if err != nil {
		return err
	}
	if err := w.openChild(parent, mergeKey(path), sess); err != nil {
		return err
	}
	w.emit(conflictsChangedEvent(parent))
	return nil
}

// showChanges opens a modify/delete conflict's changes (base against the
// side that kept the file) in a diff window, or focuses the one open.
func (w *Windows) showChanges(parent string, win *window, path string) error {
	key := changesKeyPrefix + path
	if w.focusChild(parent, key) {
		return nil
	}
	res, err := as[*session.ResolveSession](win, "ShowChanges")
	if err != nil {
		return err
	}
	sess, err := res.Changes(path)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// commitKeyPrefix starts the child-window key of a file of the commit a Show
// window lists: "commit:" + the parent it is compared with (0-based) + ":" +
// the path.
const commitKeyPrefix = "commit:"

// commitKey is the key of the window for path against parent.
func commitKey(parent int, path string) string {
	return commitKeyPrefix + strconv.Itoa(parent) + ":" + path
}

// openCommitFile opens path of the commit shown by window parent, compared
// with its parent number n (0-based), in a read-only diff window, or focuses
// the window already showing it.
func (w *Windows) openCommitFile(parent string, win *window, n int, path string) error {
	key := commitKey(n, path)
	if w.focusChild(parent, key) {
		return nil
	}
	show, err := as[*session.ShowSession](win, "OpenCommitFile")
	if err != nil {
		return err
	}
	release, err := w.reserve(parent, key)
	if err != nil {
		return err
	}
	defer release()
	sess, err := show.OpenFile(n, path)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// logFileKeyPrefix starts the child-window key of a file of a commit a Log
// window lists: "logfile:" + the commit's full hash + ":" + the parent it is
// compared with (0-based) + ":" + the path. Such windows take no part in
// next file (navPrefix ignores the prefix): the log's file list changes with
// the selected commit.
const logFileKeyPrefix = "logfile:"

// logShowKeyPrefix starts the child-window key of a commit a Log window
// opened in a Show window of its own: "show:" + the commit's full hash.
const logShowKeyPrefix = "show:"

// openLogFile opens path of the listed commit hash of the Log window parent,
// compared with its parent number n, in a read-only diff window, or focuses
// the window already showing it.
func (w *Windows) openLogFile(parent string, win *window, hash string, n int, path string) error {
	key := logFileKeyPrefix + hash + ":" + strconv.Itoa(n) + ":" + path
	if w.focusChild(parent, key) {
		return nil
	}
	log, err := as[*session.LogSession](win, "OpenLogFile")
	if err != nil {
		return err
	}
	release, err := w.reserve(parent, key)
	if err != nil {
		return err
	}
	defer release()
	sess, err := log.OpenFile(hash, n, path)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// openLogShow opens the listed commit hash of the Log window parent in a
// Show window of its own, or focuses the one already showing it.
func (w *Windows) openLogShow(parent string, win *window, hash string) error {
	key := logShowKeyPrefix + hash
	if w.focusChild(parent, key) {
		return nil
	}
	log, err := as[*session.LogSession](win, "OpenLogShow")
	if err != nil {
		return err
	}
	release, err := w.reserve(parent, key)
	if err != nil {
		return err
	}
	defer release()
	sess, err := log.ShowFor(hash)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// compareKeyPrefix starts the child-window key of a file a compare window
// lists: "compare:" + the path. Such windows take part in next file.
const compareKeyPrefix = "compare:"

// revLogKeyPrefix starts the child-window key of a log window a compare
// window opened from a count: "log:" + the range, "A..B" or "B..A".
const revLogKeyPrefix = "log:"

// openRevFile opens path, listed by the compare window parent, in a
// read-only diff window, or focuses the window already showing it.
func (w *Windows) openRevFile(parent string, win *window, path string) error {
	key := compareKeyPrefix + path
	if w.focusChild(parent, key) {
		return nil
	}
	cmp, err := as[*session.RevCompareSession](win, "OpenRevFile")
	if err != nil {
		return err
	}
	release, err := w.reserve(parent, key)
	if err != nil {
		return err
	}
	defer release()
	sess, err := cmp.OpenFile(path)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// openRevLog opens the log of the compare window parent's count which
// ("ahead": A..B, "behind": B..A) in a log window, or focuses the one
// already showing it.
func (w *Windows) openRevLog(parent string, win *window, which string) error {
	cmp, err := as[*session.RevCompareSession](win, "OpenRevLog")
	if err != nil {
		return err
	}
	spec, err := cmp.LogRange(which)
	if err != nil {
		return err
	}
	key := revLogKeyPrefix + spec
	if w.focusChild(parent, key) {
		return nil
	}
	release, err := w.reserve(parent, key)
	if err != nil {
		return err
	}
	defer release()
	sess, err := cmp.LogFor(spec)
	if err != nil {
		return err
	}
	return w.openChild(parent, key, sess)
}

// openMerges returns the paths parent has open in merge windows, sorted;
// with dirtyOnly, only those whose result has unsaved edits.
func (w *Windows) openMerges(parent string, dirtyOnly bool) []string {
	return w.openChildren(parent, mergeKeyPrefix, dirtyOnly)
}

// openWindows returns the paths of every file parent has open in a child
// window (directory entries, merges, Show changes, a commit's files, a Log
// window's files and commits, a compare window's files and logs), sorted,
// so a list can ask before closing them with it.
func (w *Windows) openWindows(parent string) []string {
	var out []string
	for _, prefix := range []string{entryKeyPrefix, mergeKeyPrefix, changesKeyPrefix, commitKeyPrefix, logFileKeyPrefix, logShowKeyPrefix, compareKeyPrefix, revLogKeyPrefix} {
		out = append(out, w.openChildren(parent, prefix, false)...)
	}
	sort.Strings(out)
	return out
}

// openChildren returns the paths of parent's child windows whose key
// starts with prefix (mergeKeyPrefix, entryKeyPrefix), sorted; with
// dirtyOnly, only those with unsaved edits.
func (w *Windows) openChildren(parent, prefix string, dirtyOnly bool) []string {
	w.mu.Lock()
	var apps []*window
	var paths []string
	for _, e := range w.wins {
		if e.parent == parent && strings.HasPrefix(e.key, prefix) {
			apps = append(apps, e.win)
			p := strings.TrimPrefix(e.key, prefix)
			switch prefix {
			case commitKeyPrefix: // drop the parent number: "0:src/a.go"
				_, p, _ = strings.Cut(p, ":")
			case logFileKeyPrefix: // "<hash>:<n>:<path>" → "<short>:<path>"
				hash, rest, _ := strings.Cut(p, ":")
				_, path, _ := strings.Cut(rest, ":")
				p = shortHash(hash) + ":" + path
			case logShowKeyPrefix: // "<hash>" → "commit <short>"
				p = "commit " + shortHash(p)
			case revLogKeyPrefix: // "A..B" → "log A..B"
				p = "log " + p
			}
			paths = append(paths, p)
		}
	}
	w.mu.Unlock()
	out := []string{}
	for i, a := range apps {
		if !dirtyOnly || a.isDirty() {
			out = append(out, paths[i])
		}
	}
	sort.Strings(out)
	return out
}

// errMergeOpen is returned when accepting a file whose merge window is open.
var errMergeOpen = errors.New("its merge window is open; save or cancel it first")

// acceptSide resolves paths from window parent's resolve session, unless
// one of them is open (or opening) in a merge window.
// While it runs, those files' merge windows cannot open (errAccepting).
func (w *Windows) acceptSide(parent string, win *window, paths []string, side gitconflict.Side) (session.ConflictList, error) {
	w.mu.Lock()
	for _, p := range paths {
		k := childKey{parent, mergeKey(p)}
		if w.childLocked(parent, k.key) != nil || w.opening[k] > 0 {
			w.mu.Unlock()
			return session.ConflictList{}, fmt.Errorf("%s: %w", p, errMergeOpen)
		}
		if w.accepting[k] {
			w.mu.Unlock()
			return session.ConflictList{}, fmt.Errorf("%s: %w", p, errAccepting)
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
	res, err := as[*session.ResolveSession](win, "AcceptSide")
	if err != nil {
		return session.ConflictList{}, err
	}
	return res.Accept(paths, side)
}

// create makes the window for the registered entry name.
func (w *Windows) create(name string, win *window) windowHandle {
	h := w.newWindow(name, win.session(), win)
	w.mu.Lock()
	orphan := false
	if e, ok := w.wins[name]; ok {
		e.handle = h
		// The parent closed while this window was being created: closed()
		// skipped it then (no handle yet), so close it now.
		_, alive := w.wins[e.parent]
		orphan = e.parent != "" && !alive
	}
	w.mu.Unlock()
	if orphan {
		h.Close()
	}
	return h
}

// handle returns window name's handle, or nil.
func (w *Windows) handle(name string) windowHandle {
	w.mu.Lock()
	defer w.mu.Unlock()
	if e, ok := w.wins[name]; ok {
		return e.handle
	}
	return nil
}

// byName returns the state of window name.
func (w *Windows) byName(name string) (*window, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	e, ok := w.wins[name]
	if !ok {
		return nil, fmt.Errorf("window %s: %w", name, errUnknownWindow)
	}
	return e.win, nil
}

// children returns the windows parent opened. Each of them closes its own
// children in turn when it closes.
func (w *Windows) children(parent string) []windowHandle {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []windowHandle
	for _, e := range w.wins {
		if e.parent == parent && e.handle != nil {
			out = append(out, e.handle)
		}
	}
	return out
}

// closed is called once window name has closed: it forgets the window and
// closes the windows it opened. When the main window closes, the
// application ends.
func (w *Windows) closed(name string) {
	kids := w.children(name)
	w.mu.Lock()
	e := w.wins[name]
	delete(w.wins, name)
	delete(w.navOrder, name)
	w.mu.Unlock()
	for _, h := range kids {
		h.Close()
	}
	if e != nil {
		closeSession(e.win)
	}
	// A merge window closed (saved or cancelled): its row is unlocked and
	// maybe resolved.
	if e != nil && strings.HasPrefix(e.key, mergeKeyPrefix) {
		w.emit(conflictsChangedEvent(e.parent))
	}
	if name == mainWindowName {
		w.quitApp()
	}
}

// closeSession stops win's session's background work (a Log window's
// count), if it has any.
func closeSession(win *window) {
	if c, ok := win.session().(interface{ Close() }); ok {
		c.Close()
	}
}

// shutdown closes the sessions of the windows still open once the
// application has ended: the main window's Quit ends Wails at once, with no
// closing event for each window (closed).
func (w *Windows) shutdown() {
	w.mu.Lock()
	open := make([]*window, 0, len(w.wins))
	for _, e := range w.wins {
		open = append(open, e.win)
	}
	w.wins = map[string]*winEntry{}
	w.mu.Unlock()
	for _, win := range open {
		closeSession(win)
	}
}

// errNoWindow is returned for a bound call that did not come from a window.
var errNoWindow = errors.New("call did not come from a window")

// caller returns the state of the window that made the bound call. Wails
// puts the calling window in the context of every call from a webview.
func (w *Windows) caller(ctx context.Context) (*window, error) {
	_, win, err := w.callerName(ctx)
	return win, err
}

// callerName is caller that also returns the calling window's name.
func (w *Windows) callerName(ctx context.Context) (string, *window, error) {
	wv, ok := ctx.Value(application.WindowKey).(application.Window)
	if !ok {
		return "", nil, errNoWindow
	}
	win, err := w.byName(wv.Name())
	return wv.Name(), win, err
}

// shortHash is the first 7 digits of a commit hash. Only for naming open
// windows in a close question, never for text the user copies (that uses
// Git's abbreviation, githistory.Commit.Short).
func shortHash(h string) string { return h[:min(7, len(h))] }
