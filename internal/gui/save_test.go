package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/session/conflicts"
)

// TestSaveSideServes: diff and scratch windows serve SaveSide; any other
// window gets errWrongMode naming the call.
func TestSaveSideServes(t *testing.T) {
	if _, err := as[sideSaver](newWindowState(session.NewScratch()), "SaveSide"); err != nil {
		t.Errorf("scratch: %v", err)
	}
	if _, err := as[sideSaver](newWindowState(&session.DiffSession{}), "SaveSide"); err != nil {
		t.Errorf("diff: %v", err)
	}
	_, err := as[sideSaver](newWindowState(diffSession()), "SaveSide")
	if !errors.Is(err, errWrongMode) || !strings.HasPrefix(err.Error(), "SaveSide: ") {
		t.Errorf("a window without SaveSide = %v, want errWrongMode naming it", err)
	}
}

// TestCopyChoicesServes: diff and merge windows serve CopyChoices; scratch,
// directory and Conflicts windows get errWrongMode naming the call.
func TestCopyChoicesServes(t *testing.T) {
	for name, sess := range map[string]session.Session{"diff": &session.DiffSession{}, "merge": &session.MergeSession{}} {
		if _, err := as[copyChooser](newWindowState(sess), "CopyChoices"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, sess := range map[string]session.Session{
		"scratch": session.NewScratch(), "dirdiff": &session.DirDiffSession{}, "resolve": &conflicts.ResolveSession{},
	} {
		_, err := as[copyChooser](newWindowState(sess), "CopyChoices")
		if !errors.Is(err, errWrongMode) || !strings.HasPrefix(err.Error(), "CopyChoices: ") {
			t.Errorf("%s = %v, want errWrongMode naming the call", name, err)
		}
	}
}

// TestRowCopyChoicesServes: directory and Conflicts windows serve
// RowCopyChoices; diff, merge and scratch windows get errWrongMode.
func TestRowCopyChoicesServes(t *testing.T) {
	for name, sess := range map[string]session.Session{"dirdiff": &session.DirDiffSession{}, "resolve": &conflicts.ResolveSession{}} {
		if _, err := as[rowCopyChooser](newWindowState(sess), "RowCopyChoices"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, sess := range map[string]session.Session{
		"diff": &session.DiffSession{}, "merge": &session.MergeSession{}, "scratch": session.NewScratch(),
	} {
		_, err := as[rowCopyChooser](newWindowState(sess), "RowCopyChoices")
		if !errors.Is(err, errWrongMode) || !strings.HasPrefix(err.Error(), "RowCopyChoices: ") {
			t.Errorf("%s = %v, want errWrongMode naming the call", name, err)
		}
	}
}

func TestMarshalError(t *testing.T) {
	code := func(err error) string {
		data := marshalError(err)
		if data == nil {
			return ""
		}
		var v struct{ Code string }
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatalf("invalid JSON %q: %v", data, err)
		}
		return v.Code
	}
	scratchErr := session.NewScratch().SaveSide(session.SideLeft, "x", false)
	for err, want := range map[error]string{
		scratchErr: codeNotSaveable,
		fmt.Errorf("a.txt %w", session.ErrChangedOnDisk): codeChangedOnDisk,
		errors.New("permission denied"):                  "",
	} {
		if got := code(err); got != want {
			t.Errorf("code(%v) = %q, want %q", err, got, want)
		}
	}
}

// TestEntrySaved: saving a file opened from a directory comparison tells
// the list (an event to it) and marks the entry for DirRecheck; other
// windows emit nothing.
func TestEntrySaved(t *testing.T) {
	dir := t.TempDir()
	left, right := filepath.Join(dir, "l"), filepath.Join(dir, "r")
	os.Mkdir(left, 0o755)
	os.Mkdir(right, 0o755)
	writeFile(t, left, "m.txt", "a\n")
	writeFile(t, right, "m.txt", "b\n")
	sess, err := session.StartDirDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	w, _, _ := fakeWindows()
	var events []string
	w.emit = func(e string, _ ...any) { events = append(events, e) }
	mainWin := newWindowState(sess)
	w.openMain(mainWin)
	if err := w.openEntry(mainWindowName, mainWin, "m.txt"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")
	if got := w.openChildren(mainWindowName, session.KeyEntry, true); len(got) != 0 {
		t.Errorf("unsaved before an edit = %v", got)
	}
	child.SetDirty(true)
	if got := w.openChildren(mainWindowName, session.KeyEntry, true); len(got) != 1 || got[0] != "m.txt" {
		t.Errorf("unsaved after an edit = %v", got)
	}
	if got := w.openMerges(mainWindowName, true); len(got) != 0 {
		t.Errorf("a diff window counted as a merge: %v", got)
	}
	if err := child.sess.(*session.DiffSession).SaveSide(session.SideRight, "a\n", false); err != nil {
		t.Fatal(err)
	}
	w.entrySaved("child-1", child.session())
	if len(events) != 1 || events[0] != entrySavedEvent(mainWindowName) {
		t.Fatalf("events = %v", events)
	}
	updates, err := sess.Rechecks()
	if err != nil || len(updates) != 1 || updates[0].Entry.Path != "m.txt" || updates[0].Entry.Status != "unchanged" {
		t.Errorf("rechecks = %+v, %v", updates, err)
	}

	events = nil
	w.entrySaved(mainWindowName, mainWin.session()) // not a child
	w.entrySaved("child-9", nil)                    // unknown
	if len(events) != 0 {
		t.Errorf("events for other windows: %v", events)
	}
}

// TestOpenFile: the dialog starts in the side's directory; a chosen file is
// loaded, a cancelled dialog loads nothing, and only diff and scratch
// windows serve the call.
func TestOpenFile(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	os.Mkdir(sub, 0o755)
	writeFile(t, dir, "a.txt", "a\n")
	writeFile(t, sub, "b.txt", "b\n")
	writeFile(t, dir, "c.go", "package c\n")
	sess, err := session.LoadDiff(filepath.Join(dir, "a.txt"), filepath.Join(sub, "b.txt"))
	if err != nil {
		t.Fatal(err)
	}
	w, _, _ := fakeWindows()
	win := newWindowState(sess)
	w.openMain(win)
	var asked []string
	pick := ""
	w.pickFile = func(name, title, start string) (string, error) {
		asked = append(asked, name+"|"+title+"|"+start)
		return pick, nil
	}

	pf, err := w.openFile(mainWindowName, win, session.SideRight)
	if err != nil || pf.Path != "" {
		t.Fatalf("cancelled: %+v, %v", pf, err)
	}
	if want := mainWindowName + "|Open right file|" + sub; len(asked) != 1 || asked[0] != want {
		t.Errorf("dialog = %v, want %s", asked, want)
	}
	pick = filepath.Join(dir, "c.go")
	pf, err = w.openFile(mainWindowName, win, session.SideRight)
	if err != nil || pf.Text != "package c\n" || pf.Language != "go" || !pf.Saveable {
		t.Errorf("loaded: %+v, %v", pf, err)
	}
	if sess.SidePath(session.SideRight) != pick {
		t.Errorf("right side = %q", sess.SidePath(session.SideRight))
	}
	if _, err := w.openFile(mainWindowName, win, "middle"); err == nil {
		t.Error("unknown side accepted")
	}
	pickErr := errors.New("no display")
	w.pickFile = func(string, string, string) (string, error) { return "", pickErr }
	if _, err := w.openFile(mainWindowName, win, session.SideLeft); !errors.Is(err, pickErr) {
		t.Errorf("dialog error = %v", err)
	}

	other := newWindowState(diffSession())
	if _, err := w.openFile(mainWindowName, other, session.SideLeft); !errors.Is(err, errWrongMode) || !strings.HasPrefix(err.Error(), "OpenFile: ") {
		t.Errorf("a window without OpenFile = %v, want errWrongMode naming it", err)
	}
	if _, err := as[sideOpener](newWindowState(session.NewScratch()), "OpenFile"); err != nil {
		t.Errorf("scratch: %v", err)
	}
}

// TestEntrySavedUntied: after Load switched a pane to another file, saving
// no longer refreshes the list's entry.
func TestEntrySavedUntied(t *testing.T) {
	dir := t.TempDir()
	left, right := filepath.Join(dir, "l"), filepath.Join(dir, "r")
	os.Mkdir(left, 0o755)
	os.Mkdir(right, 0o755)
	writeFile(t, left, "m.txt", "a\n")
	writeFile(t, right, "m.txt", "b\n")
	writeFile(t, dir, "other.txt", "o\n")
	sess, err := session.StartDirDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	w, _, _ := fakeWindows()
	var events []string
	w.emit = func(e string, _ ...any) { events = append(events, e) }
	mainWin := newWindowState(sess)
	w.openMain(mainWin)
	if err := w.openEntry(mainWindowName, mainWin, "m.txt"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")
	if _, err := child.sess.(*session.DiffSession).OpenSide(session.SideRight, filepath.Join(dir, "other.txt")); err != nil {
		t.Fatal(err)
	}
	w.entrySaved("child-1", child.session())
	if len(events) != 0 {
		t.Errorf("events after saving an untied window = %v", events)
	}
}
