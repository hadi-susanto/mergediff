package session

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/textio"
)

func TestDiffOpenSideSwitchesTheFile(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "a.txt", "one\n")
	right := write(t, dir, "b.txt", "two\n")
	other := write(t, dir, "run", "#!/bin/sh\r\necho hi\r\n") // CRLF, no extension
	s, err := LoadDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	if s.Untied() {
		t.Fatal("untied before a load")
	}
	before := s.View().Text
	pf, err := s.OpenSide(SideLeft, other)
	if err != nil {
		t.Fatal(err)
	}
	want := PaneFile{Path: other, Name: "run", Text: "#!/bin/sh\necho hi\n", Language: "shell", EOL: "CRLF", Saveable: true}
	if pf != want {
		t.Errorf("pane file = %+v, want %+v", pf, want)
	}
	if !s.Untied() || s.SidePath(SideLeft) != other || s.SidePath(SideRight) != right {
		t.Errorf("untied %v, paths %q %q", s.Untied(), s.SidePath(SideLeft), s.SidePath(SideRight))
	}
	// The view follows, for a reload; a view handed out earlier is not
	// changed in place.
	v := s.View()
	if v.Text.Left != "#!/bin/sh\necho hi\n" || v.Text.LeftEOL != "CRLF" || v.Paths[0] != other || v.Paths[1] != right {
		t.Errorf("view after load: left %q %s, paths %q", v.Text.Left, v.Text.LeftEOL, v.Paths)
	}
	if len(v.Text.Chunks) == 0 || v.Text.Chunks[0].Kind == "unchanged" && len(v.Text.Chunks) == 1 {
		t.Errorf("chunks not recomputed: %+v", v.Text.Chunks)
	}
	if before.Left != "one\n" {
		t.Errorf("the earlier view changed: %q", before.Left)
	}
	// Save writes the new file in its own style; the old one is untouched.
	if err := s.SaveSide(SideLeft, "edited\n", false); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, other); got != "edited\r\n" {
		t.Errorf("new file = %q", got)
	}
	if got := readBytes(t, left); got != "one\n" {
		t.Errorf("old file = %q", got)
	}
	// The disk check follows the new file.
	write(t, dir, "run", "changed\n")
	if err := s.SaveSide(SideLeft, "x\n", false); !errors.Is(err, ErrChangedOnDisk) {
		t.Errorf("changed new file: err = %v", err)
	}
}

func TestDiffOpenSideMakesAMissingSideSaveable(t *testing.T) {
	dir := t.TempDir()
	right := write(t, dir, "b.txt", "two\n")
	other := write(t, dir, "c.txt", "three\n")
	s, err := LoadPair("", right, "b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if s.SidePath(SideLeft) != "" {
		t.Errorf("missing side path = %q", s.SidePath(SideLeft))
	}
	if _, err := s.OpenSide(SideLeft, other); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSide(SideLeft, "3\n", false); err != nil {
		t.Errorf("save after load: %v", err)
	}
}

func TestOpenSideErrorsLeaveTheSide(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "a.txt", "one\n")
	right := write(t, dir, "b.txt", "two\n")
	bin := write(t, dir, "bin", "a\x00b")
	bad := write(t, dir, "bad", "\xff\xfe")
	big := filepath.Join(dir, "big")
	if err := os.WriteFile(big, make([]byte, textio.MaxOpenSize+1), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := LoadDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		want error
	}{
		{bin, textio.ErrBinary},
		{bad, textio.ErrNotUTF8},
		{big, textio.ErrTooLarge},
		{filepath.Join(dir, "none"), fs.ErrNotExist},
	} {
		if _, err := s.OpenSide(SideLeft, c.path); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", filepath.Base(c.path), err, c.want)
		}
	}
	if _, err := s.OpenSide(SideLeft, dir); err == nil {
		t.Error("a directory loaded")
	}
	if _, err := s.OpenSide("middle", left); err == nil {
		t.Error("unknown side loaded")
	}
	if s.Untied() || s.SidePath(SideLeft) != left {
		t.Errorf("failed loads changed the side: untied %v, path %q", s.Untied(), s.SidePath(SideLeft))
	}
	if _, err := (&DiffSession{view: View{Text: &Texts{}}}).OpenSide(SideLeft, left); !errors.Is(err, ErrNotSaveable) {
		t.Errorf("Show changes: err = %v", err)
	}
}

func TestScratchOpenSide(t *testing.T) {
	dir := t.TempDir()
	f := write(t, dir, "x.go", "package x\r\n")
	s := NewScratch()
	pf, err := s.OpenSide(SideRight, f)
	if err != nil {
		t.Fatal(err)
	}
	if pf.Text != "package x\n" || pf.Language != "go" || pf.Name != "x.go" || pf.Saveable {
		t.Errorf("pane file = %+v", pf)
	}
	if s.SidePath(SideRight) != f || s.SidePath(SideLeft) != "" {
		t.Errorf("paths %q %q", s.SidePath(SideLeft), s.SidePath(SideRight))
	}
	if err := s.SaveSide(SideRight, "x", false); !errors.Is(err, ErrNotSaveable) {
		t.Errorf("scratch save after load: %v", err)
	}
	if _, err := s.OpenSide(SideLeft, filepath.Join(dir, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}
