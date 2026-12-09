package gui

import (
	"errors"
	"reflect"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/history"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// showWindows opens a Show window on History's "change" commit (tag v1) as
// the main window, and gives it its files as the order to move through.
func showWindows(t *testing.T) (w *Windows, created map[string]*fakeWindow, list *window, files []history.FileChange, h *testrepo.HistoryRepo) {
	t.Helper()
	h = testrepo.History(t)
	sess, err := history.StartShow(h.Dir, "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if files, err = sess.Changes(0); err != nil {
		t.Fatal(err)
	}
	w, created, _ = fakeWindows()
	list = newWindowState(sess)
	w.openMain(list)
	rows := make([]NavRow, len(files))
	for i, f := range files {
		rows[i] = NavRow{Path: f.Path, Openable: f.Blocked == ""}
	}
	if err := w.setNavOrder(mainWindowName, list, rows); err != nil {
		t.Fatal(err)
	}
	return w, created, list, files, h
}

func TestNavPrefixOfCommitFiles(t *testing.T) {
	for key, want := range map[string]string{
		"commit:0:src/a.go":  "commit:0:",
		"commit:1:a:b.txt":   "commit:1:",
		"commit:12:x":        "commit:12:",
		"commit:x":           "",
		"commit:":            "",
		"entry:a":            "entry:",
		"merge:a":            "merge:",
		"changes:a":          "",
		"unrelated:commit:0": "",
	} {
		if got := navPrefix(key); got != want {
			t.Errorf("navPrefix(%q) = %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{"logfile:abc:0:a", "show:abc", "log:a..b"} {
		if got := navPrefix(key); got != "" {
			t.Errorf("navPrefix(%q) = %q, want none", key, got)
		}
	}
	if got := navPrefix("compare:a"); got != "compare:" {
		t.Errorf("navPrefix(compare:a) = %q", got)
	}
}

func TestOpenCommitFile(t *testing.T) {
	w, created, list, _, h := showWindows(t)

	if err := w.openCommitFile(mainWindowName, list, 0, "README.md"); err != nil {
		t.Fatal(err)
	}
	child, err := w.byName("child-1")
	if err != nil {
		t.Fatal(err)
	}
	v := child.session().View()
	if v.Mode != session.Diff || v.Text.Editable || v.Text.Right != "# shop\n\nA small shop.\n" || v.Title != "README.md @ "+h.Commit["change"][:7]+" · Diff" {
		t.Errorf("child view = %+v", v)
	}
	if got := w.wins["child-1"].key; got != "commit:0:README.md" {
		t.Errorf("key = %q", got)
	}

	// Again: the open window is focused. A blocked file opens nothing.
	if err := w.openCommitFile(mainWindowName, list, 0, "README.md"); err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 || created["child-1"].focused != 1 {
		t.Errorf("reopening: %d windows, focused %d", len(created), created["child-1"].focused)
	}
	if err := w.openCommitFile(mainWindowName, list, 0, "data.bin"); !errors.Is(err, session.ErrCannotOpen) {
		t.Errorf("binary = %v, want ErrCannotOpen", err)
	}
	if err := w.openCommitFile(mainWindowName, list, 1, "README.md"); err == nil {
		t.Error("parent 2 of a one-parent commit opened a window")
	}
	if len(created) != 2 {
		t.Errorf("a refused file opened a window (%d windows)", len(created))
	}

	// The list asks about it by path alone.
	if got := w.openWindows(mainWindowName); !reflect.DeepEqual(got, []string{"README.md"}) {
		t.Errorf("openWindows = %v", got)
	}
	// From a window that is not a Show list: errWrongMode.
	if err := w.openCommitFile(mainWindowName, newWindowState(diffSession()), 0, "docs/new.txt"); !errors.Is(err, errWrongMode) {
		t.Errorf("from a diff window = %v, want errWrongMode", err)
	}
}

func TestSwitchCommitFile(t *testing.T) {
	w, created, list, _, h := showWindows(t)
	var events []string
	var data []any
	w.emit = func(e string, d ...any) { events, data = append(events, e), append(data, d...) }
	titles := map[string]string{}
	w.setTitle = func(name, title string) { titles[name] = title }

	if err := w.openCommitFile(mainWindowName, list, 0, "README.md"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")

	// data.bin cannot be opened: the next file is docs/new.txt.
	if got := w.adjacentFile("child-1", 1); got != (Adjacent{InList: true, Path: "docs/new.txt"}) {
		t.Errorf("next of README.md = %+v", got)
	}
	if got := w.adjacentFile("child-1", -1); got != (Adjacent{InList: true}) {
		t.Errorf("previous of README.md = %+v, want none", got)
	}

	if err := w.switchFile("child-1", child, "docs/new.txt"); err != nil {
		t.Fatal(err)
	}
	if v := child.session().View(); v.Title != "docs/new.txt @ "+h.Commit["change"][:7]+" · Diff" || v.Text.Right != "new\n" {
		t.Errorf("after the switch: %+v", v)
	}
	if got := w.wins["child-1"].key; got != "commit:0:docs/new.txt" {
		t.Errorf("key after the switch = %q", got)
	}
	if titles["child-1"] != "docs/new.txt @ "+h.Commit["change"][:7]+" · Diff — mergediff" {
		t.Errorf("title = %q", titles["child-1"])
	}
	if len(events) != 1 || events[0] != childSwitchedEvent(mainWindowName) || data[0] != "docs/new.txt" {
		t.Errorf("events %v %v", events, data)
	}

	// README.md is free again; docs/new.txt is this window's.
	if err := w.openCommitFile(mainWindowName, list, 0, "docs/new.txt"); err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 || created["child-1"].focused != 1 {
		t.Errorf("reopening the switched file: %d windows, focused %d", len(created), created["child-1"].focused)
	}
	if err := w.switchFile("child-1", child, "data.bin"); !errors.Is(err, errNotAdjacent) {
		t.Errorf("switching to a blocked file = %v, want errNotAdjacent", err)
	}
	if err := w.switchFile("child-1", child, "nope.txt"); !errors.Is(err, errNotAdjacent) {
		t.Errorf("switching to a file not listed = %v, want errNotAdjacent", err)
	}
}
