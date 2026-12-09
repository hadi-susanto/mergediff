package gui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/conflicts"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

func TestAdjacent(t *testing.T) {
	order := []NavRow{
		{"a", true}, {"b", false}, {"c", true}, {"d", true}, {"e", true},
	}
	taken := func(p string) bool { return p == "d" }
	for _, tt := range []struct {
		name    string
		order   []NavRow
		current string
		dir     int
		want    string
	}{
		{"next skips a row that cannot be opened", order, "a", 1, "c"},
		{"previous", order, "c", -1, "a"},
		{"next skips a file open in another window", order, "c", 1, "e"},
		{"previous skips it too", order, "e", -1, "c"},
		{"none after the last", order, "e", 1, ""},
		{"none before the first", order, "a", -1, ""},
		{"an unopenable current row still counts as the position", order, "b", 1, "c"},
		{"current not in the order (filtered out)", order, "x", 1, ""},
		{"empty order", nil, "a", 1, ""},
		{"no direction", order, "a", 0, ""},
	} {
		if got := adjacent(tt.order, tt.current, tt.dir, taken); got != tt.want {
			t.Errorf("%s: adjacent(%q, %d) = %q, want %q", tt.name, tt.current, tt.dir, got, tt.want)
		}
	}
}

func TestSetNavOrder(t *testing.T) {
	w, _, _ := fakeWindows()
	dir := newWindowState(&session.DirDiffSession{})
	w.openMain(dir)
	rows := []NavRow{{"a", true}, {"b", false}}
	if err := w.setNavOrder(mainWindowName, dir, rows); err != nil {
		t.Fatal(err)
	}
	rows[0].Path = "changed" // the registry keeps its own copy
	if got := w.navOrder[mainWindowName]; len(got) != 2 || got[0].Path != "a" {
		t.Errorf("navOrder = %v", got)
	}
	if err := w.setNavOrder(mainWindowName, newWindowState(&conflicts.ResolveSession{}), nil); err != nil {
		t.Errorf("from a Conflicts window: %v", err)
	}
	err := w.setNavOrder(mainWindowName, newWindowState(diffSession()), nil)
	if !errors.Is(err, errWrongMode) || !strings.HasPrefix(err.Error(), "SetNavOrder: ") {
		t.Errorf("from a diff window = %v, want errWrongMode naming the call", err)
	}
	w.closed(mainWindowName)
	if _, ok := w.navOrder[mainWindowName]; ok {
		t.Error("the order outlives its window")
	}
}

// dirDiffWindows opens a directory comparison of files a, b, c and d (all
// changed) as the main window of a fake registry and sends its order.
func dirDiffWindows(t *testing.T) (*Windows, map[string]*fakeWindow, *window) {
	t.Helper()
	dir := t.TempDir()
	left, right := filepath.Join(dir, "l"), filepath.Join(dir, "r")
	os.Mkdir(left, 0o755)
	os.Mkdir(right, 0o755)
	for _, f := range []string{"a", "b", "c", "d"} {
		writeFile(t, left, f, f+"\n")
		writeFile(t, right, f, f+" changed\n")
	}
	sess, err := session.StartDirDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	w, created, _ := fakeWindows()
	list := newWindowState(sess)
	w.openMain(list)
	order := []NavRow{{"a", true}, {"b", true}, {"c", true}, {"d", true}}
	if err := w.setNavOrder(mainWindowName, list, order); err != nil {
		t.Fatal(err)
	}
	return w, created, list
}

func TestSwitchEntry(t *testing.T) {
	w, created, list := dirDiffWindows(t)
	var events []string
	var data []any
	w.emit = func(e string, d ...any) { events, data = append(events, e), append(data, d...) }
	titles := map[string]string{}
	w.setTitle = func(name, title string) { titles[name] = title }

	if err := w.openEntry(mainWindowName, list, "a"); err != nil {
		t.Fatal(err)
	}
	if err := w.openEntry(mainWindowName, list, "c"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")
	if got := w.adjacentFile("child-1", 1); got != (Adjacent{InList: true, Path: "b"}) {
		t.Errorf("next of a = %+v, want b", got)
	}
	if got := w.adjacentFile("child-1", -1); got != (Adjacent{InList: true}) {
		t.Errorf("previous of a = %+v, want none", got)
	}
	if got := w.adjacentFile(mainWindowName, 1); got.InList {
		t.Errorf("the list itself: %+v, want not in a list", got)
	}

	child.SetDirty(true)
	before := child.session()
	if err := w.switchFile("child-1", child, "b"); err != nil {
		t.Fatal(err)
	}
	if v := child.session().View(); v.Title != "b · Diff" || v.Text.Right != "b changed\n" {
		t.Errorf("after the switch the window shows %q: %q", v.Title, v.Text.Right)
	}
	if child.isDirty() {
		t.Error("still dirty after the switch")
	}
	if titles["child-1"] != "b · Diff — mergediff" {
		t.Errorf("title = %q", titles["child-1"])
	}
	if len(events) != 1 || events[0] != childSwitchedEvent(mainWindowName) || data[0] != "b" {
		t.Errorf("events %v %v, want child-switched with b", events, data)
	}

	// Re-keyed: b focuses this window, a opens a new one.
	if err := w.openEntry(mainWindowName, list, "b"); err != nil {
		t.Fatal(err)
	}
	if created["child-1"].focused != 1 || len(created) != 3 {
		t.Errorf("opening b: focused %d, %d windows; want this window focused", created["child-1"].focused, len(created))
	}
	// c is open in child-2: next of b skips it.
	if got := w.adjacentFile("child-1", 1); got.Path != "d" {
		t.Errorf("next of b with c open elsewhere = %q, want d", got.Path)
	}
	if err := w.switchFile("child-1", child, "c"); !errors.Is(err, errOpenElsewhere) {
		t.Errorf("switching to c (open elsewhere) = %v, want errOpenElsewhere", err)
	}
	if err := w.switchFile("child-1", child, "x"); !errors.Is(err, errNotAdjacent) {
		t.Errorf("switching to x (not listed) = %v, want errNotAdjacent", err)
	}

	// A save that finished after the switch, by the old file's session,
	// is not credited to the new entry; a save of the new one is.
	w.entrySaved("child-1", before)
	if len(events) != 1 {
		t.Errorf("events after the old session's save: %v", events)
	}
	w.entrySaved("child-1", child.session())
	if len(events) != 2 || events[1] != entrySavedEvent(mainWindowName) {
		t.Errorf("events after a save: %v", events)
	}
	if err := w.openEntry(mainWindowName, list, "a"); err != nil {
		t.Fatal(err)
	}
	if len(created) != 4 {
		t.Errorf("opening a again: %d windows, want a new one", len(created))
	}
}

func TestSwitchRefused(t *testing.T) {
	w, created, list := dirDiffWindows(t)
	if err := w.openEntry(mainWindowName, list, "a"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")

	// After Load the window no longer shows the entry.
	other := writeFile(t, t.TempDir(), "o", "o\n")
	if _, err := child.session().(*session.DiffSession).OpenSide(session.SideLeft, other); err != nil {
		t.Fatal(err)
	}
	if got := w.adjacentFile("child-1", 1); got.InList {
		t.Errorf("untied child: %+v, want not in a list", got)
	}
	if err := w.switchFile("child-1", child, "b"); !errors.Is(err, errWrongMode) {
		t.Errorf("switching an untied child = %v, want errWrongMode", err)
	}

	// The main window and a closed list's child cannot switch.
	if err := w.switchFile(mainWindowName, list, "b"); !errors.Is(err, errWrongMode) {
		t.Errorf("switching the list = %v, want errWrongMode", err)
	}
	created[mainWindowName].Close()
	if err := w.switchFile("child-1", child, "b"); err == nil {
		t.Error("switching after the list closed succeeded")
	}
}

func TestSwitchMerge(t *testing.T) {
	dir := testrepo.Conflicted(t)
	s, err := conflicts.StartResolve(dir, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	w, _, _ := fakeWindows()
	var events []string
	w.emit = func(e string, _ ...any) { events = append(events, e) }
	list := newWindowState(s)
	w.openMain(list)
	order := []NavRow{{"a.txt", true}, {"resolved.txt", false}, {"sub/b.txt", true}}
	if err := w.setNavOrder(mainWindowName, list, order); err != nil {
		t.Fatal(err)
	}
	if err := w.openMerge(mainWindowName, list, "a.txt"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")
	if got := w.adjacentFile("child-1", 1); got.Path != "sub/b.txt" {
		t.Errorf("next of a.txt = %+v, want sub/b.txt (a resolved row is skipped)", got)
	}
	if err := w.switchFile("child-1", child, "resolved.txt"); !errors.Is(err, errNotAdjacent) {
		t.Errorf("switching to a resolved row = %v, want errNotAdjacent", err)
	}
	events = nil
	if err := w.switchFile("child-1", child, "sub/b.txt"); err != nil {
		t.Fatal(err)
	}
	if _, ok := child.session().(*session.MergeSession); !ok || child.session().View().Title != "sub/b.txt · Merge" {
		t.Errorf("after the switch: %+v", child.session().View())
	}
	if got := w.openMerges(mainWindowName, false); len(got) != 1 || got[0] != "sub/b.txt" {
		t.Errorf("locked rows = %v, want sub/b.txt only", got)
	}
	want := []string{childSwitchedEvent(mainWindowName), conflictsChangedEvent(mainWindowName)}
	if len(events) != 2 || events[0] != want[0] || events[1] != want[1] {
		t.Errorf("events = %v, want %v", events, want)
	}
	// Show changes windows do not take part.
	if got := w.adjacentFile(mainWindowName, 1); got.InList {
		t.Errorf("the list: %+v", got)
	}
}
