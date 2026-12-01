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
	w.emit = func(e string) { events = append(events, e) }
	mainWin := newWindowState(sess)
	w.openMain(mainWin)
	if err := w.openEntry(mainWindowName, mainWin, "m.txt"); err != nil {
		t.Fatal(err)
	}
	child, _ := w.byName("child-1")
	if got := w.openChildren(mainWindowName, entryKeyPrefix, true); len(got) != 0 {
		t.Errorf("unsaved before an edit = %v", got)
	}
	child.SetDirty(true)
	if got := w.openChildren(mainWindowName, entryKeyPrefix, true); len(got) != 1 || got[0] != "m.txt" {
		t.Errorf("unsaved after an edit = %v", got)
	}
	if got := w.openMerges(mainWindowName, true); len(got) != 0 {
		t.Errorf("a diff window counted as a merge: %v", got)
	}
	if err := child.sess.(*session.DiffSession).SaveSide(session.SideRight, "a\n", false); err != nil {
		t.Fatal(err)
	}
	w.entrySaved("child-1")
	if len(events) != 1 || events[0] != entrySavedEvent(mainWindowName) {
		t.Fatalf("events = %v", events)
	}
	updates, err := sess.Rechecks()
	if err != nil || len(updates) != 1 || updates[0].Entry.Path != "m.txt" || updates[0].Entry.Status != "unchanged" {
		t.Errorf("rechecks = %+v, %v", updates, err)
	}

	events = nil
	w.entrySaved(mainWindowName) // not a child
	w.entrySaved("child-9")      // unknown
	if len(events) != 0 {
		t.Errorf("events for other windows: %v", events)
	}
}
