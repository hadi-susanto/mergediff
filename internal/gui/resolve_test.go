package gui

import (
	"errors"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/command"
	"github.com/hadi-susanto/mergediff/internal/gitconflict"
	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// TestResolveExitCode checks that a resolve window's exit code comes from
// Git when it closes.
func TestResolveExitCode(t *testing.T) {
	dir := testrepo.Conflicted(t)
	s, err := session.StartResolve(dir, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	win := newWindowState(s)
	if c := win.code(); c != command.ExitCancel {
		t.Errorf("code with conflicts left = %d, want 1", c)
	}
	if _, err := s.Accept([]string{"a.txt", "sub/b.txt"}, gitconflict.Yours); err != nil {
		t.Fatal(err)
	}
	if c := win.code(); c != command.ExitOK {
		t.Errorf("code with none left = %d, want 0", c)
	}
	win.Quit(command.ExitError)
	if c := win.code(); c != command.ExitError {
		t.Errorf("code after Quit(2) = %d, want 2", c)
	}
}

func TestWindowsAcceptSideRefusesOpenMergeWindows(t *testing.T) {
	w, _, _ := fakeWindows()
	win := newWindowState(diffSession())
	w.openMain(win)
	if err := w.openChild(mainWindowName, mergeKey("a.txt"), diffSession()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.acceptSide(mainWindowName, win, []string{"b.txt", "a.txt"}, gitconflict.Yours); !errors.Is(err, errMergeOpen) ||
		!strings.Contains(err.Error(), "a.txt") {
		t.Errorf("accept with a merge window open = %v, want errMergeOpen naming a.txt", err)
	}
	// Not locked: reaches the session check (a diff window cannot accept).
	if _, err := w.acceptSide(mainWindowName, win, []string{"b.txt"}, gitconflict.Yours); !errors.Is(err, errWrongMode) {
		t.Errorf("accept without a lock = %v, want errWrongMode", err)
	}
}

func TestWindowsOpenMerge(t *testing.T) {
	dir := testrepo.Conflicted(t)
	s, err := session.StartResolve(dir, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	w, created, _ := fakeWindows()
	var events []string
	w.emit = func(e string, _ ...any) { events = append(events, e) }
	var opened []session.Session
	inner := w.newWindow
	w.newWindow = func(name string, sess session.Session, win *window) windowHandle {
		opened = append(opened, sess)
		return inner(name, sess, win)
	}
	win := newWindowState(s)
	w.openMain(win)
	changed := conflictsChangedEvent(mainWindowName)

	if err := w.openMerge(mainWindowName, win, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if _, ok := opened[len(opened)-1].(*session.MergeSession); len(opened) != 2 || !ok || opened[1].View().Text.LeftLabel != "main" {
		t.Fatalf("merge window session = %+v", opened[len(opened)-1])
	}
	if len(events) != 1 || events[0] != changed {
		t.Errorf("events after opening = %v, want %s", events, changed)
	}
	if got := w.openMerges(mainWindowName, false); len(got) != 1 || got[0] != "a.txt" {
		t.Errorf("open merges = %v", got)
	}
	// Opening it again focuses the window.
	if err := w.openMerge(mainWindowName, win, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 2 || created["child-1"].focused != 1 {
		t.Errorf("second open: %d windows, focused %d", len(opened), created["child-1"].focused)
	}

	// Unsaved edits are reported; saving and closing unlocks and refreshes.
	child, _ := w.byName("child-1")
	if got := w.openMerges(mainWindowName, true); len(got) != 0 {
		t.Errorf("unsaved before an edit = %v", got)
	}
	child.SetDirty(true)
	if got := w.openMerges(mainWindowName, true); len(got) != 1 {
		t.Errorf("unsaved after an edit = %v", got)
	}
	if err := child.sess.(*session.MergeSession).Save("merged\n", false); err != nil {
		t.Fatal(err)
	}
	created["child-1"].Close()
	if len(events) != 2 || events[1] != changed {
		t.Errorf("events after closing = %v", events)
	}
	if got := w.openMerges(mainWindowName, false); len(got) != 0 {
		t.Errorf("open merges after closing = %v", got)
	}
	list, err := s.Conflicts()
	if err != nil || list.Unresolved != 1 {
		t.Errorf("after saving: %+v, %v", list, err)
	}

	// A resolved file cannot be opened.
	if err := w.openMerge(mainWindowName, win, "a.txt"); !errors.Is(err, session.ErrNotConflicted) {
		t.Errorf("opening a resolved file = %v, want ErrNotConflicted", err)
	}
	if len(w.opening) != 0 {
		t.Errorf("reservations left after opening: %v", w.opening)
	}
	// Show changes refuses a text conflict.
	if err := w.showChanges(mainWindowName, win, "sub/b.txt"); !errors.Is(err, session.ErrCannotOpen) {
		t.Errorf("show changes of a text conflict = %v, want ErrCannotOpen", err)
	}
}

// While AcceptSide resolves a file, its merge window cannot open (it would
// show stages that are being replaced), and a second accept of it is
// refused.
func TestWindowsAcceptingBlocksMergeWindows(t *testing.T) {
	w, _, _ := fakeWindows()
	win := newWindowState(diffSession())
	w.openMain(win)
	w.accepting[childKey{mainWindowName, mergeKey("a.txt")}] = true
	if err := w.openChild(mainWindowName, mergeKey("a.txt"), diffSession()); !errors.Is(err, errAccepting) {
		t.Errorf("open while accepting = %v, want errAccepting", err)
	}
	if err := w.openChild(mainWindowName, mergeKey("b.txt"), diffSession()); err != nil {
		t.Errorf("another file: %v", err)
	}
	if _, err := w.acceptSide(mainWindowName, win, []string{"a.txt"}, gitconflict.Yours); !errors.Is(err, errAccepting) {
		t.Errorf("second accept = %v, want errAccepting", err)
	}
	delete(w.accepting, childKey{mainWindowName, mergeKey("a.txt")})

	// An accept marks its files only while it runs, also when it fails.
	if _, err := w.acceptSide(mainWindowName, win, []string{"c.txt"}, gitconflict.Yours); !errors.Is(err, errWrongMode) {
		t.Fatalf("accept from a diff window = %v, want errWrongMode", err)
	}
	if len(w.accepting) != 0 {
		t.Errorf("marks left after the accept: %v", w.accepting)
	}
}

// A merge window whose session is still being built (reserved) blocks an
// accept of its file, and an accept in progress blocks the reservation:
// the window never shows stages read before the accept replaced them.
func TestWindowsOpeningBlocksAccept(t *testing.T) {
	w, _, _ := fakeWindows()
	win := newWindowState(diffSession())
	w.openMain(win)
	release, err := w.reserve(mainWindowName, mergeKey("a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.acceptSide(mainWindowName, win, []string{"a.txt"}, gitconflict.Yours); !errors.Is(err, errMergeOpen) {
		t.Errorf("accept while opening = %v, want errMergeOpen", err)
	}
	release()
	if len(w.opening) != 0 {
		t.Errorf("reservations left: %v", w.opening)
	}
	if _, err := w.acceptSide(mainWindowName, win, []string{"a.txt"}, gitconflict.Yours); !errors.Is(err, errWrongMode) {
		t.Errorf("accept after release = %v, want errWrongMode (a diff window)", err)
	}

	w.accepting[childKey{mainWindowName, mergeKey("a.txt")}] = true
	if _, err := w.reserve(mainWindowName, mergeKey("a.txt")); !errors.Is(err, errAccepting) {
		t.Errorf("reserve while accepting = %v, want errAccepting", err)
	}
	if len(w.opening) != 0 {
		t.Errorf("a refused reservation was kept: %v", w.opening)
	}
}
