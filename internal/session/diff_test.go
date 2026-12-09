package session

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

func TestLoadDiff(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "a.txt", "one\ntwo\nthree\n")
	right := write(t, dir, "b.txt", "one\n2\nthree\n")
	s, err := LoadDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	if s.view.Mode != Diff || s.view.Text.Left != "one\ntwo\nthree\n" || s.view.Text.Right != "one\n2\nthree\n" || s.view.Merge != nil {
		t.Fatalf("unexpected session: %+v", s)
	}
	if got := kinds(s.view.Text.Chunks); got != "unchanged remote unchanged" {
		t.Fatalf("kinds = %q", got)
	}
	if c := s.view.Text.Chunks[1]; c.Local != (merge.Range{Start: 1, End: 2}) || c.Remote != (merge.Range{Start: 1, End: 2}) {
		t.Fatalf("changed chunk = %+v", c)
	}
	if s.view.Title != "a.txt ↔ b.txt" || s.view.Text.EOL != "LF" {
		t.Fatalf("title %q eol %q", s.view.Title, s.view.Text.EOL)
	}
}

func TestLoadDiffIdenticalSerialisesEmptyChunks(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a", "")
	b := write(t, dir, "b", "")
	s, err := LoadDiff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(s.View())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"chunks":[]`) {
		t.Fatalf("chunks not serialised as []: %s", data)
	}
	for _, private := range []string{"output", `"eol":"\n"`} {
		if strings.Contains(string(data), private) {
			t.Fatalf("JSON leaks %q: %s", private, data)
		}
	}
}

func TestLoadDiffErrors(t *testing.T) {
	dir := t.TempDir()
	ok := write(t, dir, "ok.txt", "x\n")
	bin := write(t, dir, "bin", "a\x00b")
	missing := filepath.Join(dir, "missing")

	_, err := LoadDiff(missing, ok)
	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), "read LEFT: ") || !strings.Contains(err.Error(), missing) {
		t.Fatalf("missing LEFT: err = %v", err)
	}
	_, err = LoadDiff(ok, bin)
	if !errors.Is(err, textio.ErrBinary) || !strings.HasPrefix(err.Error(), "read RIGHT: ") {
		t.Fatalf("binary RIGHT: err = %v", err)
	}
	big := write(t, dir, "big.txt", strings.Repeat("x\n", textio.MaxOpenSize/2+1))
	if _, err := LoadDiff(ok, big); !errors.Is(err, textio.ErrTooLarge) || !strings.Contains(err.Error(), big) {
		t.Fatalf("RIGHT over 5 MB: err = %v, want textio.ErrTooLarge naming it", err)
	}
	// A directory comparison's entry is checked when it opens: the file
	// may have grown since the comparison.
	if _, err := LoadPair(big, ok, "big.txt"); !errors.Is(err, textio.ErrTooLarge) {
		t.Fatalf("entry over 5 MB: err = %v, want textio.ErrTooLarge", err)
	}
}

func TestLoadPairMissingSides(t *testing.T) {
	dir := t.TempDir()
	f := write(t, dir, "a.go", "one\r\ntwo\r\n")
	for _, tc := range []struct{ left, right, local, remote string }{
		{"", f, "", "one\ntwo\n"},
		{f, "", "one\ntwo\n", ""},
	} {
		s, err := LoadPair(tc.left, tc.right, "pkg/a.go")
		if err != nil {
			t.Fatal(err)
		}
		if s.view.Mode != Diff || s.view.Text.Left != tc.local || s.view.Text.Right != tc.remote || s.view.Title != "pkg/a.go" ||
			s.view.Text.Language != "go" || s.view.Text.EOL != "CRLF" || !reflect.DeepEqual(s.view.Paths, []string{tc.left, tc.right}) {
			t.Errorf("LoadPair(%q, %q) = %+v", tc.left, tc.right, s)
		}
		if len(s.view.Text.Chunks) == 0 {
			t.Errorf("LoadPair(%q, %q): no chunks", tc.left, tc.right)
		}
	}
}

func readBytes(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSaveSideKeepsEachFilesStyle(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "a.txt", "one\r\ntwo") // CRLF, no trailing newline
	right := write(t, dir, "b.txt", "one\n2\n")
	s, err := LoadDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.View().Text; !v.Editable || v.LeftEOL != "CRLF" || v.RightEOL != "LF" || !v.LeftSaveable || !v.RightSaveable {
		t.Fatalf("view sides = %+v", v)
	}
	if err := s.SaveSide(SideLeft, "one\nTWO", false); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, left); got != "one\r\nTWO" {
		t.Errorf("left = %q, want CRLF kept and no trailing newline", got)
	}
	if err := s.SaveSide(SideRight, "one\n2\nthree\n", false); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, right); got != "one\n2\nthree\n" {
		t.Errorf("right = %q", got)
	}
	// Saving again is not a change on disk: the stamp follows our writes.
	if err := s.SaveSide(SideLeft, "one\n", false); err != nil {
		t.Errorf("second save: %v", err)
	}
}

func TestSaveSideChangedOnDisk(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "a.txt", "one\n")
	right := write(t, dir, "b.txt", "two\n")
	s, err := LoadDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "b.txt", "edited elsewhere\n")
	err = s.SaveSide(SideRight, "mine\n", false)
	if !errors.Is(err, ErrChangedOnDisk) || !strings.Contains(err.Error(), right) {
		t.Fatalf("err = %v, want ErrChangedOnDisk naming the file", err)
	}
	if got := readBytes(t, right); got != "edited elsewhere\n" {
		t.Errorf("file overwritten without force: %q", got)
	}
	if err := s.SaveSide(SideRight, "mine\n", true); err != nil {
		t.Fatalf("force: %v", err)
	}
	if got := readBytes(t, right); got != "mine\n" {
		t.Errorf("after force = %q", got)
	}
}

func TestSaveSideRefused(t *testing.T) {
	dir := t.TempDir()
	f := write(t, dir, "a.go", "x\n")
	pair, err := LoadPair("", f, "a.go")
	if err != nil {
		t.Fatal(err)
	}
	if v := pair.View().Text; v.LeftSaveable || !v.RightSaveable {
		t.Errorf("saveable = %v %v, want false true", v.LeftSaveable, v.RightSaveable)
	}
	err = pair.SaveSide(SideLeft, "new\n", false)
	if !errors.Is(err, ErrNotSaveable) || err.Error() != "this file does not exist on this side" {
		t.Errorf("missing side: err = %v", err)
	}
	if err := pair.SaveSide(SideRight, "y\n", false); err != nil {
		t.Errorf("existing side: %v", err)
	}

	scratch := NewScratch()
	err = scratch.SaveSide(SideLeft, "text", false)
	if !errors.Is(err, ErrNotSaveable) || err.Error() != "saving scratch text is not supported yet" {
		t.Errorf("scratch: err = %v", err)
	}
	if v := scratch.View().Text; !v.Editable || v.LeftSaveable || v.RightSaveable {
		t.Errorf("scratch view = %+v", v)
	}

	if err := pair.SaveSide("middle", "x", false); err == nil || errors.Is(err, ErrNotSaveable) {
		t.Errorf("unknown side: err = %v", err)
	}
	if err := (&DiffSession{view: View{Text: &Texts{}}}).SaveSide(SideRight, "x", false); !errors.Is(err, ErrNotSaveable) {
		t.Errorf("a diff without files (Show changes): err = %v", err)
	}
}
