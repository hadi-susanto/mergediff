package gui

import (
	"errors"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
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
	if err := w.setNavOrder(mainWindowName, newWindowState(&session.ResolveSession{}), nil); err != nil {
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
