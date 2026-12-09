package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTitle(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		subject []string
		want    string
	}{
		{KindScratch, nil, "Scratch"},
		{KindDiff, []string{"a.go"}, "a.go · Diff"},
		{KindCommit, []string{"3f2a1b9", "shop"}, "3f2a1b9 · shop · Commit"},
	} {
		if got := Title(tc.kind, tc.subject...); got != tc.want {
			t.Errorf("Title(%q, %q) = %q, want %q", tc.kind, tc.subject, got, tc.want)
		}
	}
}

// PairName is the subject of a diff's title; diffview.ts's pairName repeats
// its rule for the title after Load (util.test.ts pins the same cases).
func TestPairName(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("right", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ left, right, want string }{
		{"/x/a.txt", "/y/a.txt", "a.txt"},
		{"/x/a.txt", "/x/b.txt", "a.txt ↔ b.txt"},
		{"/x/l/", "/x/r", "l ↔ r"},
		{".", "right", filepath.Base(dir) + " ↔ right"},
	} {
		if got := PairName(tc.left, tc.right); got != tc.want {
			t.Errorf("PairName(%q, %q) = %q, want %q", tc.left, tc.right, got, tc.want)
		}
	}
}

// Every kind of window's View.Title (spec 15's table; the Git windows are
// in their packages' tests).
func TestWindowTitles(t *testing.T) {
	dir := t.TempDir()
	l, r := filepath.Join(dir, "l"), filepath.Join(dir, "r")
	for _, d := range []string{l, r} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "a.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	same, err := LoadDiff(filepath.Join(l, "a.txt"), filepath.Join(r, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	child, err := LoadPair(filepath.Join(l, "a.txt"), filepath.Join(r, "a.txt"), "sub/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	folders, err := StartDirDiff(l, r)
	if err != nil {
		t.Fatal(err)
	}
	sameFolders, err := StartDirDiff(l, filepath.Join(dir, "r", "..", "l"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		sess Session
		want string
	}{
		{"scratch", NewScratch(), "Scratch"},
		{"diff, same names", same, "a.txt · Diff"},
		{"directory-diff child", child, "sub/a.txt · Diff"},
		{"directory diff", folders, "l ↔ r · Folders"},
		{"directory diff, same names", sameFolders, "l · Folders"},
	} {
		if got := tc.sess.View().Title; got != tc.want {
			t.Errorf("%s: title %q, want %q", tc.name, got, tc.want)
		}
	}
}
