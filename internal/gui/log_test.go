package gui

import (
	"reflect"
	"sort"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/history"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// logWindows opens a Log window on History's main as the main window.
func logWindows(t *testing.T) (*Windows, map[string]*fakeWindow, *window, *testrepo.HistoryRepo) {
	t.Helper()
	h := testrepo.History(t)
	sess, err := history.StartLog(h.Dir, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	w, created, _ := fakeWindows()
	list := newWindowState(sess)
	w.openMain(list)
	return w, created, list, h
}

func TestOpenLogFile(t *testing.T) {
	w, created, list, h := logWindows(t)
	change := h.Commit["change"]

	if err := w.openLogFile(mainWindowName, list, change, 0, "README.md"); err != nil {
		t.Fatal(err)
	}
	if got := w.wins["child-1"].key; got != "logfile:"+change+":0:README.md" {
		t.Errorf("key = %q", got)
	}
	v := w.wins["child-1"].win.session().View()
	if v.Mode != session.Diff || v.Text.Editable || v.Text.RightLabel != "README.md · "+change[:7] {
		t.Errorf("view = %+v", v)
	}
	// Again: focused, no new window.
	if err := w.openLogFile(mainWindowName, list, change, 0, "README.md"); err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 || created["child-1"].focused != 1 {
		t.Errorf("created %d, focused %d", len(created), created["child-1"].focused)
	}
	// A log's file window takes no part in next file.
	if a := w.adjacentFile("child-1", 1); a.InList {
		t.Errorf("adjacentFile = %+v, want not in a list", a)
	}
	// An unlisted commit is refused.
	if err := w.openLogFile(mainWindowName, list, h.Git("rev-parse", "HEAD^{tree}"), 0, "README.md"); err == nil {
		t.Error("an unlisted hash must fail")
	}
}

func TestOpenLogShowAndClose(t *testing.T) {
	w, created, list, h := logWindows(t)
	change := h.Commit["change"]

	if err := w.openLogShow(mainWindowName, list, change); err != nil {
		t.Fatal(err)
	}
	show := w.wins["child-1"]
	if show.key != "show:"+change || show.win.session().View().Mode != session.Show {
		t.Fatalf("child-1 = %q, %v", show.key, show.win.session().View().Mode)
	}
	if err := w.openLogShow(mainWindowName, list, change); err != nil || len(created) != 2 {
		t.Fatalf("again: %v, %d windows", err, len(created))
	}
	if err := w.openLogFile(mainWindowName, list, h.Commit["merge"], 1, "main.txt"); err != nil {
		t.Fatal(err)
	}
	// The Show window opens a file of its own, and next file works there.
	sh := show.win
	files, err := sh.session().(*history.ShowSession).Changes(0)
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]NavRow, len(files))
	for i, f := range files {
		rows[i] = NavRow{Path: f.Path, Openable: f.Blocked == ""}
	}
	if err := w.setNavOrder("child-1", sh, rows); err != nil {
		t.Fatal(err)
	}
	if err := w.openCommitFile("child-1", sh, 0, "README.md"); err != nil {
		t.Fatal(err)
	}
	if a := w.adjacentFile("child-3", 1); !a.InList || a.Path != "docs/new.txt" {
		t.Errorf("next file in the Show window = %+v", a)
	}

	want := []string{"commit " + change[:7], h.Commit["merge"][:7] + ":main.txt"}
	sort.Strings(want)
	if got := w.openWindows(mainWindowName); !reflect.DeepEqual(got, want) {
		t.Errorf("openWindows = %v, want %v", got, want)
	}

	// Closing the log closes its windows, and the Show window's file window.
	w.closed(mainWindowName)
	for _, name := range []string{"child-1", "child-2", "child-3"} {
		if created[name].closed != 1 {
			t.Errorf("%s closed %d times", name, created[name].closed)
		}
	}
	if len(w.wins) != 0 {
		t.Errorf("%d windows left", len(w.wins))
	}
}
