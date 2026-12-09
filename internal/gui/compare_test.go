package gui

import (
	"reflect"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/history"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// compareWindows opens a compare window on History's v1 against main as the
// main window: feature.txt and main.txt differ.
func compareWindows(t *testing.T) (*Windows, map[string]*fakeWindow, *window, *testrepo.HistoryRepo) {
	t.Helper()
	h := testrepo.History(t)
	sess, err := history.StartRevCompare(h.Dir, "v1", "main", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, created, _ := fakeWindows()
	list := newWindowState(sess)
	w.openMain(list)
	return w, created, list, h
}

func TestOpenRevFileAndNextFile(t *testing.T) {
	w, created, list, h := compareWindows(t)
	if err := w.openRevFile(mainWindowName, list, "feature.txt"); err != nil {
		t.Fatal(err)
	}
	child := w.wins["child-1"]
	if child.key != "compare:feature.txt" {
		t.Errorf("key = %q", child.key)
	}
	v := child.win.session().View()
	if v.Mode != session.Diff || v.Text.Editable || v.Text.RightLabel != "feature.txt · main ("+h.Commit["empty"][:7]+")" {
		t.Errorf("view = %+v", v)
	}
	if err := w.openRevFile(mainWindowName, list, "feature.txt"); err != nil || len(created) != 2 || created["child-1"].focused != 1 {
		t.Errorf("again: %v, %d windows, focused %d", err, len(created), created["child-1"].focused)
	}
	if err := w.openRevFile(mainWindowName, list, "nope.txt"); err == nil {
		t.Error("an unlisted file must fail")
	}

	rows := []NavRow{{Path: "feature.txt", Openable: true}, {Path: "main.txt", Openable: true}}
	if err := w.setNavOrder(mainWindowName, list, rows); err != nil {
		t.Fatal(err)
	}
	if a := w.adjacentFile("child-1", 1); !a.InList || a.Path != "main.txt" {
		t.Fatalf("adjacentFile = %+v", a)
	}
	if err := w.switchFile("child-1", child.win, "main.txt"); err != nil {
		t.Fatal(err)
	}
	if got := w.wins["child-1"].key; got != "compare:main.txt" {
		t.Errorf("after SwitchFile key = %q", got)
	}
	if got := w.wins["child-1"].win.session().View().Title; got != "main.txt @ v1 ↔ main · Diff" {
		t.Errorf("after SwitchFile title = %q", got)
	}
}

func TestOpenRevLogAndCloseFourLevels(t *testing.T) {
	w, created, list, h := compareWindows(t)
	if err := w.openRevLog(mainWindowName, list, "sideways"); err == nil {
		t.Error("an unknown count must fail")
	}
	if err := w.openRevLog(mainWindowName, list, "ahead"); err != nil {
		t.Fatal(err)
	}
	logWin := w.wins["child-1"]
	if logWin.key != "log:v1..main" || logWin.win.session().View().Mode != session.Log {
		t.Fatalf("child-1 = %q, %v", logWin.key, logWin.win.session().View().Mode)
	}
	if err := w.openRevLog(mainWindowName, list, "ahead"); err != nil || len(created) != 2 {
		t.Fatalf("again: %v, %d windows", err, len(created))
	}
	if err := w.openRevLog(mainWindowName, list, "behind"); err != nil {
		t.Fatal(err)
	}
	if got := w.wins["child-2"].key; got != "log:main..v1" {
		t.Errorf("child-2 = %q", got)
	}
	if err := w.openRevFile(mainWindowName, list, "main.txt"); err != nil {
		t.Fatal(err)
	}
	want := []string{"log main..v1", "log v1..main", "main.txt"}
	if got := w.openWindows(mainWindowName); !reflect.DeepEqual(got, want) {
		t.Errorf("openWindows = %v, want %v", got, want)
	}

	// The log opens a commit in a Show window, which opens a file.
	main2 := h.Commit["main2"]
	if _, err := logWin.win.session().(*history.LogSession).Commits(0, 10); err != nil {
		t.Fatal(err)
	}
	if err := w.openLogShow("child-1", logWin.win, main2); err != nil {
		t.Fatal(err)
	}
	show := w.wins["child-4"]
	if show.key != "show:"+main2 {
		t.Fatalf("child-4 = %q", show.key)
	}
	if err := w.openCommitFile("child-4", show.win, 0, "main.txt"); err != nil {
		t.Fatal(err)
	}

	// Closing the compare window closes all four levels.
	w.closed(mainWindowName)
	for _, name := range []string{"child-1", "child-2", "child-3", "child-4", "child-5"} {
		if created[name].closed != 1 {
			t.Errorf("%s closed %d times", name, created[name].closed)
		}
	}
	if len(w.wins) != 0 {
		t.Errorf("%d windows left", len(w.wins))
	}
}
